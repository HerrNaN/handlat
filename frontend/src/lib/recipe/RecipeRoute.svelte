<script lang="ts">
  import { route } from "../../router";
  import { session } from "../user/session";
  import RecipePage from "./RecipePage.svelte";
</script>

{#if $session}
  {@const recipeCollectionId = route.params.recipeCollectionId}
  {@const id = recipeCollectionId ? "new" : route.params.recipeId}
  {#if id}
    {#key `${$session.id}:${id}:${recipeCollectionId ?? ""}`}
      <RecipePage {id} account={$session.id} selectedID={recipeCollectionId} />
    {/key}
  {/if}
{/if}
