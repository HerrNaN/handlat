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

test("starts without a household and lets the last member leave an empty one", async ({ page }) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  const setup = page.getByRole("heading", { name: "Create or join a household" });
  await expect(setup).toBeVisible();
  await expect(page.getByRole("button", { name: "Join a household" })).toBeVisible();
  await createHousehold(page);
  await back(page);
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Rename household" }).click();
  const rename = page.locator('wa-dialog[label="Rename household"]');
  await rename.getByRole("textbox").fill("Garden");
  await rename.getByRole("button", { name: "Save" }).click();
  await page.getByRole("button", { name: "Actions for Garden" }).click();
  await page.getByRole("menuitem", { name: "Leave household" }).click();
  await page
    .locator('wa-dialog[label="Leave household"]')
    .getByRole("button", { name: "Leave household" })
    .click();
  await expect(setup).toBeVisible();
  await page.reload();
  await expect(setup).toBeVisible();
});

test("opens the overview with multiple collections and marks a collection shared after joining", async ({
  page,
  browser,
}) => {
  test.setTimeout(60_000);
  await enableRecipes(page);

  await recipesTab(page).click();
  await createHousehold(page, "Solo");
  await back(page);
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();

  await createRecipeCollection(page, "Family");
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "Collections", exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: /Solo/ })).toBeVisible();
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
    await expect(guest.getByRole("heading", { name: "Create or join a household" })).toBeVisible();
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
    await expect(guest.getByRole("menuitem", { name: "Save a copy" })).toHaveCount(0);
    await guest.getByRole("menuitem", { name: "Save a reference" }).click();
    const save = guest.locator('wa-dialog[label="Save a reference"]');
    await expect(save.getByRole("combobox", { name: "Save to" })).toHaveValue("Guest collection");
    await save.getByRole("button", { name: "Save a reference" }).click();
    await expect(guest.getByRole("heading", { name: "Guest collection" })).toBeVisible();
    await expect(guest.getByRole("link", { name: "Tomato soup" })).toBeVisible();
    await recipesTab(guest).click();
    await createHousehold(guest, "Guest home");
    await guest.goto(recipeUrl);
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

const createHousehold = async (page: Page, name = "Home") => {
  await page.getByRole("button", { name: "New household" }).click();
  const dialog = page.locator('wa-dialog[label="New household"]');
  await dialog.getByRole("textbox", { name: "Household" }).fill(name);
  await dialog.getByRole("button", { name: "New household" }).click();
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
};

const saveRecipe = async (page: Page, name: string, expectedOwner: string) => {
  await page.getByRole("textbox", { name: "Recipe name" }).fill(name);
  await page.getByRole("spinbutton", { name: "Yield" }).fill("2");
  await page.getByRole("textbox", { name: "Ingredient", exact: true }).fill("Tomatoes");
  await page.getByRole("button", { name: "Save recipe" }).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  const saved = await page.request.get(`/api${new URL(page.url()).pathname}`);
  expect(await saved.json()).toMatchObject({ name, ownerId: expectedOwner });
};

test("recipes created in a household belong to it even when the default differs", async ({
  page,
}) => {
  await enableRecipes(page);
  await page.goto("/recipes");
  await createHousehold(page, "Solo");
  await back(page);
  await createHousehold(page);
  const homeID = new URL(page.url()).pathname.split("/").pop()!;
  const add = page.getByRole("link", { name: "Add recipe" });
  const owner = page.getByRole("combobox", { name: "Recipe owner" });
  await add.click();
  await expect(page.getByRole("textbox", { name: "Recipe name" })).toBeVisible();
  await expect(owner).toHaveCount(0);
  await saveRecipe(page, "Soup", homeID);
  await recipesTab(page).click();
  const solo = page.getByRole("link", { name: /Solo/ });
  const home = page.getByRole("link", { name: /Home/ });
  const setDefault = page.getByRole("menuitem", { name: "Set as default owner" });
  await expect(solo.getByText("Default owner")).toBeVisible();
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await setDefault.click();
  await expect(home.getByText("Default owner")).toBeVisible();
  await page.reload();
  await expect(home.getByText("Default owner")).toBeVisible();
  await solo.click();
  await expect(page.getByText("No recipes yet")).toBeVisible();
  const soloID = new URL(page.url()).pathname.split("/").pop()!;
  await add.click();
  await expect(page.getByRole("textbox", { name: "Recipe name" })).toBeVisible();
  await expect(owner).toHaveCount(0);
  await saveRecipe(page, "Salad", soloID);
  await recipesTab(page).click();
  await page.getByRole("button", { name: "Actions for Solo" }).click();
  await expect(page.getByRole("menuitem", { name: "Invite to household" })).toBeVisible();
  await setDefault.click();
  await expect(solo.getByText("Default owner")).toBeVisible();
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Leave household" }).click();
  await page
    .locator('wa-dialog[label="Leave household"]')
    .getByRole("button", { name: "Leave household" })
    .click();
  await expect(page.getByRole("alert")).toContainText("Another member must join");
});

test("ordinary collections offer the default owner and allow an override", async ({ page }) => {
  await enableRecipes(page);
  await page.goto("/recipes");
  await createHousehold(page, "Solo");
  await back(page);
  await createHousehold(page);
  await back(page);
  const solo = page.getByRole("link", { name: /Solo/ });
  const soloID = (await solo.getAttribute("href"))!.split("/").pop()!;
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Set as default owner" }).click();
  await expect(page.getByRole("link", { name: /Home/ }).getByText("Default owner")).toBeVisible();
  await createRecipeCollection(page, "Friends");
  await page.getByRole("link", { name: "Add recipe" }).click();
  const owner = page.getByRole("combobox", { name: "Recipe owner" });
  await expect(owner).toHaveValue("Home");
  await owner.click();
  await page.getByRole("option", { name: "Solo", exact: true }).click();
  await expect(owner).toHaveValue("Solo");
  await saveRecipe(page, "Pasta", soloID);
  await back(page);
  await expect(page.getByRole("link", { name: "Pasta" })).toBeVisible();
});

test("joins an existing household from the empty state without creating another one", async ({
  page,
  browser,
}) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  await createHousehold(page);
  await back(page);
  await page.evaluate(() =>
    Object.defineProperty(navigator, "share", { value: undefined, configurable: true }),
  );
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Invite to household" }).click();
  const invitation = await page.getByRole("textbox", { name: "Invitation link" }).inputValue();
  const context = await browser.newContext({ locale: "en-US" });
  try {
    const guest = await context.newPage();
    await enableRecipes(guest);
    await recipesTab(guest).click();
    await guest.getByRole("button", { name: "Join a household" }).click();
    await guest.getByRole("textbox", { name: "Invitation link" }).fill(invitation);
    await guest.getByRole("button", { name: "View invitation" }).click();
    await expect(guest.getByText("Household members can edit", { exact: false })).toBeVisible();
    await guest.getByRole("button", { name: "Accept invitation" }).click();
    await expect(guest.getByRole("heading", { name: "Home" })).toBeVisible();
    await back(guest);
    const households = await guest.request.get("/api/recipe-collections");
    expect(await households.json()).toEqual([
      expect.objectContaining({ kind: "household", name: "Home", isDefault: true, shared: true }),
    ]);
  } finally {
    await context.close();
  }
});
