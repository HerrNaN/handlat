<script lang="ts">
  import WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import WaDialog from "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import { tick } from "svelte";

  import { messages } from "../i18n";
  import type { RecipeStep } from "./api";
  import {
    instructionLength,
    maxInstructionLength,
    maxSteps,
    splitInstructions,
  } from "./instructions";

  let { steps = $bindable(), disabled }: { steps: RecipeStep[]; disabled: boolean } = $props();
  const previewID = $props.id();
  let stepList = $state<HTMLOListElement>();
  let addButton = $state<WaButton>();
  let pasteDialog = $state<WaDialog>();
  let replacedID = $state<string>();
  let source = $state("");
  let mode = $state<"keep" | "split">("keep");
  const preview = $derived(
    !source.trim() ? [] : mode === "split" ? splitInstructions(source) : [source],
  );
  const previewTooMany = $derived(steps.length + preview.length - (replacedID ? 1 : 0) > maxSteps);
  const previewTooLong = $derived(
    instructionLength([
      ...steps.filter(({ id, text }) => id !== replacedID && text.trim()).map(({ text }) => text),
      ...preview,
    ]) > maxInstructionLength,
  );

  const addStep = async () => {
    steps.push({ id: crypto.randomUUID(), text: "" });
    await tick();
    stepList?.lastElementChild?.querySelector("textarea")?.focus();
  };

  const moveStep = async (index: number, direction: -1 | 1) => {
    const target = index + direction;
    const reordered = [...steps];
    [reordered[index], reordered[target]] = [reordered[target], reordered[index]];
    steps = reordered;

    await tick();
    const row = stepList?.children[target];
    const sameDirection = row?.querySelector<WaButton>(
      `[data-move="${direction}"]:not([disabled])`,
    );
    (sameDirection ?? row?.querySelector<WaButton>("[data-move]:not([disabled])"))?.focus();
  };

  const removeStep = async (index: number) => {
    steps = steps.filter((_, position) => position !== index);
    await tick();
    const adjacent = stepList?.children[Math.min(index, steps.length - 1)];
    (adjacent?.querySelector<WaButton>("wa-button:last-child") ?? addButton)?.focus();
  };

  const openPaste = (text = "", id?: string) => {
    source = text;
    mode = "keep";
    replacedID = id;
    if (pasteDialog) {
      pasteDialog.open = true;
    }
  };

  const pasteIntoStep = (event: ClipboardEvent, step: RecipeStep) => {
    const text = event.clipboardData?.getData("text/plain");
    const input = event.currentTarget as HTMLTextAreaElement;
    // A paste that replaces a whole step can also become several steps.
    if (
      text &&
      /[\r\n]/.test(text) &&
      input.selectionStart === 0 &&
      input.selectionEnd === input.value.length
    ) {
      event.preventDefault();
      openPaste(text, step.id);
    }
  };

  const pasteIntoPreview = (event: ClipboardEvent) => {
    const text = event.clipboardData?.getData("text/plain");
    if (!text) {
      return;
    }

    // A textarea normalizes line endings. Keep the original clipboard text in the draft.
    event.preventDefault();
    const input = event.currentTarget as HTMLTextAreaElement;
    const { value, selectionStart, selectionEnd } = input;
    input.setRangeText(text, selectionStart, selectionEnd, "end");
    source = value.slice(0, selectionStart) + text + value.slice(selectionEnd);
  };

  const applyPaste = () => {
    const existing = steps.findIndex(({ id }) => id === replacedID);
    const additions = preview.map((text, index) => ({
      id: (index === 0 ? replacedID : undefined) ?? crypto.randomUUID(),
      text,
    }));
    steps.splice(existing === -1 ? steps.length : existing, existing === -1 ? 0 : 1, ...additions);
    if (pasteDialog) {
      pasteDialog.open = false;
    }
  };
</script>

