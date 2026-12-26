<script lang="ts">
  import "@awesome.me/webawesome/dist/components/badge/badge.js";
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import WaDialog from "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import WaDropdownItem from "@awesome.me/webawesome/dist/components/dropdown-item/dropdown-item.js";
  import "@awesome.me/webawesome/dist/components/dropdown/dropdown.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import WaInput from "@awesome.me/webawesome/dist/components/input/input.js";
  import type { WaSelectEvent } from "@awesome.me/webawesome/dist/events/select.js";
  import { createMutation, createQuery } from "@tanstack/svelte-query";

  import { navigate, p } from "../../router";
  import { ApiError } from "../api";
  import PageHeader from "../components/PageHeader.svelte";
  import ShareInvitation from "../components/ShareInvitation.svelte";
  import { messages } from "../i18n";
  import EmptyState from "../list/EmptyState.svelte";
  import ListSkeleton from "../list/ListSkeleton.svelte";
  import { queryClient } from "../query";
  import { session } from "../user/session";
  import {
    recipeCollectionsQuery,
    setDefaultOwner,
    renameHousehold,
    type RecipeCollection,
    createRecipeCollection,
    createRecipeCollectionInvitation,
    leaveRecipeCollection,
    recipesKey,
  } from "./api";
  import NewRecipeButton from "./NewRecipeButton.svelte";

  const overview = createQuery(() => recipeCollectionsQuery($session?.id));
  let createDialog = $state<WaDialog>();
  let nameInput = $state<WaInput>();
  let leaveDialog = $state<WaDialog>();
  let leaving = $state<RecipeCollection>();
  const refresh = (account: string) =>
    queryClient.invalidateQueries({ queryKey: recipesKey(account) });

  let household = $state(false);
  let renaming = $state<RecipeCollection>();
  const creationTitle = $derived(
    renaming
      ? $messages.collections.rename
      : household
        ? $messages.collections.newHousehold
        : $messages.collections.new,
  );
  let joinDialog = $state<WaDialog>();
  let invitationInput = $state<WaInput>();
  let invalidLink = $state(false);
  const join = (event: SubmitEvent) => {
    event.preventDefault();
    const url = URL.parse(invitationInput?.value?.trim() ?? "");
    const token = url?.pathname.match(/^\/invitations\/recipe-collections\/([A-Za-z0-9_-]+)$/)?.[1];
    if (!token || url?.origin !== location.origin) {
      invalidLink = true;
      return;
    }
    if (joinDialog) {
      joinDialog.open = false;
    }
    void navigate("/invitations/recipe-collections/:token", { params: { token } });
  };

  const owners = $derived(overview.data?.filter((item) => item.kind === "household") ?? []);
  const preference = createMutation(() => ({
    mutationFn: ({ id }: { id: string; account: string }) => setDefaultOwner(id),
    onSettled: (_data, _error, { account }) => refresh(account),
  }));
  const creation = createMutation(() => ({
    mutationFn: async ({ name, target }: { account: string; name: string; target?: string }) => {
      if (target) {
        await renameHousehold(target, name);
        return;
      }
      return createRecipeCollection(name, household);
    },
    onSuccess: async (created, { account }) => {
      await refresh(account);
      if (account === $session?.id) {
        if (createDialog) {
          createDialog.open = false;
        }
        if (created) {
          await navigate("/recipes/collections/:recipeCollectionId", {
            params: { recipeCollectionId: created.id },
          });
        }
      }
    },
  }));
  const departure = createMutation(() => ({
    mutationFn: ({ id }: { account: string; id: string }) => leaveRecipeCollection(id),
    onSuccess: async (_value, { account }) => {
      await refresh(account);
      if (account === $session?.id && leaveDialog) {
        leaveDialog.open = false;
      }
    },
  }));

  const openCreation = (kind: RecipeCollection["kind"], target?: RecipeCollection) => {
    renaming = target;
    household = kind === "household";
    creation.reset();
    if (nameInput) {
      nameInput.value = target?.name ?? "";
    }
    if (createDialog) {
      createDialog.open = true;
    }
  };

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    const name = nameInput?.value?.trim();
    if ($session && name && !creation.isPending) {
      creation.mutate({ name, account: $session.id, target: renaming?.id });
    }
  };
  const selectAction = (
    event: WaSelectEvent,
    collection: RecipeCollection,
    share: () => Promise<void>,
  ) => {
    if (!$session) {
      return;
    }
    const action = (event.detail.item as WaDropdownItem).value;
    if (action === "set-default") {
      preference.mutate({ id: collection.id, account: $session.id });
    }
    if (action === "rename") {
      openCreation("household", collection);
    }
    if (action === "share") {
      void share();
    }
    if (action === "leave" && leaveDialog) {
      departure.reset();
      leaving = collection;
      leaveDialog.open = true;
    }
  };
</script>

