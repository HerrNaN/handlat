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
  import { acceptCookbookInvitation, getCookbookInvitation, recipesKey } from "../recipe/api";
  import CreateAccountButton from "../user/CreateAccountButton.svelte";
  import LoginButton from "../user/LoginButton.svelte";
  import { markRecipesEnabled, session } from "../user/session";

  const token = $derived(route.params.token ?? "");
  const cookbook = $derived(
    route.pathname.startsWith("/invitations/cookbooks/") ||
      route.pathname.startsWith("/cookbook-invitations/"),
  );
  let pending = $state(false);
  const invitation = createQuery(() => ({
    queryKey: ["invitation", cookbook, token, $session?.id],
    queryFn: ({ signal }) =>
      cookbook ? getCookbookInvitation(token, signal) : getInvitation(token, signal),
    retry: false,
  }));
  const acceptance = createMutation(() => ({
    mutationFn: async ({
      token,
      cookbook,
    }: {
      token: string;
      account: string;
      cookbook: boolean;
    }) =>
      cookbook
        ? { kind: "cookbook" as const, value: await acceptCookbookInvitation(token) }
        : { kind: "list" as const, value: await acceptInvitation(token) },
    onSuccess: async ({ kind, value }, { account, token: acceptedToken }) => {
      if (
        account !== $session?.id ||
        acceptedToken !== token ||
        cookbook !== (kind === "cookbook")
      ) {
        return;
      }
      if (kind === "cookbook") {
        markRecipesEnabled(account);
        void queryClient.invalidateQueries({ queryKey: recipesKey(account) });
        await navigate("/recipes/cookbooks/:cookbookId", { params: { cookbookId: value.id } });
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
    if (cookbook && $session?.recipesEnabled) {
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
        >{invitation.data.name ?? $messages.cookbooks.starterName}</strong
      >{$messages.invitations.inviteToJoin.afterName}
    </p>
    <div>
      {#if $session}
        {#if cookbook && !$session.recipesEnabled}
          <p>{$messages.cookbooks.acceptEnablesRecipes}</p>
        {/if}
        <wa-button
          variant="brand"
          disabled={acceptance.isPending}
          onclick={() => $session && acceptance.mutate({ token, account: $session.id, cookbook })}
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