<section>
  {#if steps.length}
    <h2>{$messages.recipes.instructions}</h2>
    <ol class="editor" bind:this={stepList}>
      {#each steps as step, index (step.id)}
        <li>
          <label>
            {$messages.recipes.step(index + 1)}
            <textarea
              rows="2"
              value={step.text}
              oninput={(event) => (step.text = event.currentTarget.value)}
              onpaste={(event) => pasteIntoStep(event, step)}></textarea>
          </label>
          <div class="step-actions">
            <wa-button
              data-move="-1"
              appearance="plain"
              disabled={disabled || index === 0}
              onclick={() => moveStep(index, -1)}
            >
              <wa-icon name="arrow-up" label={$messages.recipes.moveStepUp(index + 1)}></wa-icon>
            </wa-button>
            <wa-button
              data-move="1"
              appearance="plain"
              disabled={disabled || index === steps.length - 1}
              onclick={() => moveStep(index, 1)}
            >
              <wa-icon name="arrow-down" label={$messages.recipes.moveStepDown(index + 1)}
              ></wa-icon>
            </wa-button>
            <wa-button
              variant="danger"
              appearance="plain"
              {disabled}
              onclick={() => removeStep(index)}
            >
              <wa-icon name="trash-can" label={$messages.recipes.removeStep(index + 1)}></wa-icon>
            </wa-button>
          </div>
        </li>
      {/each}
    </ol>
  {/if}
  <div class="add-actions">
    <wa-button
      bind:this={addButton}
      disabled={disabled || steps.length >= maxSteps}
      onclick={addStep}
    >
      <wa-icon slot="start" name="plus"></wa-icon>
      {steps.length ? $messages.recipes.addStep : $messages.recipes.addInstructions}
    </wa-button>
    <wa-button
      appearance="plain"
      disabled={disabled || steps.length >= maxSteps}
      onclick={() => openPaste()}
    >
      {$messages.recipes.pasteInstructions}
    </wa-button>
  </div>
  {#if steps.length >= maxSteps}
    <p>{$messages.recipes.tooManySteps}</p>
  {/if}
</section>

<wa-dialog bind:this={pasteDialog} label={$messages.recipes.pasteInstructions} light-dismiss>
  <label>
    {$messages.recipes.instructionText}
    <textarea
      rows="4"
      value={source.replace(/\r\n?/g, "\n")}
      oninput={(event) => (source = event.currentTarget.value)}
      onpaste={pasteIntoPreview}></textarea>
  </label>
  <div class="choices">
    <label
      ><input type="radio" value="keep" bind:group={mode} /> {$messages.recipes.keepOneStep}</label
    >
    <label
      ><input type="radio" value="split" bind:group={mode} />
      {$messages.recipes.splitOnBlankLines}</label
    >
  </div>
  {#if preview.length}
    <h3 id={previewID}>{$messages.recipes.stepPreview}</h3>
    <ol class="preview" aria-labelledby={previewID}>
      {#each preview as text, index (index)}
        <li>{text}</li>
      {/each}
    </ol>
  {/if}
  {#if previewTooMany}
    <p role="alert">{$messages.recipes.tooManySteps}</p>
  {:else if previewTooLong}
    <p role="alert">{$messages.recipes.instructionsTooLong}</p>
  {/if}
  <wa-button slot="footer" data-dialog="close">{$messages.common.cancel}</wa-button>
  <wa-button
    slot="footer"
    variant="brand"
    disabled={!preview.length || previewTooMany || previewTooLong}
    onclick={applyPaste}
  >
    {$messages.recipes.applySteps}
  </wa-button>
</wa-dialog>

<style>
  section {
    margin-block-start: var(--wa-space-xl);
  }

  .editor {
    display: grid;
    gap: var(--wa-space-m);
    list-style: none;
    padding: 0;
  }

  textarea {
    display: block;
    box-sizing: border-box;
    inline-size: 100%;
    margin-block-start: var(--wa-space-2xs);
    padding: var(--wa-space-xs) var(--wa-space-s);
    border: var(--wa-form-control-border-width) solid var(--wa-form-control-border-color);
    border-radius: var(--wa-form-control-border-radius);
    background: var(--wa-color-surface-default);
    color: inherit;
    font: inherit;
    resize: vertical;
  }

  .step-actions,
  .add-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--wa-space-xs);
  }

  .step-actions {
    justify-content: end;
  }

  .choices {
    display: grid;
    margin-block-start: var(--wa-space-s);
  }

  .choices label {
    display: flex;
    align-items: center;
    gap: var(--wa-space-xs);
    min-block-size: var(--wa-form-control-height);
  }

  .preview li {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
</style>
