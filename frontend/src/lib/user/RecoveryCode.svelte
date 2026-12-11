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
  const recovered = $derived($accountNotice === "recovered");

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

<section aria-labelledby="recovery-account-heading">
  <h2 id="recovery-account-heading">{$messages.recovery.account}</h2>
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
  <div class="settings">
    <div class="setting">
      <div>
        <h3>{$messages.recovery.code}</h3>
        {#if status.data}
          <p>{status.data.ready ? $messages.recovery.ready : $messages.recovery.notSet}</p>
        {/if}
      </div>
      {#if status.data}
        {@const recoveryAction = recovered && !status.data.ready}
        <wa-button
          variant={recoveryAction ? "brand" : "neutral"}
          appearance={recoveryAction ? "filled" : "outlined"}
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
        <wa-button appearance="outlined" onclick={() => status.refetch()}>
          {$messages.common.tryAgain}
        </wa-button>
      {/if}
      {#if error}
        <p class="error" role="alert">
          {passkeyErrorMessage(error, $messages, $messages.recovery.setupFailed)}
        </p>
      {:else if status.isError}
        <p class="error" role="alert">{$messages.recovery.statusFailed}</p>
      {/if}
    </div>
    {#if status.data}
      <details open={recovered}>
        <summary>{$messages.recovery.passkeys}</summary>
        <ul>
          {#each status.data.passkeys as date, index (index)}
            <li>
              {date === null
                ? $messages.recovery.existingPasskey
                : $messages.recovery.passkeyAdded(formattedDate(date))}
            </li>
          {/each}
        </ul>
      </details>
    {/if}
  </div>
</section>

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
  section {
    max-inline-size: 42rem;
  }

  h2,
  h3,
  p {
    margin: 0;
  }

  h2 {
    margin-block-end: var(--wa-space-m);
  }

  wa-callout {
    margin-block-end: var(--wa-space-m);
  }

  .settings {
    border: 1px solid var(--wa-color-surface-border);
    border-radius: var(--wa-border-radius-m);
  }

  .setting {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: var(--wa-space-s);
    padding: var(--wa-space-s) var(--wa-space-m);
  }

  h3 {
    font-size: inherit;
  }

  .setting p,
  .feedback {
    font-size: var(--wa-font-size-s);
  }

  .error {
    flex-basis: 100%;
    color: var(--wa-color-danger-on-quiet);
  }

  details {
    border-block-start: 1px solid var(--wa-color-surface-border);
  }

  summary {
    padding: var(--wa-space-s) var(--wa-space-m);
    cursor: pointer;
    font-weight: var(--wa-font-weight-semibold);
  }

  ul {
    margin-block-start: 0;
    padding-inline: calc(var(--wa-space-m) + var(--wa-space-l)) var(--wa-space-m);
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
