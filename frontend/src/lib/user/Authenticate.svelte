<script lang="ts">
  import { browserSupportsWebAuthn } from "@simplewebauthn/browser";

  import { navigate } from "../../router";
  import { messages } from "../i18n";
  import CreateAccountButton from "./CreateAccountButton.svelte";
  import LoginButton from "./LoginButton.svelte";
  import RecoverAccount from "./RecoverAccount.svelte";
  import "@awesome.me/webawesome/dist/components/button/button.js";

  let pending = $state(false);
  let recovering = $state(false);
  const onSuccess = async () => {
    await navigate("/user");
  };
</script>

<section>
  {#if recovering}
    <RecoverAccount oncancel={() => (recovering = false)} onsuccess={onSuccess} />
  {:else}
    <h1>{$messages.auth.welcome}</h1>
    <p>{$messages.auth.passkeyPrompt}</p>
    {#if browserSupportsWebAuthn()}
      <div>
        <LoginButton bind:pending onsuccess={onSuccess} />
        <CreateAccountButton bind:pending onsuccess={onSuccess} />
        <wa-button appearance="plain" disabled={pending} onclick={() => (recovering = true)}>
          {$messages.recovery.recover}
        </wa-button>
      </div>
    {:else}
      <p>{$messages.auth.passkeysUnsupported}</p>
    {/if}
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
