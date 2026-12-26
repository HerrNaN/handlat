<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/callout/callout.js";
  import "@awesome.me/webawesome/dist/components/copy-button/copy-button.js";
  import WaDialog from "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import WaInput from "@awesome.me/webawesome/dist/components/input/input.js";
  import type { Snippet } from "svelte";

  import { messages } from "../i18n";
  import { errorMessage } from "../i18n/errors";

  const {
    createLink,
    label,
    name,
    note,
    children,
  }: {
    createLink: () => Promise<string>;
    label: string;
    name: string;
    note?: string;
    children: Snippet<[() => Promise<void>]>;
  } = $props();
  let dialog = $state<WaDialog>();
  let pending = $state(false);
  let link = $state("");
  let invitationError = $state<unknown>();
  let shareError = $state<"shareFailed" | "copyManually">();
  const error = $derived(
    shareError
      ? $messages.invitations[shareError]
      : invitationError
        ? errorMessage(invitationError, $messages, $messages.errors.createInvitation)
        : undefined,
  );

  const shareData = () => ({
    title: name,
    text: $messages.invitations.shareText(name),
    url: link,
  });
  const shareNative = async () => {
    try {
      await navigator.share(shareData());
      if (dialog) {
        dialog.open = false;
      }
    } catch (cause) {
      if (cause instanceof Error && cause.name === "AbortError") {
        return;
      }
      shareError = "shareFailed";
    }
  };

  const share = async () => {
    if (pending) {
      return;
    }
    pending = true;
    link = "";
    invitationError = undefined;
    shareError = undefined;
    try {
      link = new URL(await createLink(), location.origin).href;
      if (!note && navigator.share) {
        try {
          await navigator.share(shareData());
          return;
        } catch (cause) {
          if (cause instanceof Error && cause.name === "AbortError") {
            return;
          }
          // Sharing may require a fresh user gesture after the link request.
          // Offer the copy fallback if the browser cannot open its share sheet.
        }
      }
    } catch (cause) {
      invitationError = cause;
    } finally {
      pending = false;
    }
    if (dialog) {
      dialog.open = true;
    }
  };
</script>

{@render children(share)}

<wa-dialog bind:this={dialog} {label} light-dismiss>
  {#if link}
    {#if note}
      <wa-callout class="note" variant="warning" size="s">
        <wa-icon slot="icon" name="triangle-exclamation" aria-hidden="true"></wa-icon>
        {note}
      </wa-callout>
    {/if}
    <p>{$messages.invitations.shareDescription}</p>
    <wa-input
      label={$messages.invitations.link}
      value={link}
      readonly
      onfocus={(event: FocusEvent) => (event.currentTarget as WaInput).select()}
    >
      <wa-copy-button
        slot="end"
        value={link}
        tooltip="none"
        title={$messages.invitations.copyLink}
        copy-label={$messages.invitations.copyLink}
        success-label={$messages.invitations.copied}
        error-label={$messages.invitations.copyManually}
        onwa-copy={() => (shareError = undefined)}
        onwa-error={() => (shareError = "copyManually")}
      ></wa-copy-button>
    </wa-input>
    {#if typeof navigator.share === "function"}<wa-button slot="footer" onclick={shareNative}
        >{$messages.invitations.shareInvitation}</wa-button
      >{/if}
  {/if}
  {#if error}<p role="alert">{error}</p>{/if}
  <wa-button slot="footer" data-dialog="close">{$messages.common.done}</wa-button>
</wa-dialog>

<style>
  .note {
    margin-block-end: var(--wa-space-s);
  }
</style>
