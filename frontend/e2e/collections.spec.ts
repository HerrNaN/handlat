import { expect, test, type Page } from "@playwright/test";

test.use({ viewport: { width: 390, height: 800 }, isMobile: true, hasTouch: true });

const recipesTab = (page: Page) =>
  page.getByRole("navigation").getByRole("button", { name: "Recipes", exact: true });
const createRecipeCollection = async (page: Page, name: string) => {
  await page.getByRole("button", { name: "New collection" }).click();
  const dialog = page.locator('wa-dialog[label="New collection"]');
  await dialog.getByRole("textbox", { name: "Collection name" }).fill(name);
  await dialog.getByRole("button", { name: "Create collection" }).click();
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

test("opens the sole collection from Recipes and protects personal recipes", async ({ page }) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "My Recipes", exact: true })).toBeVisible();
  await expect(page.getByText("No recipes yet")).toBeVisible();
  await page.evaluate(() => {
    Object.defineProperty(window, "collectionBackDocument", { value: true });
  });
  await back(page);
  await expect(page).toHaveURL(/\/recipes$/);
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();
  expect(await page.evaluate(() => Reflect.get(window, "collectionBackDocument") === true)).toBe(
    true,
  );

  const starter = page.getByRole("listitem").filter({ hasText: "My Recipes" });
  await expect(starter.getByRole("link", { name: "My Recipes", exact: true })).toBeVisible();
  await expect(starter.locator("wa-badge")).toHaveCount(0);

  await page.goto("/recipes/collections");
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();
  await expect(starter.getByRole("link", { name: "My Recipes", exact: true })).toBeVisible();

  await expect(page.getByRole("button", { name: "Actions for My Recipes" })).toHaveCount(0);
});

test("opens the overview with multiple collections and marks a collection shared after joining", async ({
  page,
  browser,
}) => {
  test.setTimeout(60_000);
  await enableRecipes(page);

  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "My Recipes" })).toBeVisible();
  await back(page);
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();

  await createRecipeCollection(page, "Family");
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: "My Recipes", exact: true })).toBeVisible();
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
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();

  await page.evaluate(() =>
    Object.defineProperty(navigator, "share", { value: undefined, configurable: true }),
  );
  await familyActions.click();
  const shareAction = page.getByRole("menuitem", { name: "Share collection", exact: true });
  await expect(shareAction.locator('wa-icon[slot="icon"][name="share-nodes"]')).toBeVisible();
  await shareAction.click();
  const sharing = page.locator('wa-dialog[label="Share collection"]');
  const link = sharing.getByRole("textbox", { name: "Invitation link" });
  await expect(link).toBeVisible();
  const invitationUrl = await link.inputValue();
  expect(new URL(invitationUrl).pathname).toMatch(/^\/invitations\/recipe-collections\/[^/]+$/);
  await sharing.getByRole("button", { name: "Done" }).click();

  const guestContext = await browser.newContext({ locale: "en-US" });
  try {
    await guestContext.credentials.install();
    const guest = await guestContext.newPage();
    guest.setDefaultTimeout(8_000);
    await guest.goto(invitationUrl);
    await expect(guest.getByText("You've been invited to join")).toContainText("Family");
    await guest.getByRole("button", { name: "Create Account" }).click();
    await guest.getByRole("button", { name: "Accept invitation" }).click();
    await expect(guest.getByRole("heading", { name: "Family", exact: true })).toBeVisible();

    await guest.getByRole("link", { name: "Tomato soup" }).click();
    await expect(guest.getByRole("heading", { name: "Tomato soup" })).toBeVisible();
    await expect(guest.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
    await recipesTab(guest).click();
    await createRecipeCollection(guest, "Guest collection");
    await back(guest);
    const shared = guest.getByRole("listitem").filter({ hasText: "Family" });
    await expect(shared.locator("wa-badge")).toHaveText(["Shared"]);
    await expect(
      guest.getByRole("listitem").filter({ hasText: "Guest collection" }).locator("wa-badge"),
    ).toHaveCount(0);

    await guest.getByRole("button", { name: "Actions for Family" }).click();
    const leaveAction = guest.getByRole("menuitem", { name: "Leave collection", exact: true });
    await expect(
      leaveAction.locator('wa-icon[slot="icon"][name="arrow-right-from-bracket"]'),
    ).toBeVisible();
    await leaveAction.click();
    await guest
      .locator('wa-dialog[label="Leave collection"]')
      .getByRole("button", { name: "Leave collection" })
      .click();
    await expect(shared).toHaveCount(0);
    await recipesTab(guest).click();
    await expect(guest.getByRole("heading", { name: "Collections" })).toBeVisible();
    await guest.goto(recipeUrl);
    await expect(guest.getByRole("heading", { name: "Tomato soup" })).toBeVisible();
    await guest.getByRole("button", { name: "Actions for Tomato soup" }).click();
    await guest.getByRole("menuitem", { name: "Save a reference" }).click();
    const save = guest.locator('wa-dialog[label="Save a reference"]');
    await save.getByRole("combobox", { name: "Save to" }).selectOption({ label: "My Recipes" });
    await save.getByRole("button", { name: "Save a reference" }).click();
    await expect(guest.getByRole("heading", { name: "My Recipes" })).toBeVisible();
    await guest.getByRole("link", { name: "Tomato soup" }).click();
    await guest.getByRole("button", { name: "Actions for Tomato soup" }).click();
    await guest.getByRole("menuitem", { name: "Save a copy" }).click();
    await guest
      .locator('wa-dialog[label="Save a copy"]')
      .getByRole("button", { name: "Save a copy" })
      .click();
    await expect(guest.getByRole("button", { name: "Edit", exact: true })).toBeVisible();
    await expect(guest).not.toHaveURL(recipeUrl);
  } finally {
    await guestContext.close();
  }
});

test("uses the chosen default owner and protects the last household member", async ({ page }) => {
  await enableRecipes(page);
  await page.goto("/recipes");
  await page.getByRole("button", { name: "New household" }).click();
  const dialog = page.locator('wa-dialog[label="New household"]');
  await dialog.getByRole("textbox", { name: "Household" }).fill("Home");
  await dialog.getByRole("button", { name: "New household" }).click();
  await expect(page.getByRole("heading", { name: "Home" })).toBeVisible();
  await back(page);
  const preference = page.getByRole("combobox", { name: "Default recipe owner" });
  await preference.selectOption({ label: "Home" });
  await expect(preference).toBeEnabled();
  await page.reload();
  await expect(preference.locator("option:checked")).toHaveText("Home");
  await page.getByRole("link", { name: /Home/ }).click();
  await page.getByRole("link", { name: "Add recipe" }).click();
  await expect(
    page.getByRole("combobox", { name: "Recipe owner" }).locator("option:checked"),
  ).toHaveText("Home");
  await page.getByRole("textbox", { name: "Recipe name" }).fill("Soup");
  await page.getByRole("spinbutton", { name: "Yield" }).fill("2");
  await page.getByRole("textbox", { name: "Ingredient", exact: true }).fill("Tomatoes");
  await page.getByRole("button", { name: "Save recipe" }).click();
  await expect(page.getByRole("heading", { name: "Soup" })).toBeVisible();
  await recipesTab(page).click();
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Leave household" }).click();
  await page
    .locator('wa-dialog[label="Leave household"]')
    .getByRole("button", { name: "Leave household" })
    .click();
  await expect(page.getByRole("alert")).toContainText("Another member must join");
});
