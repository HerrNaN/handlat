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
  import { getRecipe, recipeCollectionsQuery, recipeKey, recipesKey, type Recipe } from "./api";
  import RecipeActions from "./RecipeActions.svelte";
  import RecipeEditor from "./RecipeEditor.svelte";
  import RecipeIngredients from "./RecipeIngredients.svelte";

  let { id, account, selectedID }: { id: string; account: string; selectedID?: string } = $props();
  const isNew = $derived(id === "new");
  const overview = createQuery(() => recipeCollectionsQuery(account));
  const origin = $derived(
    selectedID ?? (typeof route.state === "string" ? route.state : undefined),
  );
  const collection = $derived(overview.data?.find((item) => item.id === origin));
  const households = $derived(overview.data?.filter((item) => item.kind === "household") ?? []);
  const detail = createQuery(() => ({
    queryKey: recipeKey(account, id),
    queryFn: ({ signal }) => getRecipe(id, signal),
    enabled: !isNew,
  }));
  const ownerCollection = $derived(
    detail.data?.ownerId
      ? households.find((item) => item.householdId === detail.data?.ownerId)
      : undefined,
  );

  const back = (replace = false) => {
    const recipeCollectionId = collection?.id ?? ownerCollection?.id;
    return recipeCollectionId
      ? navigate("/recipes/collections/:recipeCollectionId", {
          params: { recipeCollectionId },
          replace,
        })
      : navigate("/recipes", { replace });
  };
  // The editor seeds its draft once. Wait for this visit's fetch before using cached data.
  const loadingEdit = $derived(!isNew && route.search.edit === true && !detail.isFetchedAfterMount);
  const editing = $derived(!isNew && detail.data?.ownerId && route.search.edit === true);
  const edit = () =>
    navigate("/recipes/:recipeId", {
      params: { recipeId: id },
      search: { edit: true },
      state: origin,
      replace: true,
    });
  const closeEditor = () =>
    navigate("/recipes/:recipeId", { params: { recipeId: id }, state: origin, replace: true });
  const saved = (recipe: Recipe) => {
    if (account !== $session?.id) {
      return;
    }
    queryClient.setQueryData(recipeKey(account, recipe.id), recipe);
    void queryClient.invalidateQueries({ queryKey: recipesKey(account) });
    void navigate("/recipes/:recipeId", {
      params: { recipeId: recipe.id },
      state: origin,
      replace: true,
    });
  };
</script>

<article>
  {#if isNew && (!selectedID || collection) && households.length}
    <RecipeEditor
      collection={selectedID ? collection : undefined}
      owners={collection?.kind === "household" ? [collection] : households}
      onSave={saved}
      onCancel={() => back()}
    />
  {:else if editing && detail.isSuccess && !loadingEdit}
    <RecipeEditor recipe={detail.data} onSave={saved} onCancel={closeEditor} />
  {:else}
    {@const title = isNew
      ? $messages.recipes.newRecipe
      : (detail.data?.name ?? $messages.nav.recipes)}
    <PageHeader {title} multiline>
      {#snippet leading()}
        <wa-button appearance="plain" onclick={() => back()}>
          <wa-icon name="arrow-left" label={$messages.common.back}></wa-icon>
        </wa-button>
      {/snippet}
      {#snippet actions()}
        {#if !isNew && detail.data && !editing && $session?.recipesEnabled && (detail.data.ownerId || overview.data?.length)}
          <div class="tools">
            {#if detail.data.ownerId}<wa-button appearance="plain" variant="brand" onclick={edit}
                >{$messages.recipes.editShort}</wa-button
              >
            {/if}
            <RecipeActions
              collections={overview.data}
              current={collection?.id}
              recipe={detail.data}
              {account}
              onDeleted={() => back(true)}
            />
          </div>
        {/if}
      {/snippet}
    </PageHeader>
    {#if !isNew && detail.isSuccess && !loadingEdit}
      <RecipeIngredients recipe={detail.data} {account} />
    {:else}
      <section>
        {#if isNew}
          {#if overview.isPending}
            <p role="status">{$messages.recipes.loading}</p>
          {:else if overview.isSuccess && !households.length}
            <p>{$messages.collections.setupInfo}</p>
            <wa-button onclick={() => navigate("/recipes")}>{$messages.collections.setup}</wa-button
            >
          {:else if overview.isError || !collection}
            <p role="alert">{$messages.recipes.loadFailed}</p>
            <wa-button onclick={() => overview.refetch()}>{$messages.common.tryAgain}</wa-button>
          {/if}
        {:else if detail.isPending || loadingEdit}
          <p role="status">{$messages.recipes.loading}</p>
        {:else if detail.error instanceof ApiError && detail.error.status === 404}
          <p role="alert">{$messages.recipes.unavailable}</p>
        {:else if detail.isError}
          <p role="alert">{$messages.recipes.loadFailed}</p>
          <wa-button onclick={() => detail.refetch()}>{$messages.common.tryAgain}</wa-button>
        {/if}
      </section>
    {/if}
  {/if}
</article>

<style>
  .tools {
    display: flex;
    align-items: center;
  }
  article {
    --ingredient-row-height: 2.5rem;

    height: 100%;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  section {
    overflow-y: auto;
    max-inline-size: 40rem;
    margin-inline: auto;
    padding: var(--wa-space-l);
  }
</style>
