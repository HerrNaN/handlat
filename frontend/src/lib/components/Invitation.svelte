<script lang="ts">
  import { browserSupportsWebAuthn } from "@simplewebauthn/browser";
  import { createMutation, createQuery } from "@tanstack/svelte-query";

  import { navigate, route } from "../../router";
  import { ApiError } from "../api";
  import { messages } from "../i18n";
  import "@awesome.me/webawesome/dist/components/button/button.js";

  import { errorMessage } from "../i18n/errors";
  import { acceptInvitation, getInvitation } from "../list/api";
  import { listKey, summariesKey } from "../list/queries";
  import { queryClient } from "../query";
  import {
    acceptRecipeCollectionInvitation,
    getRecipeCollectionInvitation,
    recipesKey,
  } from "../recipe/api";
  import CreateAccountButton from "../user/CreateAccountButton.svelte";
  import LoginButton from "../user/LoginButton.svelte";
  import { markRecipesEnabled, session } from "../user/session";

  const token = $derived(route.params.token ?? "");
  const collection = $derived(route.pathname.startsWith("/invitations/recipe-collections/"));
  let pending = $state(false);
  const invitation = createQuery(() => ({
    queryKey: ["invitation", collection, token, $session?.id],
    queryFn: async ({ signal }) =>
      collection ? getRecipeCollectionInvitation(token, signal) : getInvitation(token, signal),
    retry: false,
  }));
  const acceptance = createMutation(() => ({
    mutationFn: async ({
      token,
      collection,
    }: {
      token: string;
      account: string;
      collection: boolean;
    }) =>
      collection
        ? { kind: "collection" as const, value: await acceptRecipeCollectionInvitation(token) }
        : { kind: "list" as const, value: await acceptInvitation(token) },
    onSuccess: async ({ kind, value }, { account, token: acceptedToken }) => {
      if (
        account !== $session?.id ||
        acceptedToken !== token ||
        collection !== (kind === "collection")
      ) {
        return;
      }
      if (kind === "collection") {
        markRecipesEnabled(account);
        void queryClient.invalidateQueries({ queryKey: recipesKey(account) });
        await navigate("/recipes/collections/:recipeCollectionId", {
          params: { recipeCollectionId: value.id },
        });
      } else {
        queryClient.setQueryData(listKey(account, value.id), value);
        void queryClient.invalidateQueries({ queryKey: summariesKey(account) });
        await navigate("/lists/:id", { params: { id: value.id } });
      }
    },
  }));
  const error = $derived(acceptance.error ?? invitation.error);
  const unavailable = $derived(error instanceof ApiError && error.status === 404);
  const cancel = () => {
    if (collection && $session?.recipesEnabled) {
      return navigate("/recipes");
    }
    return navigate($session ? "/lists" : "/login");
  };
</script>

<section>
  <h1>{$messages.invitations.title}</h1>
  {#if unavailable}
    <p>{$messages.errors.invitationUnavailable}</p>
    <wa-button onclick={cancel}>{$messages.invitations.goBack}</wa-button>
  {:else if invitation.data}
    <p>
      {$messages.invitations.inviteToJoin.beforeName}<strong
        >{invitation.data.name ?? $messages.collections.starterName}</strong
      >{$messages.invitations.inviteToJoin.afterName}
    </p>
    {#if "household" in invitation.data}<p>
        {invitation.data.household
          ? $messages.collections.householdAccess
          : $messages.collections.collectionAccess}
      </p>{/if}
    <div>
      {#if $session}
        {#if collection && !$session.recipesEnabled}
          <p>{$messages.collections.acceptEnablesRecipes}</p>
        {/if}
        <wa-button
          variant="brand"
          disabled={acceptance.isPending}
          onclick={() => $session && acceptance.mutate({ token, account: $session.id, collection })}
        >
          {$messages.invitations.accept}
        </wa-button>
      {:else}
        <p>{$messages.invitations.signInToAccept}</p>
        {#if browserSupportsWebAuthn()}
          <LoginButton bind:pending />
          <CreateAccountButton bind:pending />
        {:else}
          <p>{$messages.auth.passkeysUnsupported}</p>
        {/if}
      {/if}
      <wa-button appearance="plain" onclick={cancel}>{$messages.common.cancel}</wa-button>
    </div>
  {:else if invitation.isPending}
    <p role="status">{$messages.invitations.loading}</p>
  {/if}
  {#if error && !unavailable}
    <p role="alert">
      {errorMessage(
        error,
        $messages,
        acceptance.error ? $messages.errors.acceptInvitation : $messages.errors.loadInvitation,
      )}
    </p>
    {#if !invitation.data}<wa-button onclick={() => invitation.refetch()}
        >{$messages.common.tryAgain}</wa-button
      >{/if}
  {/if}
</section>

<style>
  section {
    padding: var(--wa-space-l);
  }

  div {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: var(--wa-space-m);
  }
</style>
