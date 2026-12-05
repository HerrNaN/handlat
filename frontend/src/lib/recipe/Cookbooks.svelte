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
  import PageHeader from "../components/PageHeader.svelte";
  import ShareInvitation from "../components/ShareInvitation.svelte";
  import { messages } from "../i18n";
  import ListSkeleton from "../list/ListSkeleton.svelte";
  import { queryClient } from "../query";
  import { session } from "../user/session";
  import {
    cookbooksQuery,
    createCookbook,
    createCookbookInvitation,
    leaveCookbook,
    recipesKey,
    setDefaultCookbook,
  } from "./api";

  const overview = createQuery(() => cookbooksQuery($session?.id));
  let createDialog = $state<WaDialog>();
  let nameInput = $state<WaInput>();
  let leaveDialog = $state<WaDialog>();
  let leaving = $state<{ id: string; shared: boolean }>();
  const refresh = (account: string) =>
    queryClient.invalidateQueries({ queryKey: recipesKey(account) });

  const creation = createMutation(() => ({
    mutationFn: ({ name }: { account: string; name: string }) => createCookbook(name),
    onSuccess: async ({ id }, { account }) => {
      await refresh(account);
      if (account === $session?.id) {
        if (createDialog) {
          createDialog.open = false;
        }
        await navigate("/recipes/cookbooks/:cookbookId", { params: { cookbookId: id } });
      }
    },
  }));
  const setDefault = createMutation(() => ({
    mutationFn: ({ id }: { account: string; id: string }) => setDefaultCookbook(id),
    onSuccess: (_value, { account }) => refresh(account),
  }));
  const departure = createMutation(() => ({
    mutationFn: ({ id }: { account: string; id: string }) => leaveCookbook(id),
    onSuccess: async (_value, { account }) => {
      await refresh(account);
      if (account === $session?.id && leaveDialog) {
        leaveDialog.open = false;
      }
    },
  }));

  const openCreation = () => {
    creation.reset();
    if (nameInput) {
      nameInput.value = "";
    }
    if (createDialog) {
      createDialog.open = true;
    }
  };
  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    const name = nameInput?.value?.trim();
    if ($session && name && !creation.isPending) {
      creation.mutate({ name, account: $session.id });
    }
  };
  const selectAction = (
    event: WaSelectEvent,
    cookbook: { id: string; shared: boolean },
    share: () => Promise<void>,
  ) => {
    if (!$session) {
      return;
    }
    const action = (event.detail.item as WaDropdownItem).value;
    if (action === "share") {
      void share();
    }
    if (action === "default" && !setDefault.isPending) {
      setDefault.mutate({ id: cookbook.id, account: $session.id });
    }
    if (action === "leave" && leaveDialog) {
      departure.reset();
      leaving = cookbook;
      leaveDialog.open = true;
    }
  };
</script>

<article>
  <PageHeader title={$messages.cookbooks.title}>
    {#snippet actions()}
      <wa-button appearance="plain" onclick={openCreation}>
        <wa-icon name="plus" label={$messages.cookbooks.new}></wa-icon>
      </wa-button>
    {/snippet}
  </PageHeader>
  <div class="content">
    {#if overview.isPending}
      <ListSkeleton overview label={$messages.recipes.loading} />
    {:else if overview.isError}
      <p role="alert">{$messages.cookbooks.loadFailed}</p>
      <wa-button onclick={() => overview.refetch()}>{$messages.common.tryAgain}</wa-button>
    {:else if overview.data.length === 0}
      <p>{$messages.cookbooks.empty}</p>
    {:else}
      {#if setDefault.isError}<p role="alert">{$messages.cookbooks.saveFailed}</p>{/if}
      <ul>
        {#each overview.data as cookbook (cookbook.id)}
          {@const name = cookbook.name ?? $messages.cookbooks.defaultName}
          <li>
            <a href={p("/recipes/cookbooks/:cookbookId", { params: { cookbookId: cookbook.id } })}>
              <wa-icon name="book" aria-hidden="true"></wa-icon>
              <span>{name}</span>
              {#if cookbook.isDefault}
                <wa-badge variant="brand" pill>{$messages.cookbooks.defaultBadge}</wa-badge>
              {/if}
              {#if cookbook.shared}
                <wa-badge variant="neutral" appearance="filled" pill>
                  {$messages.lists.shared}
                </wa-badge>
              {/if}
            </a>
            <ShareInvitation
              {name}
              label={$messages.cookbooks.share}
              createLink={async () => {
                const { token } = await createCookbookInvitation(cookbook.id);
                return p("/cookbook-invitations/:token", { params: { token } });
              }}
            >
              {#snippet children(share)}
                <wa-dropdown
                  placement="bottom-end"
                  onwa-select={(event: WaSelectEvent) => selectAction(event, cookbook, share)}
                >
                  <wa-button slot="trigger" appearance="plain">
                    <wa-icon name="ellipsis-vertical" label={$messages.recipes.actionsFor(name)}
                    ></wa-icon>
                  </wa-button>
                  <wa-dropdown-item value="share">{$messages.cookbooks.share}</wa-dropdown-item>
                  {#if !cookbook.isDefault}
                    <wa-dropdown-item value="default" disabled={setDefault.isPending}>
                      {$messages.cookbooks.makeDefault}
                    </wa-dropdown-item>
                  {/if}
                  <wa-dropdown-item value="leave" variant="danger">
                    {cookbook.shared ? $messages.cookbooks.leave : $messages.cookbooks.delete}
                  </wa-dropdown-item>
                </wa-dropdown>
              {/snippet}
            </ShareInvitation>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</article>

<wa-dialog bind:this={createDialog} label={$messages.cookbooks.new}>
  <form id="create-cookbook" onsubmit={submit}>
    <wa-input bind:this={nameInput} label={$messages.cookbooks.name} maxlength={200} required
    ></wa-input>
  </form>
  {#if creation.isError}<p role="alert">{$messages.cookbooks.saveFailed}</p>{/if}
  <wa-button slot="footer" data-dialog="close" disabled={creation.isPending}>
    {$messages.common.cancel}
  </wa-button>
  <wa-button
    slot="footer"
    type="submit"
    form="create-cookbook"
    variant="brand"
    disabled={creation.isPending}
  >
    {$messages.cookbooks.create}
  </wa-button>
</wa-dialog>

<wa-dialog
  bind:this={leaveDialog}
  label={leaving?.shared ? $messages.cookbooks.leave : $messages.cookbooks.delete}
>
  <p>{leaving?.shared ? $messages.cookbooks.confirmLeave : $messages.cookbooks.confirmDelete}</p>
  {#if departure.isError}<p role="alert">{$messages.cookbooks.saveFailed}</p>{/if}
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
    {leaving?.shared ? $messages.cookbooks.leave : $messages.cookbooks.delete}
  </wa-button>
</wa-dialog>

<style>
  article {
    height: 100%;
    display: flex;
    flex-direction: column;
  }

  .content {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }

  .content > p {
    margin: var(--wa-space-m);
  }

  ul {
    list-style: none;
    margin: 0;
    padding: var(--wa-space-2xs);
    display: grid;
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
    gap: var(--wa-space-xs);
    padding: var(--wa-space-m);
    color: var(--wa-color-text-normal);
    text-decoration: none;
  }

  a span {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
</style>
