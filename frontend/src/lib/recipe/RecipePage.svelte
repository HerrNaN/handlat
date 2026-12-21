<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import { createQuery } from "@tanstack/svelte-query";

  import { navigate, route } from "../../router";
  import { ApiError } from "../api";
  import PageHeader from "../components/PageHeader.svelte";
  import { language, messages } from "../i18n";
  import { queryClient } from "../query";
  import { session } from "../user/session";
  import { getRecipe, cookbookQuery, recipeKey, recipesKey, type Recipe } from "./api";
  import { mockDetails, rememberDetails, type RecipeDetails } from "./mockDetails";
  import RecipeActions from "./RecipeActions.svelte";
  import RecipeEditor from "./RecipeEditor.svelte";
  import RecipeIngredients from "./RecipeIngredients.svelte";

  let { id, account, selectedID }: { id: string; account: string; selectedID?: string } = $props();
  const isNew = $derived(id === "new");
  const collection = createQuery(() => cookbookQuery(account, selectedID));
  const detail = createQuery(() => ({
    queryKey: recipeKey(account, id),
    queryFn: ({ signal }) => getRecipe(id, signal),
    enabled: !isNew,
  }));

  const back = (replace = false) => {
    const cookbookId = isNew ? selectedID : detail.data?.cookbookId;
    return cookbookId
      ? navigate("/recipes/cookbooks/:cookbookId", { params: { cookbookId }, replace })
      : navigate("/recipes", { replace });
  };
  const editing = $derived(!isNew && route.search.edit === true);
  let activeSection = $state(0);
  const trackSection = (event: Event) => {
    const scroll = event.currentTarget as HTMLElement;
    const top =
      scroll.getBoundingClientRect().top + (scroll.querySelector(".jump")?.clientHeight ?? 0) + 12;
    const sections = Array.from(scroll.querySelectorAll(".part"));
    activeSection = Math.max(
      0,
      sections.findLastIndex((el) => el.getBoundingClientRect().top <= top),
    );
  };
  const edit = () =>
    navigate("/recipes/:recipeId", {
      params: { recipeId: id },
      search: { edit: true },
      replace: true,
    });
  const closeEditor = () => {
    activeSection = 0;
    return navigate("/recipes/:recipeId", { params: { recipeId: id }, replace: true });
  };
  const saved = (recipe: Recipe, details: RecipeDetails) => {
    if (account !== $session?.id) {
      return;
    }
    activeSection = 0;
    rememberDetails(account, recipe, details);
    queryClient.setQueryData(recipeKey(account, recipe.id), recipe);
    void queryClient.invalidateQueries({ queryKey: recipesKey(account) });
    void navigate("/recipes/:recipeId", { params: { recipeId: recipe.id }, replace: true });
  };
</script>

<article>
  {#if isNew && collection.isSuccess}
    <RecipeEditor
      details={mockDetails(account, undefined, $language)}
      cookbookId={selectedID}
      onSave={saved}
      onCancel={() => back()}
    />
  {:else if editing && detail.isSuccess}
    <RecipeEditor
      recipe={detail.data}
      initialSection={activeSection}
      details={mockDetails(account, detail.data, $language)}
      onSave={saved}
      onCancel={closeEditor}
    />
  {:else}
    {@const title = isNew
      ? $messages.recipes.newRecipe
      : (detail.data?.name ?? $messages.nav.recipes)}
    <PageHeader {title}>
      {#snippet titleContent()}<span class="heading">{title}</span>{/snippet}
      {#snippet leading()}
        <wa-button appearance="plain" onclick={() => back()}>
          <wa-icon name="arrow-left" label={$messages.common.back}></wa-icon>
        </wa-button>
      {/snippet}
      {#snippet actions()}
        {#if !isNew && detail.data && !editing}
          <div class="tools">
            <wa-button appearance="plain" variant="brand" onclick={edit}
              >{$messages.recipes.editShort}</wa-button
            >
            <RecipeActions
              recipe={detail.data}
              {account}
              onEdit={edit}
              onDeleted={() => back(true)}
            />
          </div>
        {/if}
      {/snippet}
    </PageHeader>
    <div class="recipe-content" onscroll={trackSection}>
      <section>
        {#if isNew}
          {#if collection.isPending}
            <p role="status">{$messages.recipes.loading}</p>
          {:else if collection.isError}
            <p role="alert">{$messages.recipes.loadFailed}</p>
            <wa-button onclick={() => collection.refetch()}>{$messages.common.tryAgain}</wa-button>
          {/if}
        {:else if detail.isPending}
          <p role="status">{$messages.recipes.loading}</p>
        {:else if detail.error instanceof ApiError && detail.error.status === 404}
          <p role="alert">{$messages.recipes.unavailable}</p>
        {:else if detail.isError}
          <p role="alert">{$messages.recipes.loadFailed}</p>
          <wa-button onclick={() => detail.refetch()}>{$messages.common.tryAgain}</wa-button>
        {:else if detail.data}
          <RecipeIngredients recipe={detail.data} {account} bind:activeSection />
        {/if}
      </section>
    </div>
  {/if}
</article>

<style>
  .heading {
    white-space: normal;
    overflow-wrap: anywhere;
    line-height: 1.25;
    font-weight: 600;
    font-size: 1.2rem;
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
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
