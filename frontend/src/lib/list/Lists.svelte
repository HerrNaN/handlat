<script lang="ts">
  import { createMutation, createQuery } from "@tanstack/svelte-query";

  import { p, navigate } from "../../router";
  import CollectionRow from "../components/CollectionRow.svelte";
  import PageHeader from "../components/PageHeader.svelte";
  import { messages } from "../i18n";
  import { errorMessage } from "../i18n/errors";
  import { session } from "../user/session";
  import EmptyState from "./EmptyState.svelte";
  import ListActions from "./ListActions.svelte";
  import ListDetails from "./ListDetails.svelte";
  import ListSkeleton from "./ListSkeleton.svelte";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/callout/callout.js";

  import { listLabel, nextListName } from "./names";
  import { createListMutation, defaultShoppingListMutation, summariesQuery } from "./queries";

  const createList = createMutation(() => createListMutation());
  const setDefault = createMutation(() => defaultShoppingListMutation());
  const query = createQuery(() => summariesQuery($session?.id));
  const hasMultipleLists = $derived((query.data?.length ?? 0) > 1);
  const canChangeDefault = $derived(hasMultipleLists && !setDefault.isPending);
  const handleCreateList = () => {
    if (!$session) {
      return;
    }
    createList.mutate(
      { account: $session.id, name: nextListName($messages.lists.defaultName, query.data ?? []) },
      {
        onSuccess: (list, { account }) => {
          if (account === $session?.id) {
            void navigate("/lists/:id", { params: { id: list.id } });
          }
        },
      },
    );
  };
  const changeDefault = (listID: string) => {
    if ($session && canChangeDefault) {
      setDefault.mutate({ account: $session.id, listID });
    }
  };
</script>

<article>
  <PageHeader title={$messages.lists.title}>
    {#snippet actions()}
      <wa-button
        onclick={handleCreateList}
        variant="brand"
        appearance="filled"
        disabled={!$session || query.isPending || createList.isPending}
      >
        <wa-icon name="plus" label={$messages.lists.newList}></wa-icon>
      </wa-button>
    {/snippet}
  </PageHeader>
  {#if createList.error ?? setDefault.error ?? query.error}
    <aside role="alert">
      <wa-callout variant="danger">
        <wa-icon slot="icon" name="circle-exclamation"></wa-icon>
        {errorMessage(
          createList.error ?? setDefault.error ?? query.error,
          $messages,
          createList.error
            ? $messages.errors.createList
            : setDefault.error
              ? $messages.errors.setDefaultList
              : $messages.errors.loadLists,
        )}
      </wa-callout>
    </aside>
  {/if}
  <div class="content">
    {#if query.isPending}
      <ListSkeleton overview />
    {:else if query.isSuccess && query.data.length === 0}
      <EmptyState
        icon="list-check"
        heading={$messages.lists.emptyTitle}
        description={$messages.lists.emptyDescription}
      >
        <wa-button
          onclick={handleCreateList}
          variant="brand"
          disabled={!$session || createList.isPending}
        >
          <wa-icon slot="start" name="plus"></wa-icon>
          {$messages.lists.create}
        </wa-button>
      </EmptyState>
    {:else}
      <ul>
        {#each query.data ?? [] as list (list.id)}
          <CollectionRow
            href={p("/lists/:id", { params: { id: list.id } })}
            icon="list-check"
            name={listLabel(list, query.data ?? [])}
          >
            {#snippet details()}
              <ListDetails {list} multiple={hasMultipleLists} />
            {/snippet}
            <ListActions
              {list}
              onSetDefault={canChangeDefault && !list.isDefault
                ? () => changeDefault(list.id)
                : undefined}
            />
          </CollectionRow>
        {/each}
      </ul>
    {/if}
  </div>
</article>

<style>
  aside {
    margin: var(--wa-space-s) var(--wa-space-m);
  }

  article {
    height: 100%;
    display: flex;
    flex-direction: column;
    background-color: var(--wa-color-surface-default);
    overflow-y: hidden;
  }

  .content {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }

  ul {
    list-style: none;
    margin: 0;
    padding: 0 var(--gutter);
  }
</style>
