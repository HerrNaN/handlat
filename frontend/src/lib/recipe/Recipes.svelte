<script lang="ts">
  import { createQuery } from "@tanstack/svelte-query";
  import "@awesome.me/webawesome/dist/components/badge/badge.js";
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
  import { recipeCollectionQuery, recipeCollectionsQuery } from "./api";
  import RecipeActions from "./RecipeActions.svelte";

  const recipeCollectionId = $derived(route.params.recipeCollectionId ?? "");
  const collection = createQuery(() => recipeCollectionQuery($session?.id, recipeCollectionId));
  const overview = createQuery(() => recipeCollectionsQuery($session?.id));
  const canCreate = $derived(overview.data?.some((item) => item.kind === "household"));
  const householdCollection = $derived(
    overview.data?.find((item) => item.id === recipeCollectionId)?.kind === "household",
  );
  const recipes = $derived(collection.data?.recipes ?? []);
  const title = $derived(collection.data?.name ?? $messages.nav.recipes);
  const newRecipeURL = $derived(
    p("/recipes/collections/:recipeCollectionId/new", { params: { recipeCollectionId } }),
  );
</script>

<article>
  <PageHeader {title}>
    {#snippet leading()}
      <wa-button appearance="plain" onclick={() => navigate("/recipes")}>
        <wa-icon name="arrow-left" label={$messages.common.back}></wa-icon>
      </wa-button>
    {/snippet}
    {#snippet actions()}
      {#if collection.isSuccess && canCreate}
        <wa-button href={newRecipeURL} appearance="plain">
          <wa-icon name="plus" label={$messages.collections.addRecipe}></wa-icon>
        </wa-button>
      {/if}
    {/snippet}
  </PageHeader>

  <div class="content">
    {#if collection.isPending}
      <ListSkeleton overview label={$messages.recipes.loading} />
    {:else if collection.isError}
      <aside>
        <wa-callout variant="danger" role="alert">
          <wa-icon slot="icon" name="circle-exclamation"></wa-icon>
          {collection.error instanceof ApiError && collection.error.status === 404
            ? $messages.collections.unavailable
            : $messages.recipes.loadFailed}
        </wa-callout>
        <wa-button onclick={() => collection.refetch()}>{$messages.common.tryAgain}</wa-button>
      </aside>
    {:else if recipes.length === 0}
      <EmptyState
        icon="kitchen-set"
        heading={$messages.recipes.emptyTitle}
        description={canCreate
          ? householdCollection
            ? $messages.recipes.householdEmpty(title)
            : $messages.recipes.empty
          : $messages.collections.setupInfo}
      >
        {#if canCreate}<wa-button href={newRecipeURL} appearance="outlined">
            <wa-icon slot="start" name="plus"></wa-icon>
            {$messages.recipes.create}
          </wa-button>
        {:else}
          <wa-button href={p("/recipes")}>{$messages.collections.setup}</wa-button>
        {/if}
      </EmptyState>
    {:else}
      <ul>
        {#each recipes as recipe (recipe.id)}
          <li>
            <a
              href={p("/recipes/:recipeId", { params: { recipeId: recipe.id } })}
              data-state={JSON.stringify(recipeCollectionId)}
            >
              <wa-icon name="kitchen-set" aria-hidden="true"></wa-icon>
              <span>{recipe.name}</span>
              {#if recipe.referenced}
                <wa-badge variant="neutral" appearance="filled" pill>
                  <wa-icon name="link" aria-hidden="true"></wa-icon>
                  {$messages.recipes.reference}
                </wa-badge>
              {/if}
            </a>
            {#if $session}
              <RecipeActions
                {recipe}
                collections={overview.data}
                current={recipeCollectionId}
                account={$session.id}
                onEdit={() => {
                  void navigate("/recipes/:recipeId", {
                    params: { recipeId: recipe.id },
                    search: { edit: true },
                    state: recipeCollectionId,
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

  wa-badge {
    flex-shrink: 0;
    margin-inline-start: auto;
  }

  wa-badge wa-icon {
    margin-inline-end: var(--wa-space-2xs);
  }
</style>
