# Recipe sharing

## Glossary

- **Owner** — The person or household responsible for a recipe. Only the owner can edit it.
- **Household** — A group of people who own and edit recipes together.
- **Collection** — A set of recipes you can organise and share with others.
- **Internal collection** — Where Handlat stores references saved by a person or household.
- **My Recipes** — Recipes you own and recipes you've saved for yourself.
- **Household Recipes** — Recipes your household owns and recipes its members have saved for the household.
- **Reference** — A link to the original recipe that always shows its latest version.
- **Copy** — A new recipe that can change independently of the original.

## How they fit together

![Users and households own recipes and each have one internal collection. Owned recipes appear automatically. Both types of collection can store references.](recipe-sharing.svg)

## How many households can I join?

You can belong to zero or more households and join any number of shared
collections. When you create or join a household, your existing recipes
stay yours.

## Who can read and edit recipes?

Anyone signed in to Handlat can read a recipe with its link.

You own recipes you create in My Recipes. A household owns recipes
created in its internal collection.

When creating a recipe in another collection or saving a copy, you can
choose the owner. The default is you, but you can set a household as
your default owner. MCP uses this default unless you specify an owner.

## How do collections work?

Each person and each household has one internal collection. Owned recipes
appear automatically alongside saved references. Only the references need
to be stored in the collection.

Only you manage your internal collection. Household members manage theirs
together. You can add or remove references, but you can't share, leave or
delete an internal collection directly.

Collections you create have their own members. Members can add or remove
references without changing ownership. Creating or copying a recipe in
one of these collections adds a reference there.

## What can I do from My Recipes?

The MVP supports all three actions one recipe at a time.

- **Transfer ownership.** Move a recipe you own to a household. It leaves My Recipes. Existing references still work.
- **Save a reference.** Save the recipe for yourself, for a household or
  in a collection. Removing the reference leaves the original intact.
- **Save a copy.** Choose who owns the new recipe and where to save it.

## Upgrade notes

Handlat migrates recipes automatically. Personal recipes stay with their
owner. Named private cookbooks become collections. Each shared cookbook
becomes a collection and a household with the same members. The household
owns the recipes so members keep their editing rights. Everyone starts
with personal ownership as their default.

Recipe links still work. Anyone signed in with the link can now read the
recipe. Replace experimental cookbook URLs and send fresh invitations.
Collection pages use `/recipes/collections/{id}`. API clients should use
`/api/recipe-collections` and `/api/invitations/recipe-collections/{token}`.
Recipe creation accepts `ownerId` and `recipeCollectionId` in place of
`cookbookId`.

Existing MCP connections keep personal access. Reconnect and allow
household creation to use a household as the default or explicit owner.
Use `personal` or the household ID from its collection URL as `ownerId`.
