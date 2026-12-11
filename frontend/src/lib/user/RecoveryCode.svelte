<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import { startAuthentication } from "@simplewebauthn/browser";
  import { createQuery } from "@tanstack/svelte-query";
  import z from "zod";

  import { post, readApiError } from "../api";
  import { language, messages } from "../i18n";
  import { passkeyErrorMessage } from "../i18n/errors";
  import { queryClient } from "../query";
  import { accountNotice, setAccountNotice } from "./session";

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
  let copied = $state(false);
  let copyFailed = $state(false);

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
      if ($accountNotice === "enrolled") {
        setAccountNotice(undefined);
      }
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
      copied = true;
      copyFailed = false;
    } catch {
      copyFailed = true;
    }
  };

  const close = () => {
    code = undefined;
    copied = false;
    copyFailed = false;
  };

  const formattedDate = (timestamp: number) =>
    new Intl.DateTimeFormat($language, { dateStyle: "medium" }).format(timestamp * 1000);
</script>

<section aria-labelledby="recovery-account-heading">
  <h2 id="recovery-account-heading">{$messages.recovery.account}</h2>
  <div class="card">
    <h3>{$messages.recovery.code}</h3>
    {#if $accountNotice === "recovered"}
      <p role="status">
        {status.data?.ready ? $messages.recovery.reviewAfterRecovery : $messages.recovery.recovered}
      </p>
    {:else if $accountNotice === "enrolled" && !status.data?.ready}
      <p role="status">{$messages.recovery.enrolled}</p>
    {:else}
      <p>{$messages.recovery.description}</p>
    {/if}
    {#if status.data}
      <div class="actions">
        <p>{status.data.ready ? $messages.recovery.ready : $messages.recovery.notSet}</p>
        <wa-button disabled={pending} loading={pending} onclick={generate}>
          {status.data.ready ? $messages.recovery.replace : $messages.recovery.setUp}
        </wa-button>
      </div>
    {:else if status.isError}
      <p role="alert">{$messages.recovery.statusFailed}</p>
      <wa-button onclick={() => status.refetch()}>{$messages.common.tryAgain}</wa-button>
    {/if}
    {#if error}
      <p role="alert">{passkeyErrorMessage(error, $messages, $messages.recovery.setupFailed)}</p>
    {/if}
  </div>

  {#if status.data}
    <details open={$accountNotice === "recovered"}>
      <summary>{$messages.recovery.reviewPasskeys}</summary>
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
</section>

<wa-dialog label={$messages.recovery.saveCode} open={Boolean(code)} onwa-hide={close}>
  <div class="show-code">
    <p>{$messages.recovery.safeStorage}</p>
    {#if code}
      <code class="recovery-secret">{code}</code>
    {/if}
    {#if copied}
      <p role="status">{$messages.recovery.copied}</p>
    {:else if copyFailed}
      <p role="alert">{$messages.recovery.copyFailed}</p>
    {/if}
  </div>
  <wa-button slot="footer" onclick={copy}>{$messages.recovery.copyCode}</wa-button>
  <wa-button slot="footer" variant="brand" data-dialog="close">{$messages.common.done}</wa-button>
</wa-dialog>

<style>
  h2,
  h3,
  p {
    margin: 0;
  }

  h2 {
    margin-block-end: var(--wa-space-m);
  }

  .card,
  .show-code {
    display: grid;
    gap: var(--wa-space-s);
  }

  .card {
    border: 1px solid var(--wa-color-surface-border);
    border-radius: var(--wa-border-radius-m);
    padding: var(--wa-space-m);
  }

  .actions {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: var(--wa-space-s);
  }

  details {
    margin-block-start: var(--wa-space-m);
  }

  code {
    display: block;
    user-select: all;
    overflow-wrap: anywhere;
    padding: var(--wa-space-s);
    border-radius: var(--wa-border-radius-s);
    background: var(--wa-color-surface-raised);
  }
</style>
