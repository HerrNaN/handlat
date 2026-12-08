<script lang="ts">
  import WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import { tick } from "svelte";

  import { messages } from "../i18n";
  import type { RecipeStep } from "./api";
  import { maxSteps } from "./instructions";

  let { steps = $bindable(), disabled }: { steps: RecipeStep[]; disabled: boolean } = $props();
  let stepList = $state<HTMLOListElement>();
  let addButton = $state<WaButton>();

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
</script>

<section>
  {#if steps.length}
    <h2>{$messages.recipes.instructions}</h2>
    <ol bind:this={stepList}>
      {#each steps as step, index (step.id)}
        <li>
          <label>
            {$messages.recipes.step(index + 1)}
            <textarea
              rows="2"
              value={step.text}
              oninput={(event) => (step.text = event.currentTarget.value)}></textarea>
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
  <wa-button
    bind:this={addButton}
    disabled={disabled || steps.length >= maxSteps}
    onclick={addStep}
  >
    <wa-icon slot="start" name="plus"></wa-icon>
    {steps.length ? $messages.recipes.addStep : $messages.recipes.addInstructions}
  </wa-button>
  {#if steps.length >= maxSteps}
    <p>{$messages.recipes.tooManySteps}</p>
  {/if}
</section>

<style>
  section {
    margin-block-start: var(--wa-space-xl);
  }

  ol {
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

  .step-actions {
    display: flex;
    flex-wrap: wrap;
    gap: var(--wa-space-xs);
    justify-content: end;
  }
</style>
