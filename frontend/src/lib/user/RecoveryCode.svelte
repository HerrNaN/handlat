<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import type WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/callout/callout.js";
  import "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";

  import "@awesome.me/webawesome/dist/styles/utilities/visually-hidden.css";
  import type { WaHideEvent } from "@awesome.me/webawesome/dist/events/hide.js";
  import { startAuthentication } from "@simplewebauthn/browser";
  import { createQuery } from "@tanstack/svelte-query";
  import z from "zod";

  import { post, readApiError } from "../api";
  import { language, messages } from "../i18n";
  import { passkeyErrorMessage } from "../i18n/errors";
  import { queryClient } from "../query";
  import { accountNotice } from "./session";

  let { account }: { account: string } = $props();

  const endpoint = "/api/auth/recovery-code";
  const statusSchema = z.object({ ready: z.boolean(), passkeys: z.array(z.number().nullable()) });
  const newCodeSchema = z.object({ code: z.string() });
  const status = createQuery(() => ({
    queryKey: ["recovery-code", account],
    queryFn: async ({ signal }) => {
      const response = await fetch(endpoint, { cache: "no-store", signal });
      if (!response.ok) {
        throw await readApiError(response);
      }
      return statusSchema.parse(await response.json());
    },
  }));

  let pending = $state(false);
  let error = $state<unknown>();
  let code = $state<string>();
  let feedback = $state<"copied" | "copyFailed" | "acknowledgeToClose">();
  let savedButton = $state<WaButton>();
  let passkeysButton = $state<WaButton>();
  let passkeysPreference = $state<boolean>();
  const recovered = $derived($accountNotice === "recovered");
  const passkeysOpen = $derived(passkeysPreference ?? recovered);

  $effect(() => {
    const button = passkeysButton;
    const expanded = String(passkeysOpen);
    if (button) {
      // Web Awesome renders the focusable button in its shadow root.
      void button.updateComplete.then(() => {
        button.shadowRoot
          ?.querySelector('[part~="button"]')
          ?.setAttribute("aria-expanded", expanded);
      });
    }
  });

  const generate = async () => {
    if (pending) {
      return;
    }
    pending = true;
    error = undefined;
    try {
      const begin = await post(endpoint + "/begin");
      const credential = await startAuthentication({ optionsJSON: await begin.json() });
      const finish = await post(endpoint + "/finish", credential);
      code = newCodeSchema.parse(await finish.json()).code;
      await queryClient.invalidateQueries({ queryKey: ["recovery-code", account] });
    } catch (failure) {
      error = failure;
    } finally {
      pending = false;
    }
  };

  const copy = async () => {
    if (!code) {
      return;
    }
    try {
      await navigator.clipboard.writeText(code);
      feedback = "copied";
    } catch {
      feedback = "copyFailed";
    }
  };

  const guardDismissal = (event: WaHideEvent) => {
    if (code && (!savedButton || event.detail?.source !== savedButton)) {
      event.preventDefault();
      feedback = "acknowledgeToClose";
    }
  };

  const close = () => {
    code = undefined;
    feedback = undefined;
  };

  const formattedDate = (timestamp: number) =>
    new Intl.DateTimeFormat($language, { dateStyle: "medium" }).format(timestamp * 1000);
</script>

