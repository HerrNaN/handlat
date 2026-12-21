import { expect, test, type Page } from "@playwright/test";

test.use({ viewport: { width: 390, height: 800 }, isMobile: true, hasTouch: true });

const recipesTab = (page: Page) =>
  page.getByRole("navigation").getByRole("button", { name: "Recipes", exact: true });
const createCookbook = async (page: Page, name: string) => {
  await page.getByRole("button", { name: "New cookbook" }).click();
  const dialog = page.locator('wa-dialog[label="New cookbook"]');
  await dialog.getByRole("textbox", { name: "Cookbook name" }).fill(name);
  await dialog.getByRole("button", { name: "Create cookbook" }).click();
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
};
const back = (page: Page) => page.getByRole("button", { name: "Back", exact: true }).click();

const enableRecipes = async (page: Page) => {
  await page.context().credentials.install();
  await page.goto("/recipes");
  await page.getByRole("button", { name: "Create Account" }).click();
  await expect(page).toHaveURL(/\/user$/);
  const experiments = page.getByRole("region", { name: "Experimental features" });
  await experiments.getByRole("button", { name: "Enable", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Enable recipes" })).toBeVisible();
  const enable = page.locator('wa-dialog[label="Enable recipes"]');
  await enable.getByText("I understand", { exact: true }).click();
  await enable.getByRole("button", { name: "Enable", exact: true }).click();
};

test("opens the sole cookbook from Recipes and keeps the empty overview usable", async ({
  page,
}) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "My cookbook", exact: true })).toBeVisible();
  await expect(page.getByText("No recipes yet")).toBeVisible();
  await page.evaluate(() => {
    Object.defineProperty(window, "cookbookBackDocument", { value: true });
  });
  await back(page);
  await expect(page).toHaveURL(/\/recipes$/);
  await expect(page.getByRole("heading", { name: "Cookbooks", exact: true })).toBeVisible();
  expect(await page.evaluate(() => Reflect.get(window, "cookbookBackDocument") === true)).toBe(
    true,
  );

  const starter = page.getByRole("listitem").filter({ hasText: "My cookbook" });
  await expect(starter.getByRole("link", { name: "My cookbook", exact: true })).toBeVisible();
  await expect(starter.locator("wa-badge")).toHaveCount(0);

  await page.goto("/recipes/cookbooks");
  await expect(page.getByRole("heading", { name: "Cookbooks", exact: true })).toBeVisible();
  await expect(starter.getByRole("link", { name: "My cookbook", exact: true })).toBeVisible();

  await page.getByRole("button", { name: "Actions for My cookbook" }).click();
  const deleteAction = page.getByRole("menuitem", { name: "Delete cookbook", exact: true });
  await expect(deleteAction.locator('wa-icon[slot="icon"][name="trash-can"]')).toBeVisible();
  await deleteAction.click();
  await page
    .locator('wa-dialog[label="Delete cookbook"]')
    .getByRole("button", { name: "Delete cookbook" })
    .click();
  await expect(page.getByText("No cookbooks yet")).toBeVisible();

  await page.goto("/user");
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "Cookbooks", exact: true })).toBeVisible();
  await expect(page.getByText("No cookbooks yet")).toBeVisible();
  await expect(page.getByRole("button", { name: "New cookbook" })).toBeVisible();
  await expect(starter).toHaveCount(0);
});

