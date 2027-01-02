import { randomUUID } from "node:crypto";

import { expect, test, type Page } from "@playwright/test";

test.use({ viewport: { width: 390, height: 800 }, isMobile: true, hasTouch: true });

const recipesTab = (page: Page) =>
  page.getByRole("navigation").getByRole("button", { name: "Recipes", exact: true });

const createRecipeCollection = async (page: Page, name: string) => {
  await page.getByRole("button", { name: /^(?:New|Create) collection/ }).click();
  const dialog = page.locator('wa-dialog[label="New collection"]');
  await expect(dialog.getByRole("heading", { name: "New collection" })).toBeVisible();
  await expect(dialog.locator('[slot="label"] wa-icon[name="book"]')).toBeVisible();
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

test("starts without a household and lets the last member delete an empty one", async ({
  page,
}) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  const setup = page.getByRole("heading", { name: "Get started with recipes" });
  await expect(setup).toBeVisible();
  await expect(page.getByRole("button", { name: "New recipe" })).toHaveCount(0);
  const setupButtons = page.locator("section wa-button");
  await expect(setupButtons).toHaveCount(2);
  await expect(setupButtons.nth(0)).toHaveText("Create household");
  await expect(setupButtons.nth(0)).toHaveAttribute("variant", "brand");
  await expect(setupButtons.nth(1)).toHaveText("Create collection");
  await expect(setupButtons.nth(1)).toHaveAttribute("variant", "brand");
  await expect(setupButtons.nth(1)).toHaveAttribute("appearance", "plain");
  await expect(page.getByText(/just for yourself or invite others/)).toBeVisible();
  await expect(
    page.getByText(/Everyone in the collection can add or remove recipes/),
  ).toBeVisible();
  await expect(page.locator("section .setup p strong")).toHaveText(["household", "collection"]);
  await expect(page.getByText("or", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Join with an invitation link" })).toHaveCount(0);
  await createHousehold(page);
  await back(page);
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Rename household" }).click();
  const rename = page.locator('wa-dialog[label="Rename household"]');
  await rename.getByRole("textbox").fill("Garden");
  await rename.getByRole("button", { name: "Save" }).click();
  await page.getByRole("button", { name: "Actions for Garden" }).click();
  const remove = page.getByRole("menuitem", { name: "Delete household" });
  await expect(remove.locator('wa-icon[name="trash-can"]')).toBeVisible();
  await remove.click();
  const confirmation = page.locator('wa-dialog[label="Delete household"]');
  await expect(confirmation.getByText("Delete this household?", { exact: false })).toBeVisible();
  await confirmation.getByRole("button", { name: "Delete household" }).click();
  await expect(setup).toBeVisible();
  await page.reload();
  await expect(setup).toBeVisible();
});

test("explains households and linked recipes in Swedish", async ({ page }) => {
  await enableRecipes(page);
  await page.getByRole("radio", { name: "Svenska", exact: true }).click();
  await page.getByRole("button", { name: "Recept", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Kom igång med recept" })).toBeVisible();
  await expect(page.getByText(/ett hushåll för dig själv/)).toBeVisible();
  await expect(page.getByText(/Alla i samlingen kan lägga till och ta bort recept/)).toBeVisible();

  await page.getByRole("button", { name: "Skapa samling" }).click();
  const dialog = page.locator('wa-dialog[label="Ny samling"]');
  await dialog.getByRole("textbox", { name: "Samlingens namn" }).fill("Matklubben");
  await dialog.getByRole("button", { name: "Skapa samling" }).click();
  await expect(page.getByText(/Öppna ett recept och välj ”Lägg till i samling”/)).toBeVisible();

  await page.getByRole("link", { name: "Gå till Recept" }).click();
  await page.getByRole("button", { name: "Skapa hushåll" }).click();
  const household = page.locator('wa-dialog[label="Nytt hushåll"]');
  await household.getByRole("textbox", { name: "Hushåll" }).fill("Hemma");
  await household.getByRole("button", { name: "Skapa hushåll" }).click();
  await expect(
    page.getByText(/automatiskt alla recept som tillhör hushållet ”Hemma”/),
  ).toBeVisible();
  await page.getByRole("button", { name: "Tillbaka" }).click();
  await page.getByRole("link", { name: "Matklubben" }).click();
  await page.getByRole("button", { name: "Nytt recept" }).click();
  await expect(page.getByText(/Alla i hushållet ”Hemma” kan redigera/)).toBeVisible();
  await expect(page.getByText("Receptet visas också i samlingen ”Matklubben”.")).toBeVisible();
  await page.getByRole("textbox", { name: "Receptnamn" }).fill("Soppa");
  await page.getByRole("textbox", { name: "Ingrediens", exact: true }).fill("Potatis");
  await page.getByRole("button", { name: "Spara recept" }).click();
  await page.getByRole("button", { name: "Tillbaka" }).click();
  await expect(page.getByRole("link", { name: /Soppa/ }).getByText("Länkat recept")).toBeVisible();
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
  await expect(page.getByRole("heading", { name: "Recipes", exact: true })).toBeVisible();

  await createRecipeCollection(page, "Family");
  await recipesTab(page).click();
  await expect(page.getByRole("heading", { name: "Recipes", exact: true })).toBeVisible();
  const soloLink = page.getByRole("link", { name: "Solo", exact: true });
  const familyLink = page.getByRole("link", { name: "Family", exact: true });
  await expect(soloLink).toBeVisible();
  await expect(familyLink).toBeVisible();
  const height = await soloLink.evaluate((link) => link.getBoundingClientRect().height);
  expect(await familyLink.evaluate((link) => link.getBoundingClientRect().height)).toBe(height);
  await expect(familyLink.locator("wa-badge")).toHaveCount(0);
  await expect(soloLink.locator("wa-badge")).toHaveText(["Household"]);
  await expect(page.locator("li a > wa-icon")).toHaveCount(0);
  await familyLink.click();
  await expect(page.getByRole("heading", { name: "Family", exact: true })).toBeVisible();
  const familyActions = page.getByRole("button", { name: "Actions for Family" });

  await page.getByRole("button", { name: "New recipe", exact: true }).click();
  await expect(
    page.getByText(/Everyone in the “Solo” household can edit and delete/),
  ).toBeVisible();
  await expect(page.getByText("This recipe will also appear in “Family”.")).toBeVisible();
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
  await expect(page.getByRole("heading", { name: "Recipes", exact: true })).toBeVisible();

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
  await expect(sharing.locator("wa-callout")).toHaveCount(0);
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
    await expect(guest.getByText(/Joining doesn’t give you permission to edit/)).toBeVisible();
    await guest.getByRole("button", { name: "Create Account" }).click();
    await guest.getByRole("button", { name: "Accept invitation" }).click();
    await expect(guest.getByRole("heading", { name: "Family", exact: true })).toBeVisible();

    await expect(
      guest.getByRole("link", { name: "Tomato soup" }).getByText("Linked recipe"),
    ).toBeVisible();
    await guest.getByRole("button", { name: "Actions for Tomato soup" }).click();
    await expect(guest.getByRole("menuitem")).toHaveText(["Remove from collection"]);
    await guest.keyboard.press("Escape");
    await guest.getByRole("link", { name: "Tomato soup" }).click();
    await expect(guest.getByRole("heading", { name: "Tomato soup" })).toBeVisible();
    await expect(guest.getByRole("button", { name: "Edit", exact: true })).toHaveCount(0);
    await expect(guest.getByRole("button", { name: "Actions for Tomato soup" })).toHaveCount(0);
    await recipesTab(guest).click();
    await expect(guest.getByRole("heading", { name: "Get started with recipes" })).toBeVisible();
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
    await expect(guest.getByRole("heading", { name: "Recipes", exact: true })).toBeVisible();
    await guest.goto(recipeUrl);
    await expect(guest.getByRole("heading", { name: "Tomato soup" })).toBeVisible();
    await expect(guest.getByRole("button", { name: "Actions for Tomato soup" })).toBeVisible();
    await back(guest);
    await expect(guest).toHaveURL(/\/recipes$/);

    await guest.goto(recipeUrl);
    await guest.getByRole("button", { name: "Actions for Tomato soup" }).click();
    await expect(guest.getByRole("menuitem", { name: "Save a copy" })).toHaveCount(0);
    await guest.getByRole("menuitem", { name: "Add to collection" }).click();
    const save = guest.locator('wa-dialog[label="Add to collection"]');
    await expect(save.getByRole("combobox", { name: "Collection" })).toHaveValue(
      "Guest collection",
    );
    await save.getByRole("button", { name: "Add to collection" }).click();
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
  await page.getByRole("button", { name: /^(?:Create|New) household/i }).click();
  await nameHousehold(page, name);
};

const nameHousehold = async (page: Page, name: string) => {
  const dialog = page.locator('wa-dialog[label="New household"]');
  await expect(dialog.getByRole("heading", { name: "New household" })).toBeVisible();
  await expect(dialog.locator('[slot="label"] wa-icon[name="house"]')).toBeVisible();
  await expect(dialog).toContainText("You can invite others later.");
  await dialog.getByRole("textbox", { name: "Household" }).fill(name);
  await dialog.getByRole("button", { name: "Create household" }).click();
  await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();
  await expect(
    page.getByText(`every recipe that belongs to the “${name}” household`),
  ).toBeVisible();
};

const householdIdFor = async (page: Page, collectionId: string) => {
  const response = await page.request.get("/api/recipe-collections");
  expect(response.ok()).toBeTruthy();
  const collections = (await response.json()) as Array<{ id: string; householdId?: string }>;
  const householdId = collections.find((item) => item.id === collectionId)?.householdId;
  expect(householdId).toBeTruthy();
  return householdId!;
};

const saveRecipe = async (page: Page, name: string, expectedCollection: string) => {
  await page.getByRole("textbox", { name: "Recipe name" }).fill(name);
  await page.getByRole("spinbutton", { name: "Yield" }).fill("2");
  await page.getByRole("textbox", { name: "Ingredient", exact: true }).fill("Tomatoes");
  await page.getByRole("button", { name: "Save recipe" }).click();
  await expect(page.getByRole("heading", { name })).toBeVisible();
  const saved = await page.request.get(`/api${new URL(page.url()).pathname}`);
  expect(await saved.json()).toMatchObject({
    name,
    ownerId: await householdIdFor(page, expectedCollection),
  });
};

test("recipes created in a household belong to it even when the default differs", async ({
  page,
}) => {
  await enableRecipes(page);
  await page.goto("/recipes");
  await createHousehold(page, "Solo");
  await back(page);
  await page.getByRole("button", { name: /^New collection/ }).click();
  await page.getByRole("textbox", { name: "Collection name" }).fill("Draft");
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  await page.getByRole("button", { name: /^New household/ }).click();
  await expect(page.getByRole("textbox", { name: "Household" })).toHaveValue("");
  await nameHousehold(page, "Home");
  const homeID = new URL(page.url()).pathname.split("/").pop()!;
  const add = page.getByRole("button", { name: "New recipe" });
  const owner = page.getByRole("combobox", { name: "Household" });
  await add.click();
  await expect(page.getByRole("textbox", { name: "Recipe name" })).toBeVisible();
  await expect(owner).toHaveCount(0);
  await saveRecipe(page, "Soup", homeID);
  await recipesTab(page).click();
  const solo = page.getByRole("link", { name: /Solo/ });
  const home = page.getByRole("link", { name: /Home/ });
  const setDefault = page.getByRole("menuitem", { name: "Set as default household" });
  await expect(solo.locator("wa-badge")).toHaveText(["Default", "Household"]);
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await setDefault.click();
  await expect(home.getByText("Default")).toBeVisible();
  await page.reload();
  await expect(home.getByText("Default")).toBeVisible();
  await solo.click();
  await expect(page.getByText("No recipes yet")).toBeVisible();
  const soloID = new URL(page.url()).pathname.split("/").pop()!;
  await add.click();
  await expect(page.getByRole("textbox", { name: "Recipe name" })).toBeVisible();
  await expect(owner).toHaveCount(0);
  await saveRecipe(page, "Salad", soloID);
  await recipesTab(page).click();
  await page.getByRole("button", { name: "Actions for Solo" }).click();
  await expect(page.getByRole("menuitem", { name: "Send invite…" })).toBeVisible();
  await setDefault.click();
  await expect(solo.getByText("Default")).toBeVisible();
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Delete household" }).click();
  const dialog = page.locator('wa-dialog[label="Delete household"]');
  await expect(dialog).toContainText("This household owns 1 recipe.");
  await expect(dialog.getByRole("button", { name: "Delete household" })).toBeDisabled();
});

test("household deletion counts only owned recipes and preserves referenced originals", async ({
  page,
}) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  await createHousehold(page, "Solo");
  const solo = new URL(page.url()).pathname.split("/").pop()!;
  await back(page);
  await createHousehold(page, "Home");
  const home = new URL(page.url()).pathname.split("/").pop()!;
  const soloHousehold = await householdIdFor(page, solo);
  const homeHousehold = await householdIdFor(page, home);
  const original = randomUUID();
  const owned = [randomUUID(), randomUUID()];
  for (const id of [original, ...owned]) {
    const saved = await page.request.post("/api/recipes", {
      data: {
        id,
        name: "Soup",
        portions: 2,
        ingredients: [{ name: "Tomatoes" }],
        ownerId: id === original ? soloHousehold : homeHousehold,
        recipeCollectionId: home,
      },
    });
    await expect(saved).toBeOK();
  }
  await back(page);
  const openDelete = async () => {
    await page.getByRole("button", { name: "Actions for Home" }).click();
    await page.getByRole("menuitem", { name: "Delete household" }).click();
  };
  await openDelete();
  const dialog = page.locator('wa-dialog[label="Delete household"]');
  const remove = dialog.getByRole("button", { name: "Delete household" });
  await expect(dialog).toContainText("This household owns 2 recipes.");
  await expect(remove).toBeDisabled();
  await dialog.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("dialog", { name: "Delete household" })).toBeHidden();
  for (const id of owned) {
    const transfer = await page.request.put(`/api/recipes/${id}/owner/${soloHousehold}`);
    await expect(transfer).toBeOK();
  }
  await openDelete();
  await expect(dialog).toContainText("It owns no recipes.");
  await remove.click();
  await expect(page.getByRole("link", { name: /Home/ })).toHaveCount(0);
  const kept = await page.request.get(`/api/recipes/${original}`);
  await expect(kept).toBeOK();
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
  await page.getByRole("menuitem", { name: "Set as default household" }).click();
  await expect(page.getByRole("link", { name: /Home/ }).getByText("Default")).toBeVisible();
  await createRecipeCollection(page, "Friends");
  await page.getByRole("button", { name: "New recipe" }).click();
  const owner = page.getByRole("combobox", { name: "Household" });
  await expect(owner).toHaveValue("Home");
  await expect(
    page.getByText("Everyone in this household can edit and delete this recipe."),
  ).toBeVisible();
  await expect(page.getByText("This recipe will also appear in “Friends”.")).toBeVisible();
  await owner.click();
  await page.getByRole("option", { name: "Solo", exact: true }).click();
  await expect(owner).toHaveValue("Solo");
  await saveRecipe(page, "Pasta", soloID);
  await back(page);
  await expect(page.getByRole("link", { name: "Pasta" })).toBeVisible();
});

test("recipe menus follow household membership within a shared collection", async ({
  page,
  browser,
}) => {
  const context = await browser.newContext({ locale: "en-US" });
  try {
    const friend = await context.newPage();
    await enableRecipes(page);
    await enableRecipes(friend);
    const collections = "/api/recipe-collections";
    const create = async (member: Page, name: string, household = true) => {
      const response = await member.request.post(collections, { data: { name, household } });
      await expect(response).toBeOK();
      return (await response.json()).id as string;
    };
    const mineCollection = await create(page, "Home");
    const theirsCollection = await create(friend, "Maya’s kitchen");
    const sharedCollection = await create(friend, "Sunday kitchen");
    const club = await create(friend, "Dinner club", false);
    const householdIdFor = async (member: Page, collectionId: string) => {
      const response = await member.request.get(collections);
      await expect(response).toBeOK();
      const list = (await response.json()) as Array<{ id: string; householdId?: string }>;
      const householdId = list.find((item) => item.id === collectionId)?.householdId;
      expect(householdId).toBeTruthy();
      return householdId!;
    };
    const mine = await householdIdFor(page, mineCollection);
    const theirs = await householdIdFor(friend, theirsCollection);
    const shared = await householdIdFor(friend, sharedCollection);
    for (const id of [sharedCollection, club]) {
      const invite = await friend.request.post(`${collections}/${id}/invitations`);
      await expect(invite).toBeOK();
      const { token } = await invite.json();
      const accepted = await page.request.post(
        `/api/invitations/recipe-collections/${token}/accept`,
      );
      await expect(accepted).toBeOK();
    }

    await page.goto("/recipes");
    await page.getByRole("button", { name: "Actions for Sunday kitchen" }).click();
    await page.getByRole("menuitem", { name: "Set as default household" }).click();
    await expect(page.getByRole("link", { name: /Sunday kitchen/ }).locator("wa-badge")).toHaveText(
      ["Default", "Household", "Shared"],
    );

    const recipes = [
      { name: "Lasagne", ownerId: mine, author: page },
      { name: "Lemon tart", ownerId: theirs, author: friend },
      { name: "Garlic bread", ownerId: shared, author: friend },
    ];
    for (const { name, ownerId, author } of recipes) {
      const saved = await author.request.post("/api/recipes", {
        data: {
          id: randomUUID(),
          name,
          ownerId,
          recipeCollectionId: club,
          portions: 4,
          ingredients: [{ name: "Salt" }],
        },
      });
      await expect(saved).toBeOK();
    }
    for (const member of [page, friend]) {
      await member.goto(`/recipes/collections/${club}`);
      for (const { name, ownerId, author } of recipes) {
        const canEdit = ownerId === shared || member === author;
        const row = member.getByRole("listitem").filter({ hasText: name });
        await row.getByRole("button", { name: `Actions for ${name}` }).click();
        await expect(row.getByRole("menuitem", { name: "Save a copy" })).toBeVisible();
        for (const action of ["Edit recipe", "Transfer ownership", "Delete recipe"]) {
          await expect(row.getByRole("menuitem", { name: action })).toHaveCount(canEdit ? 1 : 0);
        }
        await member.keyboard.press("Escape");
      }
    }
  } finally {
    await context.close();
  }
});

test("shows the invite dialog before sharing a household invite", async ({ page }) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  await createHousehold(page);
  await back(page);
  await page.evaluate(() => {
    Object.defineProperty(navigator, "share", {
      value: async (data: ShareData) => {
        window.sessionStorage.setItem("shared", JSON.stringify(data));
      },
    });
  });
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Send invite…" }).click();
  const dialog = page.locator('wa-dialog[label="Invite to household"]');
  await expect(dialog.locator('wa-callout[variant="warning"]')).toContainText(
    "Household members can edit and delete all recipes the household owns.",
  );
  await expect.poll(() => page.evaluate(() => sessionStorage.getItem("shared"))).toBeNull();
  await dialog.getByRole("button", { name: "Share invitation" }).click();
  await expect.poll(() => page.evaluate(() => sessionStorage.getItem("shared"))).toBeTruthy();
  const data = await page.evaluate(() => JSON.parse(sessionStorage.getItem("shared")!));
  expect(data.title).toBe("Home");
  expect(new URL(data.url).pathname).toMatch(/^\/invitations\/recipe-collections\/[^/]+$/);
  await expect(page.getByRole("dialog", { name: "Invite to household" })).toHaveCount(0);
});

test("rejects stale household deletion and departure confirmations", async ({ page, browser }) => {
  const context = await browser.newContext({ locale: "en-US" });
  try {
    const guest = await context.newPage();
    await enableRecipes(page);
    await enableRecipes(guest);
    await page.goto("/recipes");
    await createHousehold(page);
    const id = new URL(page.url()).pathname.split("/").pop()!;
    const path = `/api/recipe-collections/${id}`;
    const invite = await page.request.post(`${path}/invitations`);
    await expect(invite).toBeOK();
    const { token } = await invite.json();
    await back(page);
    const actions = page.getByRole("button", { name: "Actions for Home" });
    const checkConflict = async (label: string, changeMembership: () => Promise<void>) => {
      await actions.click();
      await page.getByRole("menuitem", { name: label }).click();
      const dialog = page.locator(`wa-dialog[label="${label}"]`);
      const confirm = dialog.getByRole("button", { name: label });
      await expect(confirm).toBeEnabled();
      await changeMembership();
      await confirm.click();
      await expect(dialog.getByRole("alert")).toContainText("Membership changed");
      await expect(confirm).toBeDisabled();
      await dialog.getByRole("button", { name: "Cancel" }).click();
    };
    await checkConflict("Delete household", async () => {
      await expect(
        await guest.request.post(`/api/invitations/recipe-collections/${token}/accept`),
      ).toBeOK();
    });
    await checkConflict("Leave household", async () => {
      await expect(await guest.request.delete(`${path}/membership`)).toBeOK();
    });
    await expect(await page.request.get(path)).toBeOK();
    await actions.click();
    await expect(page.getByRole("menuitem", { name: "Delete household" })).toBeVisible();
  } finally {
    await context.close();
  }
});

test("joins an existing household from an invitation link without creating another one", async ({
  page,
  browser,
}) => {
  await enableRecipes(page);
  await recipesTab(page).click();
  await createHousehold(page);
  await back(page);
  await page.evaluate(() => {
    Object.defineProperty(navigator, "share", { value: undefined, configurable: true });
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: async (text: string) => sessionStorage.setItem("copied", text) },
    });
  });
  await page.getByRole("button", { name: "Actions for Home" }).click();
  await page.getByRole("menuitem", { name: "Send invite…" }).click();
  const inviteDialog = page.locator('wa-dialog[label="Invite to household"]');
  await expect(inviteDialog.locator('wa-callout[variant="warning"]')).toContainText(
    "Household members can edit and delete all recipes the household owns.",
  );
  const invitation = await inviteDialog
    .getByRole("textbox", { name: "Invitation link" })
    .inputValue();
  await page.getByRole("button", { name: "Copy link" }).click();
  await expect.poll(() => page.evaluate(() => sessionStorage.getItem("copied"))).toBe(invitation);
  const context = await browser.newContext({ locale: "en-US" });
  try {
    const guest = await context.newPage();
    await enableRecipes(guest);
    await guest.goto(invitation);
    await expect(guest.getByText("Household members can edit", { exact: false })).toBeVisible();
    await guest.getByRole("button", { name: "Accept invitation" }).click();
    await expect(guest.getByRole("heading", { name: "Home" })).toBeVisible();
    await back(guest);
    await expect(guest.getByRole("link", { name: /Home/ }).locator("wa-badge")).toHaveText([
      "Household",
      "Shared",
    ]);
    const households = await guest.request.get("/api/recipe-collections");
    expect(await households.json()).toEqual([
      expect.objectContaining({ kind: "household", name: "Home", isDefault: true, shared: true }),
    ]);
    await guest.getByRole("button", { name: "Actions for Home" }).click();
    const leave = guest.getByRole("menuitem", { name: "Leave household" });
    await expect(leave.locator('wa-icon[name="arrow-right-from-bracket"]')).toBeVisible();
    await leave.click();
    await guest
      .locator('wa-dialog[label="Leave household"]')
      .getByRole("button", { name: "Leave household" })
      .click();
    await expect(guest.getByRole("link", { name: /Home/ })).toHaveCount(0);
    await page.reload();
    await page.getByRole("button", { name: "Actions for Home" }).click();
    await expect(page.getByRole("menuitem", { name: "Delete household" })).toBeVisible();
  } finally {
    await context.close();
  }
});
