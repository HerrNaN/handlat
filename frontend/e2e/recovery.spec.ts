import { expect, test, type Page } from "@playwright/test";

test.use({ viewport: { width: 390, height: 800 }, isMobile: true, hasTouch: true });

const cancelNextPasskey = async (page: Page, method: "create" | "get") => {
  await page.evaluate((method) => {
    const container = navigator.credentials;
    const original = Object.getOwnPropertyDescriptor(container, method);
    Object.defineProperty(container, method, {
      configurable: true,
      value: async () => {
        if (original) {
          Object.defineProperty(container, method, original);
        } else {
          Reflect.deleteProperty(container, method);
        }
        throw new DOMException("Cancelled by the test user", "NotAllowedError");
      },
    });
  }, method);
};

const recover = async (page: Page, code: string) => {
  await page.getByRole("button", { name: "Recover account" }).tap();
  await page.getByLabel("Recovery code", { exact: true }).fill(code);
  await page.getByRole("button", { name: "Create new passkey" }).tap();
};

test("sets up, replaces, and recovers the same account with a new passkey", async ({
  page,
  context,
  browser,
}) => {
  test.setTimeout(60_000);
  await context.credentials.install();
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/login");
  await page.getByRole("button", { name: "Create Account" }).tap();
  await expect(page).toHaveURL(/\/user$/);
  await expect(page.getByText("Not set up", { exact: true })).toBeVisible();
  const originalAccount = (await (await page.request.get("/api/auth/me")).json()) as {
    id: string;
    name: string;
  };
  const list = await page.request.post("/api/lists", { data: { name: "Recovery demo groceries" } });
  expect(list.ok()).toBe(true);
  const { id } = (await list.json()) as { id: string };

  const showCode = async () => {
    const dialog = page.locator('wa-dialog[label="Save your recovery code"]');
    const displayed = dialog.locator(".recovery-secret");
    await expect(displayed).toBeVisible();
    const code = (await displayed.textContent())?.trim() ?? "";
    expect(code.length).toBe(29);
    await dialog.getByRole("button", { name: "Copy code", exact: true }).tap();
    await expect(dialog.getByRole("status")).toHaveText("Code copied.");
    expect(
      await page.evaluate(async (code) => (await navigator.clipboard.readText()) === code, code),
    ).toBe(true);
    await page.evaluate(() => navigator.clipboard.writeText(""));
    await dialog.getByRole("button", { name: "I’ve saved it", exact: true }).tap();
    await expect(displayed).toHaveCount(0);
    return code;
  };

  await page.getByRole("button", { name: "Set up recovery code" }).tap();
  const first = await showCode();
  await expect(page.getByText("Ready", { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.locator(".recovery-secret")).toHaveCount(0);

  await cancelNextPasskey(page, "get");
  await page.getByRole("button", { name: "Replace code" }).tap();
  await expect(page.getByRole("alert")).toContainText(/dismissed/i);
  const newDevice = await browser.newContext({
    locale: "en-US",
    viewport: { width: 390, height: 800 },
    isMobile: true,
    hasTouch: true,
  });
  try {
    await newDevice.credentials.install();
    const recoveryPage = await newDevice.newPage();
    await recoveryPage.goto(new URL("/login", page.url()).href);
    const attemptURL = new URL("/api/auth/recover/begin", page.url()).href;
    const begin = (code: string) => recoveryPage.request.post(attemptURL, { data: { code } });
    expect((await begin(first)).ok()).toBe(true);

    await page.getByRole("button", { name: "Replace code" }).tap();
    const replacement = await showCode();
    expect(replacement === first).toBe(false);
    expect((await begin(first)).status()).toBe(400);

    await cancelNextPasskey(recoveryPage, "create");
    await recover(recoveryPage, replacement);
    await expect(recoveryPage.getByRole("alert")).toContainText(/dismissed/i);
    await expect(recoveryPage.getByRole("button", { name: "Create new passkey" })).toBeEnabled();
    await recoveryPage.getByRole("button", { name: "Create new passkey" }).tap();
    await expect(recoveryPage).toHaveURL(/\/user$/);
    await expect(
      recoveryPage.getByRole("status").filter({ hasText: "Account recovered" }),
    ).toBeVisible();
    await expect(recoveryPage.getByRole("button", { name: "Save new code" })).toBeVisible();
    await expect(recoveryPage.getByRole("button", { name: "Hide passkeys" })).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    await expect(
      recoveryPage.getByRole("listitem").filter({ hasText: /^Passkey added / }),
    ).toHaveCount(2);
    await expect(recoveryPage.locator(".recovery-secret")).toHaveCount(0);
    const recoveredAccount = await (
      await recoveryPage.request.get(new URL("/api/auth/me", page.url()).href)
    ).json();
    expect(recoveredAccount).toEqual(originalAccount);
    await recoveryPage.goto(new URL("/lists/" + id, page.url()).href);
    await expect(
      recoveryPage.getByRole("heading", { name: "Recovery demo groceries" }),
    ).toBeVisible();

    for (const device of [recoveryPage, page]) {
      await device.goto(new URL("/user", page.url()).href);
      await device.getByRole("button", { name: "Log out", exact: true }).tap();
      await expect(device).toHaveURL(/\/login$/);
      if (device === recoveryPage) {
        await recover(device, replacement);
        await expect(device.getByRole("alert")).toContainText("invalid or no longer usable");
        await device.getByRole("button", { name: "Back to sign in" }).tap();
      }
      await device.getByRole("button", { name: "Login", exact: true }).tap();
      await expect(device).toHaveURL(/\/user$/);
      await expect(device.getByText(originalAccount.name, { exact: true })).toBeVisible();
    }
  } finally {
    await newDevice.close();
  }
});

for (const width of [320, 393, 1280]) {
  test.describe(`recovery layout at ${width}px`, () => {
    test.use({
      viewport: { width, height: 850 },
      isMobile: width < 500,
      hasTouch: width < 500,
      reducedMotion: "reduce",
    });

    test("keeps auth focused and protects the one-time code reveal", async ({ page, context }) => {
      await context.credentials.install();
      await context.grantPermissions(["clipboard-read", "clipboard-write"]);
      await page.goto("/login");
      const entry = page.getByRole("button", { name: "Recover account" });
      const login = page.getByRole("button", { name: "Login", exact: true });
      const loginBox = await login.boundingBox();
      await entry.click();
      await expect(page.getByRole("heading", { name: "Recover account" })).toBeFocused();
      const createPasskey = page.getByRole("button", { name: "Create new passkey" });
      await expect(createPasskey).toBeDisabled();
      const recoveryBox = await createPasskey.boundingBox();
      expect(recoveryBox?.x).toBe(loginBox?.x);
      expect(recoveryBox?.width).toBe(loginBox?.width);
      await page.getByRole("button", { name: "Back to sign in" }).click();
      await expect(entry).toBeFocused();

      await page.getByRole("button", { name: "Create Account" }).click();
      const account = page.getByRole("region", { name: "Account", exact: true });
      await expect(account.getByText(/You are logged in as/)).toBeVisible();
      const viewPasskeys = account.getByRole("button", { name: "View passkeys" });
      const hidePasskeys = account.getByRole("button", { name: "Hide passkeys" });
      const passkey = account.getByRole("listitem").filter({ hasText: /^Passkey added / });
      await expect(viewPasskeys).toHaveAttribute("aria-expanded", "false");
      await expect(passkey).toBeHidden();
      await viewPasskeys.focus();
      await page.keyboard.press("Enter");
      await expect(hidePasskeys).toBeFocused();
      await expect(hidePasskeys).toHaveAttribute("aria-expanded", "true");
      await expect(passkey).toBeVisible();
      await page.keyboard.press("Space");
      await expect(viewPasskeys).toBeFocused();
      await expect(viewPasskeys).toHaveAttribute("aria-expanded", "false");
      await expect(passkey).toBeHidden();

      await page.getByRole("button", { name: "Set up recovery code" }).click();
      const dialog = page.locator('wa-dialog[label="Save your recovery code"]');
      const code = dialog.locator(".recovery-secret");
      await expect(code).toBeVisible();
      const fragments = await code.locator("span").evaluateAll((groups) =>
        groups.map((group) => {
          const range = document.createRange();
          range.selectNodeContents(group);
          const bounds = range.getClientRects();
          return { lines: bounds.length, top: bounds[0].top };
        }),
      );
      expect(fragments).toHaveLength(6);
      expect(fragments.every(({ lines }) => lines === 1)).toBe(true);
      if (width === 320) {
        expect(new Set(fragments.map(({ top }) => top)).size).toBeGreaterThan(1);
      }

      const copy = dialog.getByRole("button", { name: "Copy code" });
      const saved = dialog.getByRole("button", { name: "I’ve saved it" });
      const feedback = dialog.getByRole("status");
      await expect(dialog.locator('wa-button[variant="brand"]')).toHaveText("Copy code");
      await expect(dialog.locator('wa-button[appearance="outlined"]')).toHaveText("I’ve saved it");
      await page.keyboard.press("Escape");
      await expect(feedback).toHaveText("Choose “I’ve saved it” to close.");
      await expect(code).toBeVisible();
      await dialog.locator('[part="close-button"]').click();
      await expect(code).toBeVisible();
      await page.mouse.click(3, 3);
      await expect(code).toBeVisible();

      await dialog.locator("dialog").evaluate(async (modal) => {
        await Promise.allSettled(modal.getAnimations().map((animation) => animation.finished));
      });
      const copyPosition = await copy.boundingBox();
      const savedPosition = await saved.boundingBox();
      await copy.click();
      await expect(feedback).toHaveText("Code copied.");
      expect(await copy.boundingBox()).toEqual(copyPosition);
      expect(await saved.boundingBox()).toEqual(savedPosition);
      await page.evaluate(() => navigator.clipboard.writeText(""));
      await saved.click();
      await expect(code).toHaveCount(0);

      await page.getByRole("button", { name: "Replace code" }).click();
      await expect(code).toBeVisible();
      await saved.click();
      await expect(code).toHaveCount(0);
      await expect(page.getByText("Ready", { exact: true })).toBeVisible();
    });
  });
}
