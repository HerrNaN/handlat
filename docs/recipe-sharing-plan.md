# Recipe sharing implementation order

Checked steps are implemented in the linked PR.

1. [x] [#138][pr138] Rename cookbook to collection throughout Handlat. Use `recipe_collection_*` for tables and `RecipeCollection*` for code entities.
   - While Recipes is experimental, recipe URLs, invitation links and API contracts may change.
2. [x] [#138][pr138] Start users without a household. Let them create, rename, join and leave households.
   - Prevent the last member from leaving while the household owns recipes.
3. [x] [#138][pr138] Give each recipe one household owner. Make the first household the default.
   - After leaving the default, use the sole remaining household or let the user choose.
   - MCP uses the default unless the request names another household the user belongs to.
4. [x] [#138][pr138] Give each household an internal collection of owned recipes and saved references.
   - Deleting a recipe removes its references. Deleting a collection keeps the recipes intact.
5. [x] [#138][pr138] Migrate from versions 9, 14 and 15 without losing recipe data.
   - Move private recipes and saved personal references to one-person households. Skip empty personal collections. Keep named private cookbooks as collections of references.
   - For each cookbook with multiple members, create a household and keep the cookbook as a collection. Add existing members to both. The household owns the recipes and the collection references them.
   - Remove the old rule that deletes recipes when their collection is deleted.
   - Test upgrades from production (v1.2.0) and Labs (`main`). Include an unnamed shared cookbook. Verify that members join both groups and keep editing rights through the household.
   - Verify that every recipe keeps its ID, name, portions, source and all ingredients in order, including amounts and units.
6. [x] [#138][pr138] Restrict editing and deletion to owners. Let signed-in users read individual recipes by link. Keep browsing and search limited to recipes their households own or have in their collections.
   - Limit MCP access to sole-member households. Require separate consent to create recipes in shared households.
   - Check MCP permissions and household membership for both default and explicit owners. Reject unauthorised requests.
7. [x] [#138][pr138] Show owned and saved recipes together in each household. Allow users to read recipes without a household.
   - Creating a recipe in a collection saves it and its reference in one transaction. Retrying must not add another recipe or reference.
8. [x] [#139][pr139] Let collection members add and remove references without changing ownership, even if they have no household.
9. [x] [#139][pr139] Support transferring ownership, saving a reference and copying one recipe at a time.
   - When copying a recipe in a collection, save the recipe and its reference in one transaction. Test that retries create neither duplicates nor unintended references.
10. [ ] Explain the automatic migration and any changes to recipe access, URLs and APIs in the release notes.

## Future improvements

- [ ] Add plain-text sharing for guests.

[pr138]: https://github.com/HerrNaN/handlat/pull/138
[pr139]: https://github.com/HerrNaN/handlat/pull/139
