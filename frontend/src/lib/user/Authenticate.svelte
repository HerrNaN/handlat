<script lang="ts">
  import { browserSupportsWebAuthn } from "@simplewebauthn/browser";

  import { navigate } from "../../router";
  import Welcome from "../components/Welcome.svelte";
  import { messages } from "../i18n";
  import { navigateToDefaultList } from "../list/navigation";
  import CreateAccountButton from "./CreateAccountButton.svelte";
  import LoginButton from "./LoginButton.svelte";

  let pending = $state(false);
</script>

<Welcome title={$messages.auth.welcome}>
  <p>{$messages.auth.passkeyPrompt}</p>
  {#if browserSupportsWebAuthn()}
    <LoginButton
      bind:pending
      onsuccess={async () => {
        await navigateToDefaultList();
      }}
    />
    <CreateAccountButton
      bind:pending
      onsuccess={async () => {
        await navigate("/lists", { replace: true });
      }}
    />
  {:else}
    <p>{$messages.auth.passkeysUnsupported}</p>
  {/if}
</Welcome>
