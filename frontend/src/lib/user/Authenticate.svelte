<script lang="ts">
  import type WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import { browserSupportsWebAuthn } from "@simplewebauthn/browser";
  import { tick } from "svelte";

  import { navigate } from "../../router";
  import { messages } from "../i18n";
  import CreateAccountButton from "./CreateAccountButton.svelte";
  import LoginButton from "./LoginButton.svelte";
  import RecoverAccount from "./RecoverAccount.svelte";
  import "@awesome.me/webawesome/dist/components/button/button.js";

  let pending = $state(false);
  let recovering = $state(false);
  let recoverButton = $state<WaButton>();
  const onSuccess = async () => {
    await navigate("/user");
  };
  const returnToSignIn = async () => {
    recovering = false;
    await tick();
    recoverButton?.focus();
  };
</script>

<section>
  {#if recovering}
    <RecoverAccount oncancel={returnToSignIn} onsuccess={onSuccess} />
  {:else}
    <h1>{$messages.auth.welcome}</h1>
    <p>{$messages.auth.passkeyPrompt}</p>
    {#if browserSupportsWebAuthn()}
      <div>
        <LoginButton bind:pending onsuccess={onSuccess} />
        <CreateAccountButton bind:pending onsuccess={onSuccess} />
        <wa-button
          bind:this={recoverButton}
          appearance="plain"
          disabled={pending}
          onclick={() => (recovering = true)}
        >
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
    box-sizing: border-box;
    inline-size: 100%;
    max-inline-size: 29rem;
    margin-inline: auto;
    padding: var(--wa-space-l);
  }

  div {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: var(--wa-space-m);
  }
</style>
