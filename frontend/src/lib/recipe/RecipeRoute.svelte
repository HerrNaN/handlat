<script lang="ts">
  import { route } from "../../router";
  import { session } from "../user/session";
  import RecipePage from "./RecipePage.svelte";
</script>

{#if $session}
  {@const cookbookId = route.params.cookbookId}
  {@const id = cookbookId ? "new" : route.params.recipeId}
  {#if id}
    {#key `${$session.id}:${id}:${cookbookId ?? ""}`}
      <RecipePage {id} account={$session.id} selectedID={cookbookId} />
    {/key}
  {/if}
{/if}
