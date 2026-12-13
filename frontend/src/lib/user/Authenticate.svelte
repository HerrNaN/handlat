<script lang="ts">
  import { browserSupportsWebAuthn } from "@simplewebauthn/browser";

  import { navigate } from "../../router";
  import { messages } from "../i18n";
  import { navigateToDefaultList } from "../list/navigation";
  import CreateAccountButton from "./CreateAccountButton.svelte";
  import LoginButton from "./LoginButton.svelte";

  let pending = $state(false);
  const onLogin = async () => {
    await navigateToDefaultList();
  };
  const onCreate = async () => {
    await navigate("/lists", { replace: true });
  };
</script>

<section>
  <h1>{$messages.auth.welcome}</h1>
  <p>{$messages.auth.passkeyPrompt}</p>
  {#if browserSupportsWebAuthn()}
    <div>
      <LoginButton bind:pending onsuccess={onLogin} />
      <CreateAccountButton bind:pending onsuccess={onCreate} />
    </div>
  {:else}
    <p>{$messages.auth.passkeysUnsupported}</p>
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