test("opens the overview with multiple cookbooks and marks a cookbook shared after joining", async ({
  page,
  browser,
}) => {
  test.setTimeout(60_000);
  await enableRecipes(page);

  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "My cookbook" })).toBeVisible();
  await back(page);
  await expect(page.getByRole("heading", { name: "Cookbooks", exact: true })).toBeVisible();

  await createCookbook(page, "Family");
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "Cookbooks", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "My cookbook", exact: true })).toBeVisible();
  const familyLink = page.getByRole("link", { name: "Family", exact: true });
  await expect(familyLink.locator("wa-badge")).toHaveCount(0);
  await familyLink.click();
  await expect(page.getByRole("heading", { name: "Family", exact: true })).toBeVisible();
  const familyActions = page.getByRole("button", { name: "Actions for Family" });

  await page.getByRole("link", { name: "Add recipe", exact: true }).click();
  await page.getByRole("textbox", { name: "Recipe name" }).fill("Tomato soup");
  await page.getByRole("spinbutton", { name: "Yield" }).fill("2");
  await page.getByRole("textbox", { name: "Ingredient", exact: true }).fill("Tomatoes");
  await page.getByRole("button", { name: "Save recipe" }).click();
  await expect(page.getByRole("heading", { name: "Tomato soup" })).toBeVisible();
  const recipeUrl = page.url();
  await page.getByRole("button", { name: "Back", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Family", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "Tomato soup" })).toBeVisible();
  await back(page);
  await expect(page.getByRole("heading", { name: "Cookbooks", exact: true })).toBeVisible();

  await page.evaluate(() =>
    Object.defineProperty(navigator, "share", { value: undefined, configurable: true }),
  );
  await familyActions.click();
  const shareAction = page.getByRole("menuitem", { name: "Share cookbook", exact: true });
  await expect(shareAction.locator('wa-icon[slot="icon"][name="share-nodes"]')).toBeVisible();
  await shareAction.click();
  const sharing = page.locator('wa-dialog[label="Share cookbook"]');
  const link = sharing.getByRole("textbox", { name: "Invitation link" });
  await expect(link).toBeVisible();
  const invitationUrl = await link.inputValue();
  expect(new URL(invitationUrl).pathname).toMatch(/^\/invitations\/cookbooks\/[^/]+$/);
  await sharing.getByRole("button", { name: "Done" }).click();

  const guestContext = await browser.newContext({ locale: "en-US" });
  try {
    await guestContext.credentials.install();
    const guest = await guestContext.newPage();
    guest.setDefaultTimeout(8_000);
    await guest.goto(invitationUrl.replace("/invitations/cookbooks/", "/cookbook-invitations/"));
    await expect(guest.getByText("You've been invited to join")).toContainText("Family");
    await guest.goto(invitationUrl);
    await expect(guest.getByText("You've been invited to join")).toContainText("Family");
    await guest.getByRole("button", { name: "Create Account" }).click();
    await guest.getByRole("button", { name: "Accept invitation" }).click();
    await expect(guest.getByRole("heading", { name: "Family", exact: true })).toBeVisible();

    await guest.getByRole("link", { name: "Tomato soup" }).click();
    await expect(guest.getByRole("heading", { name: "Tomato soup" })).toBeVisible();
    await guest.getByRole("button", { name: "Actions for Tomato soup" }).click();
    await guest.getByRole("menuitem", { name: "Edit recipe" }).click();
    await guest.getByRole("textbox", { name: "Recipe name" }).fill("Family soup");
    await guest.getByRole("button", { name: "Save recipe" }).click();
    await expect(guest.getByRole("heading", { name: "Family soup" })).toBeVisible();
    await page.goto(recipeUrl);
    await expect(page.getByRole("heading", { name: "Family soup" })).toBeVisible();

    await recipesTab(guest).click();
    await expect(guest.getByRole("heading", { name: "Family", exact: true })).toBeVisible();
    await back(guest);
    await createCookbook(guest, "Guest cookbook");
    await back(guest);
    const shared = guest.getByRole("listitem").filter({ hasText: "Family" });
    await expect(shared.locator("wa-badge")).toHaveText(["Shared"]);
    await expect(
      guest.getByRole("listitem").filter({ hasText: "Guest cookbook" }).locator("wa-badge"),
    ).toHaveCount(0);

    await guest.getByRole("button", { name: "Actions for Family" }).click();
    const leaveAction = guest.getByRole("menuitem", { name: "Leave cookbook", exact: true });
    await expect(
      leaveAction.locator('wa-icon[slot="icon"][name="arrow-right-from-bracket"]'),
    ).toBeVisible();
    await leaveAction.click();
    await guest
      .locator('wa-dialog[label="Leave cookbook"]')
      .getByRole("button", { name: "Leave cookbook" })
      .click();
    await expect(shared).toHaveCount(0);
    await recipesTab(guest).click();
    await expect(guest.getByRole("heading", { name: "Guest cookbook" })).toBeVisible();
    await guest.goto(recipeUrl);
    await expect(guest.getByRole("alert")).toHaveText("This recipe is unavailable.");
  } finally {
    await guestContext.close();
  }
});
