<script lang="ts">
  import WaDrawer from "@awesome.me/webawesome/dist/components/drawer/drawer.js";
  import WaInput from "@awesome.me/webawesome/dist/components/input/input.js";
  import WaToast from "@awesome.me/webawesome/dist/components/toast/toast.js";
  import { onDestroy } from "svelte";

  import { language, messages } from "../i18n";
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";

  import "@awesome.me/webawesome/dist/styles/utilities/visually-hidden.css";

  import { observeKeyboardDismissal } from "../utils/keyboard";
  import type { AddItemResult, NewItem } from "./api";
  import { classify, departments } from "./classifier";
  import { formatQuantity, parseItemInput } from "./quantity";

  let input = $state<WaInput>();
  let drawer = $state<WaDrawer>();
  let toast = $state<WaToast>();
  let stopObserving: (() => void) | undefined;

  const stop = () => {
    stopObserving?.();
    stopObserving = undefined;
  };
  const show = () => {
    stop();
    stopObserving = observeKeyboardDismissal(() => {
      if (drawer) {
        drawer.open = false;
      }
    });
  };
  const open = async () => {
    if (!drawer || !input) {
      return;
    }

    // The drawer finds its focus target by attribute; Svelte only sets the input property.
    input.setAttribute("autofocus", "");
    drawer.open = true;
    await drawer.updateComplete;
    if (drawer.open) {
      input.focus();
    }
  };
  onDestroy(stop);
  let { error, onAdd }: { error?: string; onAdd: (item: NewItem) => Promise<AddItemResult> } =
    $props();

  const handleAdd = async () => {
    if (!input) {
      return;
    }

    const text = input.value?.trim();
    if (text) {
      // Clear before saving so the next item can be entered without losing focus.
      input.value = "";
      try {
        const item = parseItemInput(text);
        const result = await onAdd({
          id: crypto.randomUUID(),
          ...item,
          department: classify(item.text, departments).id,
        });
        const merged = result.items.find((item) => item.id === result.mergedItemId);
        if (merged?.amount) {
          const quantity = formatQuantity(
            merged.amount,
            merged.unit && $messages.units[merged.unit],
            $language,
          );
          await toast?.create($messages.items.mergeUpdated(merged.text, quantity), {
            variant: "success",
          });
        }
      } catch {
        // The parent displays the error. Leave any newer input untouched.
      }
    }
  };

  const handleKeydown = (e: KeyboardEvent) => {
    if (e.key === "Enter") {
      e.preventDefault();
      void handleAdd();
    }
  };
</script>

<div class="input-wrapper">
  <wa-toast bind:this={toast} placement="top-center"></wa-toast>
  <wa-drawer
    bind:this={drawer}
    placement="bottom"
    light-dismiss
    without-header
    onwa-show={show}
    onwa-hide={stop}
  >
    <wa-input
      bind:this={input}
      enterkeyhint="go"
      placeholder={$messages.items.example}
      onkeydown={handleKeydown}
    >
      <span slot="label" class="wa-visually-hidden-force">{$messages.items.add}</span>
    </wa-input>
    {#if error}
      <p role="alert">{error}</p>
    {/if}
  </wa-drawer>
  <wa-button size="l" variant="brand" onclick={open}>
    <wa-icon slot="start" name="plus" aria-hidden="true"></wa-icon>
    {$messages.items.add}
  </wa-button>
</div>

<style>
  wa-toast {
    overflow-wrap: anywhere;
  }

  .input-wrapper {
    margin-block-start: auto;
    align-self: flex-end;
    flex-shrink: 0;
    display: flex;
    justify-content: flex-end;
    align-items: flex-end;
  }

  wa-button {
    margin: var(--wa-space-s) var(--wa-space-m);
    --wa-form-control-height: 3rem;
  }

  wa-button::part(base) {
    border-radius: 2rem;
    box-shadow: 0 4px 12px rgb(23 45 131 / 18%);
    font-size: 1rem;
    font-weight: 600;
  }

  wa-drawer::part(body) {
    width: min(100%, var(--content-width));
    box-sizing: border-box;
    margin-inline: auto;
  }

  wa-drawer {
    --size: min-content;
    --show-duration: 0;

    :global(&[open] + wa-button) {
      display: none;
    }
  }

  wa-input {
    width: 100%;
  }
</style>