<article>
  <PageHeader title={$messages.nav.recipes} />
  <div class="content">
    {#if overview.isPending}
      <ListSkeleton overview label={$messages.recipes.loading} />
    {:else if overview.isError}
      <p role="alert">{$messages.collections.loadFailed}</p>
      <wa-button onclick={() => overview.refetch()}>{$messages.common.tryAgain}</wa-button>
    {:else}
      {#if !owners.length}
        <EmptyState
          icon="house"
          heading={$messages.collections.setup}
          description={$messages.collections.setupInfo}
        >
          <div class="setup">
            <wa-button variant="brand" onclick={() => openCreation("household")}
              >{$messages.collections.newHousehold}</wa-button
            >
            <wa-button
              onclick={() => {
                invalidLink = false;
                if (invitationInput) {
                  invitationInput.value = "";
                }
                if (joinDialog) {
                  joinDialog.open = true;
                }
              }}>{$messages.collections.join}</wa-button
            >
          </div>
        </EmptyState>
      {/if}
      {#if preference.isError}<p role="alert">{$messages.collections.saveFailed}</p>{/if}
      <ul>
        {#each overview.data as collection (collection.id)}
          {@const name = collection.name}
          {@const home = collection.kind === "household"}
          {@const canSetDefault = home && !collection.isDefault}
          <li>
            <a
              href={p("/recipes/collections/:recipeCollectionId", {
                params: { recipeCollectionId: collection.id },
              })}
            >
              <wa-icon name={home ? "house" : "book"} aria-hidden="true"></wa-icon>
              <span class="name">
                <span>{name}</span>
                <small>
                  {home ? $messages.collections.household : $messages.collections.collection}
                  {#if home && collection.shared}
                    · {$messages.lists.shared}{/if}
                </small>
              </span>
              {#if owners.length > 1 && collection.isDefault}
                <wa-badge variant="brand" appearance="filled" pill
                  >{$messages.collections.defaultOwner}</wa-badge
                >
              {:else if !home && collection.shared}
                <wa-badge variant="neutral" appearance="filled" pill>
                  {$messages.lists.shared}
                </wa-badge>
              {/if}
            </a>
            <ShareInvitation
              {name}
              label={home ? $messages.collections.inviteHousehold : $messages.collections.share}
              createLink={async () => {
                const { token } = await createRecipeCollectionInvitation(collection.id);
                return p("/invitations/recipe-collections/:token", { params: { token } });
              }}
            >
              {#snippet children(share)}
                <wa-dropdown
                  placement="bottom-end"
                  onwa-select={(event: WaSelectEvent) => selectAction(event, collection, share)}
                >
                  <wa-button slot="trigger" appearance="plain">
                    <wa-icon name="ellipsis-vertical" label={$messages.recipes.actionsFor(name)}
                    ></wa-icon>
                  </wa-button>
                  {#if canSetDefault}
                    <wa-dropdown-item value="set-default" disabled={preference.isPending}>
                      <wa-icon slot="icon" name="star"></wa-icon>
                      {$messages.collections.setDefaultOwner}
                    </wa-dropdown-item>
                  {/if}
                  {#if home}
                    <wa-dropdown-item value="rename"
                      ><wa-icon slot="icon" name="pen"></wa-icon>{$messages.collections
                        .rename}</wa-dropdown-item
                    >
                  {/if}
                  <wa-dropdown-item value="share">
                    <wa-icon slot="icon" name="share-nodes" aria-hidden="true"></wa-icon>
                    {home ? $messages.collections.sendInvite : $messages.collections.share}
                  </wa-dropdown-item>
                  <wa-dropdown-item value="leave" variant="danger">
                    <wa-icon
                      slot="icon"
                      name={collection.shared ? "arrow-right-from-bracket" : "trash-can"}
                      variant="solid"
                      aria-hidden="true"
                    ></wa-icon>
                    {home
                      ? $messages.collections.leaveHousehold
                      : collection.shared
                        ? $messages.collections.leave
                        : $messages.collections.delete}
                  </wa-dropdown-item>
                </wa-dropdown>
              {/snippet}
            </ShareInvitation>
          </li>
        {/each}
      </ul>
      <div class="choices">
        {#if owners.length}
          <wa-button appearance="outlined" onclick={() => openCreation("household")}>
            <wa-icon slot="start" name="plus" aria-hidden="true"></wa-icon>
            <strong>{$messages.collections.newHousehold}</strong>
            <span>{$messages.collections.householdPurpose}</span>
          </wa-button>
        {/if}
        <wa-button appearance="outlined" onclick={() => openCreation("collection")}>
          <wa-icon slot="start" name="plus" aria-hidden="true"></wa-icon>
          <strong>{$messages.collections.new}</strong>
          <span>{$messages.collections.collectionPurpose}</span>
        </wa-button>
      </div>
      {#if owners.length}
        <NewRecipeButton />
      {/if}
    {/if}
  </div>
</article>

<wa-dialog bind:this={joinDialog} label={$messages.collections.join}>
  <form id="join-household" onsubmit={join}>
    <wa-input
      bind:this={invitationInput}
      label={$messages.collections.invitation}
      type="url"
      required
    ></wa-input>
  </form>
  {#if invalidLink}<p role="alert">{$messages.collections.invalidLink}</p>{/if}
  <wa-button slot="footer" data-dialog="close">{$messages.common.cancel}</wa-button>
  <wa-button slot="footer" type="submit" form="join-household" variant="brand"
    >{$messages.collections.preview}</wa-button
  >
</wa-dialog>
<wa-dialog bind:this={createDialog} label={creationTitle}>
  <span slot="label">
    <wa-icon name={household ? "house" : "book"} aria-hidden="true"></wa-icon>
    {creationTitle}
  </span>
  <form id="create-collection" onsubmit={submit}>
    {#if !renaming}
      <p>
        {household ? $messages.collections.householdInfo : $messages.collections.collectionInfo}
      </p>
    {/if}
    <wa-input
      bind:this={nameInput}
      value={renaming?.name ?? ""}
      label={household ? $messages.collections.household : $messages.collections.name}
      maxlength={200}
      required
    ></wa-input>
  </form>
  {#if creation.isError}<p role="alert">{$messages.collections.saveFailed}</p>{/if}
  <wa-button slot="footer" data-dialog="close" disabled={creation.isPending}>
    {$messages.common.cancel}
  </wa-button>
  <wa-button
    slot="footer"
    type="submit"
    form="create-collection"
    variant="brand"
    disabled={creation.isPending}
  >
    {renaming
      ? $messages.common.save
      : household
        ? $messages.collections.newHousehold
        : $messages.collections.create}
  </wa-button>
</wa-dialog>

<wa-dialog
  bind:this={leaveDialog}
  label={leaving?.kind === "household"
    ? $messages.collections.leaveHousehold
    : leaving?.shared
      ? $messages.collections.leave
      : $messages.collections.delete}
>
  <p>
    {leaving?.kind === "household"
      ? $messages.collections.confirmHousehold
      : leaving?.shared
        ? $messages.collections.confirmLeave
        : $messages.collections.confirmDelete}
  </p>
  {#if departure.isError}<p role="alert">
      {departure.error instanceof ApiError && departure.error.status === 409
        ? $messages.collections.lastMember
        : $messages.collections.saveFailed}
    </p>{/if}
  <wa-button slot="footer" data-dialog="close" disabled={departure.isPending}>
    {$messages.common.cancel}
  </wa-button>
  <wa-button
    slot="footer"
    variant="danger"
    disabled={!leaving || departure.isPending}
    onclick={() =>
      leaving && $session && departure.mutate({ id: leaving.id, account: $session.id })}
  >
    {leaving?.kind === "household"
      ? $messages.collections.leaveHousehold
      : leaving?.shared
        ? $messages.collections.leave
        : $messages.collections.delete}
  </wa-button>
</wa-dialog>

<style>
  .setup {
    display: flex;
    flex-direction: column;
    gap: var(--wa-space-s);
  }

  span[slot="label"] {
    display: flex;
    align-items: center;
    gap: var(--wa-space-xs);
  }

  .choices {
    display: grid;
    grid-auto-columns: minmax(0, 1fr);
    grid-auto-flow: column;
    gap: var(--wa-space-s);
    padding: var(--wa-space-s) var(--wa-space-2xs) var(--wa-space-m);
  }

  .choices wa-button::part(base) {
    height: 100%;
    padding: var(--wa-space-s) var(--wa-space-2xs);
    border-color: var(--wa-color-surface-border);
    color: var(--wa-color-text-normal);
  }

  .choices wa-icon {
    margin-inline-end: var(--wa-space-xs);
  }

  .choices wa-button::part(label) {
    display: grid;
    inline-size: 7.5rem;
    text-align: start;
    gap: var(--wa-space-2xs);
    white-space: normal;
    text-wrap: balance;
    line-height: var(--wa-line-height-condensed);
  }

  .choices strong {
    font-weight: var(--wa-font-weight-action);
  }

  .choices wa-button > span {
    font-size: var(--wa-font-size-s);
    font-weight: var(--wa-font-weight-normal);
    color: var(--wa-color-text-quiet);
  }

  article {
    height: 100%;
    display: flex;
    flex-direction: column;
  }

  .content {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow-y: auto;
  }

  .content > p {
    margin: var(--wa-space-m);
  }

  ul {
    flex: none;
    list-style: none;
    margin: 0;
    padding: var(--wa-space-2xs);
    display: grid;
    grid-auto-rows: 1fr;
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
    align-self: stretch;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--wa-space-xs);
    padding: var(--wa-space-m);
    color: var(--wa-color-text-normal);
    text-decoration: none;
  }

  .name {
    flex: 1;
    min-width: 0;
    display: grid;
  }

  small {
    color: var(--wa-color-text-quiet);
    font-size: var(--wa-font-size-s);
  }

  .name span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
