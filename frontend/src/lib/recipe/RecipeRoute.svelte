<script lang="ts">
  import { isRecipeLink, route } from "../../router";
  import Authenticate from "../user/Authenticate.svelte";
  import { session } from "../user/session";
  import RecipePage from "./RecipePage.svelte";
</script>

{#if $session}
  {@const recipeCollectionId = route.params.recipeCollectionId}
  {@const id = recipeCollectionId ? "new" : route.params.recipeId}
  {#if id}
    {#key `${$session.id}:${id}:${recipeCollectionId ?? ""}:${route.search.edit === true}`}
      <RecipePage {id} account={$session.id} selectedID={recipeCollectionId} />
    {/key}
  {/if}
{:else if isRecipeLink(route.pathname)}
  <Authenticate />
{/if}
