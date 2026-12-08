<script lang="ts">
  import WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import WaDropdownItem from "@awesome.me/webawesome/dist/components/dropdown-item/dropdown-item.js";
  import "@awesome.me/webawesome/dist/components/dropdown/dropdown.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import type { WaSelectEvent } from "@awesome.me/webawesome/dist/events/select.js";
  import { tick } from "svelte";

  import { messages } from "../i18n";
  import type { RecipeStep } from "./api";
  import { maxSteps } from "./instructions";

  let { steps = $bindable(), disabled }: { steps: RecipeStep[]; disabled: boolean } = $props();
  let editing = $state<RecipeStep & { isNew: boolean }>();
  let field = $state<HTMLTextAreaElement>();
  let stepList = $state<HTMLOListElement>();
  let addButton = $state<WaButton>();
  const visibleSteps = $derived(editing?.isNew ? [...steps, editing] : steps);

  export const applyEdit = () => {
    if (editing?.text.trim()) {
      const { id, text, isNew } = editing;
      if (isNew) {
        steps = [...steps, { id, text }];
      } else {
        const step = steps.find((step) => step.id === id);
        if (step) {
          step.text = text;
        }
      }
    }
    editing = undefined;
  };

  const openEdit = async (step?: RecipeStep) => {
    applyEdit();
    editing = { id: step?.id ?? crypto.randomUUID(), text: step?.text ?? "", isNew: !step };
    await tick();
    field?.focus();
  };

  const finishEdit = async (apply: boolean) => {
    const id = editing?.id;
    if (apply) {
      applyEdit();
    } else {
      editing = undefined;
    }
    await tick();
    const row =
      id &&
      stepList?.querySelector<HTMLButtonElement>(
        `[data-step-id="${CSS.escape(id)}"] .step-preview`,
      );
    (row || addButton)?.focus();
  };

  const selectAction = async (event: WaSelectEvent, index: number) => {
    const action = (event.detail.item as WaDropdownItem).value;
    if (action === "remove") {
      steps = steps.filter((_, position) => position !== index);
      await tick();
      const neighbor = stepList?.children[Math.min(index, steps.length - 1)];
      (neighbor?.querySelector<HTMLButtonElement>(".step-preview") ?? addButton)?.focus();
      return;
    }
    const target = index + (action === "up" ? -1 : 1);
    const reordered = [...steps];
    [reordered[index], reordered[target]] = [reordered[target], reordered[index]];
    steps = reordered;
  };
</script>

<section>
  {#if visibleSteps.length}
    <h2>{$messages.recipes.instructions}</h2>
    <ol bind:this={stepList}>
      {#each visibleSteps as step, index (step.id)}
        <li data-step-id={step.id}>
          {#if editing?.id === step.id}
            <div class="expanded">
              <label>
                {$messages.recipes.step(index + 1)}
                <textarea
                  bind:this={field}
                  bind:value={editing.text}
                  rows="3"
                  onkeydown={(event) => {
                    if (event.key === "Escape" && !event.isComposing) {
                      event.preventDefault();
                      void finishEdit(false);
                    }
                  }}></textarea>
              </label>
              <div class="step-actions">
                <wa-button appearance="plain" {disabled} onclick={() => finishEdit(false)}>
                  {$messages.common.cancel}
                </wa-button>
                <wa-button
                  variant="brand"
                  disabled={disabled || !editing.text.trim()}
                  onclick={() => finishEdit(true)}
                >
                  {$messages.recipes.applyStep}
                </wa-button>
              </div>
            </div>
          {:else}
            <div class="step-row">
              <button
                type="button"
                class="step-preview"
                aria-label={`${$messages.recipes.editStep(index + 1)}: ${step.text}`}
                {disabled}
                onclick={() => openEdit(step)}
              >
                <span class="step-number" aria-hidden="true">{index + 1}</span>
                <span class="step-text">{step.text}</span>
              </button>
              <wa-dropdown
                placement="bottom-end"
                onwa-select={(event: WaSelectEvent) => selectAction(event, index)}
              >
                <wa-button slot="trigger" appearance="plain" {disabled}>
                  <wa-icon
                    name="ellipsis-vertical"
                    label={$messages.recipes.stepActions(index + 1)}
                  >
                  </wa-icon>
                </wa-button>
                <wa-dropdown-item value="up" disabled={index === 0}>
                  <wa-icon slot="icon" name="arrow-up"></wa-icon>
                  {$messages.recipes.moveStepUp(index + 1)}
                </wa-dropdown-item>
                <wa-dropdown-item value="down" disabled={index === steps.length - 1}>
                  <wa-icon slot="icon" name="arrow-down"></wa-icon>
                  {$messages.recipes.moveStepDown(index + 1)}
                </wa-dropdown-item>
                <wa-dropdown-item value="remove" variant="danger">
                  <wa-icon slot="icon" name="trash-can"></wa-icon>
                  {$messages.recipes.removeStep(index + 1)}
                </wa-dropdown-item>
              </wa-dropdown>
            </div>
          {/if}
        </li>
      {/each}
    </ol>
  {/if}
  <wa-button
    bind:this={addButton}
    disabled={disabled || visibleSteps.length >= maxSteps}
    onclick={() => openEdit()}
  >
    <wa-icon slot="start" name="plus"></wa-icon>
    {visibleSteps.length ? $messages.recipes.addStep : $messages.recipes.addInstructions}
  </wa-button>
  {#if visibleSteps.length >= maxSteps}
    <p>{$messages.recipes.tooManySteps}</p>
  {/if}
</section>

<style>
  section {
    margin-block-start: var(--wa-space-xl);
  }

  ol {
    list-style: none;
    padding: 0;
  }

  li + li {
    border-block-start: 1px solid var(--wa-color-surface-border);
  }

  .step-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
  }

  .step-preview {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: var(--wa-space-xs);
    align-items: start;
    min-block-size: 2.75rem;
    padding: var(--wa-space-xs);
    border: 0;
    border-radius: var(--wa-border-radius-s);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: start;
    cursor: pointer;
  }

  .step-preview:hover {
    background: var(--wa-color-surface-raised);
  }

  .step-number {
    min-inline-size: 1.5em;
    border-radius: var(--wa-border-radius-s);
    background: var(--wa-color-brand-fill-quiet);
    color: var(--wa-color-brand-on-quiet);
    text-align: center;
  }

  .step-text {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    overflow: hidden;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }

  .step-row wa-button {
    --wa-form-control-height: 2.75rem;
  }

  .expanded {
    padding: var(--wa-space-s);
    margin-block: var(--wa-space-2xs);
    border-radius: var(--wa-border-radius-m);
    background: var(--wa-color-brand-fill-quiet);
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

  .step-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--wa-space-xs);
    justify-content: end;
    margin-block-start: var(--wa-space-xs);
  }
</style>
