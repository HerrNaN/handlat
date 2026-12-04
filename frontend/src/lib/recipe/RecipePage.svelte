<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import { createQuery } from "@tanstack/svelte-query";

  import { navigate, route } from "../../router";
  import { ApiError } from "../api";
  import PageHeader from "../components/PageHeader.svelte";
  import { messages } from "../i18n";
  import { queryClient } from "../query";
  import { session } from "../user/session";
  import {
    getRecipe,
    cookbookQuery,
    cookbooksQuery,
    recipeKey,
    recipesKey,
    type Recipe,
  } from "./api";
  import RecipeActions from "./RecipeActions.svelte";
  import RecipeEditor from "./RecipeEditor.svelte";
  import RecipeIngredients from "./RecipeIngredients.svelte";

  let { id, account, selectedID }: { id: string; account: string; selectedID?: string } = $props();
  const isNew = $derived(id === "new");
  const overview = createQuery(() => ({
    ...cookbooksQuery(account),
    enabled: isNew && !selectedID,
  }));
  const draftCookbookId = $derived(selectedID ?? overview.data?.find((book) => book.isDefault)?.id);
  const collection = createQuery(() => cookbookQuery(account, draftCookbookId));
  const source = $derived(draftCookbookId ? collection : overview);
  const detail = createQuery(() => ({
    queryKey: recipeKey(account, id),
    queryFn: ({ signal }) => getRecipe(id, signal),
    enabled: !isNew,
  }));

  const back = (replace = false) => {
    const cookbookId = isNew ? draftCookbookId : detail.data?.cookbookId;
    return cookbookId
      ? navigate("/recipes/cookbooks/:cookbookId", { params: { cookbookId }, replace })
      : navigate(isNew ? "/recipes" : "/recipes/cookbooks", { replace });
  };
  const editing = $derived(!isNew && route.search.edit === true);
  const closeEditor = () =>
    navigate("/recipes/:recipeId", { params: { recipeId: id }, replace: true });
  const saved = (recipe: Recipe) => {
    if (account !== $session?.id) {
      return;
    }
    queryClient.setQueryData(recipeKey(account, recipe.id), recipe);
    void queryClient.invalidateQueries({ queryKey: recipesKey(account) });
    void navigate("/recipes/:recipeId", { params: { recipeId: recipe.id }, replace: true });
  };
</script>

<article>
  <PageHeader
    title={isNew
      ? $messages.recipes.newRecipe
      : editing
        ? $messages.recipes.edit
        : (detail.data?.name ?? $messages.nav.recipes)}
  >
    {#snippet leading()}
      <wa-button appearance="plain" onclick={() => back()}>
        <wa-icon name="arrow-left" label={$messages.common.back}></wa-icon>
      </wa-button>
    {/snippet}
    {#snippet actions()}
      {#if !isNew && detail.data && !editing}
        <RecipeActions
          recipe={detail.data}
          {account}
          onEdit={() => {
            void navigate("/recipes/:recipeId", {
              params: { recipeId: id },
              search: { edit: true },
              replace: true,
            });
          }}
          onDeleted={() => back(true)}
        />
      {/if}
    {/snippet}
  </PageHeader>
  {#if isNew && source.isSuccess}
    <RecipeEditor cookbookId={draftCookbookId} onSave={saved} onCancel={() => back()} />
  {:else if editing && detail.isSuccess}
    <RecipeEditor recipe={detail.data} onSave={saved} onCancel={closeEditor} />
  {:else}
    <div class="recipe-content">
      <section>
        {#if isNew}
          {#if source.isPending}
            <p role="status">{$messages.recipes.loading}</p>
          {:else if source.isError}
            <p role="alert">{$messages.recipes.loadFailed}</p>
            <wa-button onclick={() => source.refetch()}>{$messages.common.tryAgain}</wa-button>
          {/if}
        {:else if detail.isPending}
          <p role="status">{$messages.recipes.loading}</p>
        {:else if detail.error instanceof ApiError && detail.error.status === 404}
          <p role="alert">{$messages.recipes.unavailable}</p>
        {:else if detail.isError}
          <p role="alert">{$messages.recipes.loadFailed}</p>
          <wa-button onclick={() => detail.refetch()}>{$messages.common.tryAgain}</wa-button>
        {:else if detail.data}
          <RecipeIngredients recipe={detail.data} {account} />
        {/if}
      </section>
    </div>
  {/if}
</article>

<style>
  article {
    --ingredient-row-height: 2.5rem;

    height: 100%;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .recipe-content {
    flex: 1;
    min-block-size: 0;
    overflow-y: auto;
  }

  section {
    max-inline-size: 40rem;
    margin-inline: auto;
    padding: var(--wa-space-l);
  }
</style>