{#if recovered}
  <wa-callout variant="success" role="status">
    <wa-icon slot="icon" name="check" library="system" aria-hidden="true"></wa-icon>
    <strong>{$messages.recovery.recovered}</strong>
    <p>
      {status.data?.ready
        ? $messages.recovery.reviewAfterRecovery
        : $messages.recovery.afterRecovery}
    </p>
  </wa-callout>
{/if}
<ul class="account-rows">
  <li>
    <div>
      <strong>{$messages.recovery.code}</strong>
      {#if status.data}
        <small>{status.data.ready ? $messages.recovery.ready : $messages.recovery.notSet}</small>
      {/if}
    </div>
    {#if status.data}
      {@const recoveryAction = recovered && !status.data.ready}
      <wa-button
        size="s"
        variant={recoveryAction ? "brand" : "neutral"}
        disabled={pending}
        loading={pending}
        onclick={generate}
      >
        {#if status.data.ready}
          {$messages.recovery.replace}
        {:else if recoveryAction}
          {$messages.recovery.saveNewCode}
        {:else}
          <span aria-hidden="true">{$messages.recovery.setUpAction}</span>
          <span class="wa-visually-hidden-force">{$messages.recovery.setUp}</span>
        {/if}
      </wa-button>
    {:else if status.isError}
      <wa-button size="s" onclick={() => status.refetch()}>{$messages.common.tryAgain}</wa-button>
    {/if}
    {#if error}
      <p class="error" role="alert">
        {passkeyErrorMessage(error, $messages, $messages.recovery.setupFailed)}
      </p>
    {:else if status.isError}
      <p class="error" role="alert">{$messages.recovery.statusFailed}</p>
    {/if}
  </li>
  {#if status.data}
    <li>
      <strong>{$messages.recovery.passkeys}</strong>
      <wa-button
        bind:this={passkeysButton}
        size="s"
        appearance="plain"
        onclick={() => (passkeysPreference = !passkeysOpen)}
      >
        <span aria-hidden="true">
          {passkeysOpen ? $messages.recovery.hideAction : $messages.recovery.viewAction}
        </span>
        <span class="wa-visually-hidden-force">
          {passkeysOpen ? $messages.recovery.hidePasskeys : $messages.recovery.viewPasskeys}
        </span>
      </wa-button>
      <ul class="passkeys" hidden={!passkeysOpen}>
        {#each status.data.passkeys as date, index (index)}
          <li>
            {date === null
              ? $messages.recovery.existingPasskey
              : $messages.recovery.passkeyAdded(formattedDate(date))}
          </li>
        {/each}
      </ul>
    </li>
  {/if}
</ul>

<wa-dialog
  label={$messages.recovery.saveCode}
  open={Boolean(code)}
  light-dismiss
  onwa-hide={guardDismissal}
  onwa-after-hide={close}
>
  <div class="show-code">
    {#if code}
      {@const groups = code.split("-")}
      <code class="recovery-secret">
        {#each groups as group, index (index)}
          <span>{group}{index < groups.length - 1 ? "-" : ""}</span
          >{#if index < groups.length - 1}<wbr />{/if}
        {/each}
      </code>
    {/if}
    <p>{$messages.recovery.safeStorage}</p>
    <div class="feedback">
      <span aria-hidden="true">{$messages.recovery.copyFailed}</span>
      <span aria-hidden="true">{$messages.recovery.acknowledgeToClose}</span>
      <p role="status">{feedback ? $messages.recovery[feedback] : ""}</p>
    </div>
  </div>
  <wa-button slot="footer" variant="brand" onclick={copy}>{$messages.recovery.copyCode}</wa-button>
  <wa-button bind:this={savedButton} slot="footer" appearance="outlined" data-dialog="close">
    {$messages.recovery.saved}
  </wa-button>
</wa-dialog>

<style>
  p {
    margin: 0;
  }

  wa-callout {
    margin-block-start: var(--wa-space-m);
  }

  .account-rows {
    padding: 0;
    margin: var(--wa-space-m) 0 0;
    list-style: none;
  }

  .account-rows > li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: var(--wa-space-s);
    border-block-start: 1px solid var(--wa-color-surface-border);
    padding-block: var(--wa-space-s);
  }

  .account-rows > li > wa-button {
    margin-inline-start: auto;
  }

  .account-rows strong,
  small {
    display: block;
  }

  .error {
    flex-basis: 100%;
    color: var(--wa-color-danger-on-quiet);
    font-size: var(--wa-font-size-s);
  }

  .passkeys {
    flex-basis: 100%;
    margin: 0;
    padding-inline-start: var(--wa-space-m);
  }

  .show-code {
    display: grid;
    gap: var(--wa-space-s);
  }

  code {
    display: block;
    user-select: all;
    padding: var(--wa-space-m) var(--wa-space-s);
    font-size: var(--wa-font-size-l);
    text-align: center;
    text-wrap: balance;
    border-radius: var(--wa-border-radius-s);
    background: var(--wa-color-surface-raised);
  }

  code span {
    white-space: nowrap;
  }

  .feedback {
    display: grid;
    font-size: var(--wa-font-size-s);
  }

  .feedback > * {
    grid-area: 1 / 1;
  }

  .feedback span {
    visibility: hidden;
  }

  @media (max-width: 22rem) {
    wa-dialog::part(footer) {
      display: grid;
      grid-template-columns: 1fr;
    }
  }
</style>
