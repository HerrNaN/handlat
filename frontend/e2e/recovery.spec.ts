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
  await expect(
    page.getByText("You can set up a recovery code now or come back to this later."),
  ).toBeVisible();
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
    await expect(dialog.getByRole("status")).toHaveText("Recovery code copied.");
    expect(
      await page.evaluate(async (code) => (await navigator.clipboard.readText()) === code, code),
    ).toBe(true);
    await page.evaluate(() => navigator.clipboard.writeText(""));
    await dialog.getByRole("button", { name: "Done", exact: true }).tap();
    await expect(displayed).toHaveCount(0);
    return code;
  };

  await page.getByRole("button", { name: "Set up recovery code" }).tap();
  const first = await showCode();
  await expect(page.getByText("Recovery code ready")).toBeVisible();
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
      recoveryPage.getByText(
        "Account recovered. Save a new recovery code and review your passkeys below.",
      ),
    ).toBeVisible();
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
