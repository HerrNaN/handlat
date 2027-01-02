# Recipe sharing

## Glossary

- **Household** — One or more people who own and edit recipes together.
- **Owner** — The household responsible for a recipe.
- **Collection** — Recipes that members organise and share by reference.
- **Internal collection** — A household’s own recipes and saved references.
- **Reference** — A link to the original recipe that always shows its latest version.
- **Copy** — A new recipe that can change independently of the original.

## How they fit together

![Users can join households and collections. Each recipe belongs to one household and appears in its internal collection. Both kinds of collection can store references.](recipe-sharing.svg)

## Getting started

You start without a household. You can read recipes by link when signed
in and join or create collections. To create or copy a recipe, create a
household for yourself or join one by invitation.

You can belong to any number of households. Members can rename their
household, invite others and leave. The last member can only leave when
the household owns no recipes.

## Who owns a recipe?

Each recipe belongs to one household. Its members can edit or delete it.
Creating a recipe in a household makes that household the owner.

Your first household becomes your default. You can change it. If you
leave your default household, the only remaining household becomes the
default. If several remain, choose one. MCP uses your default unless
you specify a household.

## How do collections work?

Each household has one internal collection. Owned recipes appear
automatically alongside saved references. Membership follows the household.

Other collections have their own members. Members can save and remove
references without changing ownership. Creating or copying a recipe
in a collection lets you choose its household and saves a reference there.

- **Transfer ownership.** You must belong to both the current and the new household. Existing references still work.
- **Add to collection.** Save a link to the original. The **Linked recipe** badge identifies these recipes. Removing the link leaves the original intact.
- **Save a copy.** Choose the household for an independent recipe.

## Upgrade notes

When you upgrade from v1.2.0, Handlat puts your recipes in a household
called My Recipes. You are its only member and it becomes your default.
If you have no recipes, Handlat skips this step.

Labs databases on schema 14 upgrade automatically. Handlat removes empty,
unnamed cookbooks with just one member, including their invitations.
Each remaining cookbook becomes one household with the same members and
recipes. If you have several households, open the menu next to one on the
Recipes page and choose **Set as default household**.

Recipe links still work. Anyone signed in with the link can now read the
recipe. Old cookbook links do not redirect. Replace `/recipes/cookbooks/{id}`
with `/recipes/collections/{id}`. For a retained cookbook, an unused,
unexpired invitation still works at `/invitations/recipe-collections/{token}`.
You can also send a new invitation.

API clients should use
`/api/recipe-collections` and `/api/invitations/recipe-collections/{token}`.
Recipe creation accepts `ownerId` and `recipeCollectionId`.

Use `DELETE /api/recipe-collections/{id}/membership` to leave a shared
household or collection. Only the last member can delete it with
`DELETE /api/recipe-collections/{id}`. If membership changes and the action
no longer applies, the server returns `409 membership_changed`. Refresh
the list and ask the user to confirm again.

MCP has the same recipe permissions as you. It can list, create, read,
update and delete recipes in households you belong to and collections you
can access. Use the `householdId` from the collection API as `ownerId`.
The `personal` option no longer exists.
