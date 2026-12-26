<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import { navigate } from "../../router";
  import { messages } from "../i18n";

  let { recipeCollectionId }: { recipeCollectionId?: string } = $props();
  const create = () =>
    recipeCollectionId
      ? navigate("/recipes/collections/:recipeCollectionId/new", { params: { recipeCollectionId } })
      : navigate("/recipes/:recipeId", { params: { recipeId: "new" } });
</script>

<wa-button onclick={create} variant="brand" size="l">
  <wa-icon slot="start" name="plus" aria-hidden="true"></wa-icon>
  {$messages.recipes.newRecipe}
</wa-button>

<style>
  wa-button {
    position: sticky;
    inset-block-end: var(--wa-space-l);
    flex: none;
    align-self: flex-end;
    margin: auto var(--wa-space-l) var(--wa-space-l);
  }

  wa-button::part(base) {
    box-shadow: var(--wa-shadow-l);
  }
</style>
