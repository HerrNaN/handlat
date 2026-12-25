# Recipe sharing implementation order

Ship steps 1–7 together in the first PR. Steps 8–9 follow in a second PR.

1. Rename cookbook to collection throughout Handlat. Use `recipe_collection_*` for tables and `RecipeCollection*` for code entities.
   - While Recipes is experimental, recipe URLs, invitation links and API contracts may change.
2. Add households, membership and invitations.
   - Prevent the last member from leaving while the household owns recipes.
3. Give each recipe one owner and let users choose a default owner.
   - When users leave their default household, reset their default owner to themselves.
   - When creating a recipe, MCP uses the user's default owner unless the request specifies the user or one of their households.
4. Add recipe references and an internal collection for each user and household.
   - Deleting a recipe removes its references. Deleting a collection keeps the recipes intact.
5. Add a migration after version 14. Populate owners and references before enforcing the new constraints. Set each user's default owner to themselves.
   - Give each user ownership of their private recipes. Keep named private cookbooks as collections of references.
   - For each cookbook with multiple members, create a household and keep the cookbook as a collection. Add existing members to both. The household owns the recipes and the collection references them.
   - Remove the old rule that deletes recipes when their collection is deleted.
   - Test upgrades from production (v1.2.0) and Labs (`main`). Include an unnamed shared cookbook. Verify that members join both groups and keep editing rights through the household.
   - Verify that every recipe keeps its ID, name, portions, source and all ingredients in order, including amounts and units.
6. Restrict editing and deletion to owners. Let signed-in users read individual recipes by link. Keep browsing and search limited to recipes they own or have in their collections.
   - Preserve existing personal-only MCP grants. Support grants that allow household recipe creation.
   - Check MCP permissions and household membership for both default and explicit owners. Reject unauthorised requests.
7. Show owned and saved recipes together in My Recipes and Household Recipes.
   - Creating a recipe in a collection saves it and its reference in one transaction. Retrying must not add another recipe or reference.
8. Let collection members add and remove references without changing ownership.
9. Support transferring ownership, saving a reference and copying one recipe at a time.
   - When copying a recipe in a collection, save the recipe and its reference in one transaction. Test that retries create neither duplicates nor unintended references.
10. Explain the automatic migration and any changes to recipe access, URLs and APIs in the release notes.

## Future improvements

- Add plain-text sharing for guests.
