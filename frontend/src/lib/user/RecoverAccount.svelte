<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import { startRegistration } from "@simplewebauthn/browser";

  import { post } from "../api";
  import { messages } from "../i18n";
  import { passkeyErrorMessage } from "../i18n/errors";
  import { clearSession, refreshSession, setAccountNotice } from "./session";

  let { oncancel, onsuccess }: { oncancel: () => void; onsuccess: () => Promise<void> } = $props();
  let code = $state("");
  let pending = $state(false);
  let error = $state<unknown>();

  const submit = async (event: SubmitEvent) => {
    event.preventDefault();
    if (pending || !code.trim()) {
      return;
    }
    error = undefined;
    pending = true;
    try {
      const begin = await post("/api/auth/recover/begin", { code });
      const credential = await startRegistration({ optionsJSON: await begin.json() });
      await post("/api/auth/recover/finish", credential);
      code = "";
      clearSession();
      await refreshSession();
      setAccountNotice("recovered");
      await onsuccess();
    } catch (failure) {
      error = failure;
    } finally {
      pending = false;
    }
  };
</script>

<h1>{$messages.recovery.recover}</h1>
<p>{$messages.recovery.enterCode}</p>
<form autocomplete="off" onsubmit={submit}>
  <label>
    {$messages.recovery.code}
    <input
      type="password"
      class="recovery-entry"
      bind:value={code}
      autocomplete="off"
      spellcheck={false}
      maxlength={100}
      required
      disabled={pending}
    />
  </label>
  {#if error}
    <p role="alert">{passkeyErrorMessage(error, $messages, $messages.recovery.recoverFailed)}</p>
  {/if}
  <wa-button type="submit" variant="brand" disabled={pending || !code.trim()} loading={pending}>
    {$messages.recovery.createPasskey}
  </wa-button>
  <wa-button appearance="plain" disabled={pending} onclick={oncancel}>
    {$messages.recovery.backToSignIn}
  </wa-button>
</form>

<style>
  form,
  label {
    display: grid;
    gap: var(--wa-space-s);
  }

  form {
    gap: var(--wa-space-m);
    max-inline-size: 26rem;
  }

  input {
    box-sizing: border-box;
    inline-size: 100%;
    min-block-size: 2.75rem;
    padding-inline: var(--wa-space-s);
    border: var(--wa-form-control-border-width) solid var(--wa-form-control-border-color);
    border-radius: var(--wa-form-control-border-radius);
    background: var(--wa-color-surface-default);
    color: inherit;
    font: inherit;
  }

  [role="alert"] {
    margin: 0;
    color: var(--wa-color-danger-on-quiet);
  }
</style>
