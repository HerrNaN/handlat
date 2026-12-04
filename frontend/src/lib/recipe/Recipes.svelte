<script lang="ts">
  import { createQuery } from "@tanstack/svelte-query";
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/callout/callout.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";

  import { navigate, p, route } from "../../router";
  import { ApiError } from "../api";
  import PageHeader from "../components/PageHeader.svelte";
  import { messages } from "../i18n";
  import EmptyState from "../list/EmptyState.svelte";
  import ListSkeleton from "../list/ListSkeleton.svelte";
  import { session } from "../user/session";
  import { cookbookQuery, cookbooksQuery } from "./api";
  import Cookbooks from "./Cookbooks.svelte";
  import RecipeActions from "./RecipeActions.svelte";

  const chosenID = $derived(route.params.cookbookId);
  const overview = createQuery(() => ({
    ...cookbooksQuery($session?.id),
    enabled: Boolean($session && !chosenID),
  }));
  const cookbookId = $derived(chosenID ?? overview.data?.find((book) => book.isDefault)?.id);
  const collection = createQuery(() => cookbookQuery($session?.id, cookbookId));
  const pending = $derived(cookbookId ? collection.isPending : overview.isPending);
  const failed = $derived(cookbookId ? collection.isError : overview.isError);
  const recipes = $derived(collection.data?.recipes ?? []);
  const title = $derived(
    collection.data
      ? (collection.data.name ?? $messages.cookbooks.defaultName)
      : $messages.nav.recipes,
  );
  const newRecipeURL = $derived(
    cookbookId
      ? p("/recipes/cookbooks/:cookbookId/new", { params: { cookbookId } })
      : p("/recipes/:recipeId", { params: { recipeId: "new" } }),
  );
</script>

{#if !cookbookId && overview.isSuccess}
  <Cookbooks />
{:else}
  <article>
    <PageHeader {title}>
      {#snippet leading()}
        <wa-button href={p("/recipes/cookbooks")} appearance="plain">
          <wa-icon name="arrow-left" label={$messages.common.back}></wa-icon>
        </wa-button>
      {/snippet}
      {#snippet actions()}
        {#if !pending && !failed}
          <wa-button href={newRecipeURL} appearance="plain">
            <wa-icon name="plus" label={$messages.cookbooks.addRecipe}></wa-icon>
          </wa-button>
        {/if}
      {/snippet}
    </PageHeader>

    <div class="content">
      {#if pending}
        <ListSkeleton overview label={$messages.recipes.loading} />
      {:else if failed}
        <aside>
          <wa-callout variant="danger" role="alert">
            <wa-icon slot="icon" name="circle-exclamation"></wa-icon>
            {collection.error instanceof ApiError && collection.error.status === 404
              ? $messages.cookbooks.unavailable
              : $messages.recipes.loadFailed}
          </wa-callout>
          <wa-button onclick={() => (cookbookId ? collection.refetch() : overview.refetch())}
            >{$messages.common.tryAgain}</wa-button
          >
        </aside>
      {:else if recipes.length === 0}
        <EmptyState
          icon="kitchen-set"
          heading={$messages.recipes.emptyTitle}
          description={$messages.recipes.empty}
        >
          <wa-button href={newRecipeURL} appearance="outlined">
            <wa-icon slot="start" name="plus"></wa-icon>
            {$messages.recipes.create}
          </wa-button>
        </EmptyState>
      {:else}
        <ul>
          {#each recipes as recipe (recipe.id)}
            <li>
              <a href={p("/recipes/:recipeId", { params: { recipeId: recipe.id } })}>
                <wa-icon name="kitchen-set" aria-hidden="true"></wa-icon>
                <span>{recipe.name}</span>
              </a>
              {#if $session}
                <RecipeActions
                  {recipe}
                  account={$session.id}
                  onEdit={() => {
                    void navigate("/recipes/:recipeId", {
                      params: { recipeId: recipe.id },
                      search: { edit: true },
                    });
                  }}
                />
              {/if}
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </article>
{/if}

<style>
  article {
    height: 100%;
    display: flex;
    flex-direction: column;
    background-color: var(--wa-color-surface-default);
    overflow: hidden;
  }

  .content {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }

  aside {
    margin: var(--wa-space-s) var(--wa-space-m);
    display: grid;
    gap: var(--wa-space-s);
    justify-items: start;
  }

  wa-callout {
    width: 100%;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: var(--wa-space-2xs);
    display: flex;
    flex-direction: column;
    gap: var(--wa-space-2xs);
  }

  li {
    display: flex;
    align-items: center;
    padding-inline-end: var(--wa-space-xs);
    background-color: var(--wa-color-neutral-fill-quiet);
    border-radius: var(--wa-border-radius-s);
  }

  a {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--wa-space-s);
    padding: var(--wa-space-m);
    text-decoration: none;
    color: var(--wa-color-text-normal);
    border-radius: var(--wa-border-radius-s);
  }

  a > wa-icon {
    flex-shrink: 0;
  }

  a > span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
