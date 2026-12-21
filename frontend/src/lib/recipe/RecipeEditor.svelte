<script lang="ts">
  import WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import WaDialog from "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import WaInput from "@awesome.me/webawesome/dist/components/input/input.js";
  import WaNumberInput from "@awesome.me/webawesome/dist/components/number-input/number-input.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import { createMutation } from "@tanstack/svelte-query";
  import { tick, untrack } from "svelte";

  import "@awesome.me/webawesome/dist/styles/utilities/visually-hidden.css";

  import { ApiError } from "../api";
  import { language, messages } from "../i18n";
  import { formatQuantity, parseItemInput } from "../list/quantity";
  import { saveRecipe, type Recipe, type RecipeDraft } from "./api";
  import EditIngredient from "./EditIngredient.svelte";
  import { formatIngredientName } from "./ingredientName";
  import { groupIngredients, type RecipeDetails } from "./mockDetails";
  import { parsePortions } from "./scale";

  const maxIngredients = 100;
  type Ingredient = RecipeDraft["ingredients"][number];
  let nextKey = 0;

  let {
    recipe,
    cookbookId,
    details,
    initialSection = 0,
    onSave,
    onCancel,
  }: {
    recipe?: Recipe;
    details: RecipeDetails;
    initialSection?: number;
    cookbookId?: string;
    onSave: (value: Recipe, metadata: RecipeDetails) => void;
    onCancel: () => void;
  } = $props();

  // The draft is seeded once so background refetches cannot overwrite unsaved edits.
  const initial = untrack(() => recipe);
  const id = initial?.id ?? crypto.randomUUID();
  const parts = $state(
    untrack(() =>
      groupIngredients(details, initial?.ingredients ?? []).map((part) => ({
        ...part,
        pending: "",
        rows: part.rows.map((ingredient) => ({ key: nextKey++, ingredient })),
      })),
    ),
  );
  let source = $state(untrack(() => details.source));
  let showDetails = $state(untrack(() => parts.length === 1));
  let index = $state(untrack(() => Math.min(initialSection, parts.length - 1)));
  const active = $derived(parts[index]);
  const rows = $derived(active.rows);
  const total = $derived(parts.reduce((sum, p) => sum + p.rows.length, 0));
  let content: HTMLDivElement;
  let dialog: WaDialog;
  let row = $state(0);
  let text = $state("");
  let first = $state("");
  let emptySection = $state(false);
  const titles = $derived({
    sections: $messages.recipes.sections,
    add: $messages.recipes.addSection,
    rename: $messages.recipes.sectionName,
    remove: $messages.recipes.deleteSection,
    step: $messages.recipes.step,
  });
  let mode = $state<keyof typeof titles>("sections");
  const open = (action: keyof typeof titles, position = 0) => {
    row = position;
    mode = action;
    first = parts[0].name;
    text = action === "rename" ? parts[position].name : "";
    dialog.open = true;
  };
  const select = (position: number) => {
    index = position;
    emptySection = false;
    ingredientError = undefined;
    dialog.open = false;
    content.scrollTop = 0;
  };
  const move = (from: number, to: number) => {
    const current = active;
    [parts[from], parts[to]] = [parts[to], parts[from]];
    index = parts.indexOf(current);
  };
  const addStep = async (position: number) => {
    if (dialog.open) {
      await new Promise<void>((resolve) => {
        // Web Awesome schedules focus restoration to the menu trigger after dismissal.
        dialog.addEventListener("wa-after-hide", () => setTimeout(resolve, 0), { once: true });
        dialog.open = false;
      });
    }
    active.steps.splice(position, 0, "");
    await tick();
    content.querySelectorAll("textarea")[position]?.focus();
  };
  const apply = (event: SubmitEvent) => {
    event.preventDefault();
    const value = text.trim();
    if (!value) return;
    if (mode === "add") {
      if (parts.length === 1) {
        if (!first.trim()) return;
        parts[0].name = first.trim();
      }
      parts.push({ name: value, rows: [], pending: "", steps: [] });
      showDetails = false;
      select(parts.length - 1);
    } else if (mode === "rename") {
      parts[row].name = value;
    }
    dialog.open = false;
  };
  const remove = () => {
    const current = active;
    parts.splice(row, 1);
    if (parts.length === 1) parts[0].name = "";
    select(parts.includes(current) ? parts.indexOf(current) : Math.min(row, parts.length - 1));
  };
  let nameInput = $state<WaInput>();
  let yieldInput = $state<WaNumberInput>();
  let ingredientInput = $state<WaInput>();
  let addIngredientButton = $state<WaButton>();
  let editDialog = $state<WaDialog>();
  let editingKey = $state<number>();
  const editing = $derived(rows.find(({ key }) => key === editingKey));
  let ingredientError = $state<"invalidIngredientName" | "tooManyIngredients">();
  let invalid = $state(false);

  const save = createMutation(() => ({
    mutationFn: ({ draft }: { draft: RecipeDraft; metadata: RecipeDetails }) =>
      saveRecipe(id, draft, !initial, cookbookId),
    onSuccess: (saved, { metadata }) => onSave(saved, metadata),
  }));

  const appendIngredient = (part: typeof active) => {
    const input = part.pending.trim();
    if (!input) {
      return true;
    }
    if (total >= maxIngredients) {
      ingredientError = "tooManyIngredients";
      return false;
    }
    const { text, amount, unit } = parseItemInput(input);
    if ([...text].length > 200) {
      ingredientError = "invalidIngredientName";
      return false;
    }
    part.rows.push({ key: nextKey++, ingredient: { name: text, amount, unit } });
    part.pending = "";
    emptySection = false;
    ingredientError = undefined;
    invalid = false;
    return true;
  };

  const addIngredient = () => {
    if (save.isPending) {
      return;
    }
    appendIngredient(active);
    if (ingredientInput) ingredientInput.value = active.pending;
    ingredientInput?.focus();
  };
  const onIngredientKeydown = (event: KeyboardEvent) => {
    if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      addIngredient();
    }
  };

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    if (save.isPending) {
      return;
    }
    save.reset();
    const name = nameInput?.value?.trim();
    const portions = parsePortions(yieldInput?.value ?? "");
    for (const [i, part] of parts.entries()) {
      if (!appendIngredient(part)) {
        index = i;
        void tick().then(() => ingredientInput?.focus());
        return;
      }
    }
    invalid = !name || portions === undefined || !total;
    if (!name || portions === undefined || !total) {
      showDetails = true;
      if (!name || portions === undefined) {
        content.scrollTop = 0;
        void tick().then(() => (!name ? nameInput : yieldInput)?.focus());
      }
      return;
    }
    const sections = parts.map((part) => ({
      name: part.name,
      count: part.rows.length,
      steps: part.steps.map((step) => step.trim()).filter(Boolean),
    }));
    const empty = sections.findIndex((part) => !part.count && !part.steps.length);
    if (empty >= 0) {
      select(empty);
      emptySection = true;
      return;
    }
    save.mutate({
      draft: {
        name,
        portions,
        ingredients: parts.flatMap((part) => part.rows.map((r) => r.ingredient)),
      },
      metadata: { source: source.trim(), sections },
    });
  };

  const openEditor = (key: number) => {
    editingKey = key;
    if (editDialog) {
      editDialog.open = true;
    }
  };
  const updateIngredient = (changes: Partial<Ingredient>) => {
    if (editing) {
      editing.ingredient = { ...editing.ingredient, ...changes };
    }
  };
  const removeIngredient = (ingredientKey: number, removeButton: HTMLElement) => {
    const row = removeButton.closest("li");
    const adjacentRow = row?.nextElementSibling ?? row?.previousElementSibling;
    const focusTarget = adjacentRow?.querySelector("button") ?? addIngredientButton;

    active.rows = rows.filter(({ key }) => key !== ingredientKey);
    ingredientError = undefined;
    focusTarget?.focus();
  };
</script>

<form novalidate onsubmit={submit}>
  <header>
    <div class="actions">
      <wa-button appearance="plain" onclick={onCancel} disabled={save.isPending}
        >{$messages.common.cancel}</wa-button
      >
      <h1>{initial ? $messages.recipes.edit : $messages.recipes.newRecipe}</h1>
      <wa-button variant="brand" type="submit" loading={save.isPending}>
        {$messages.recipes.save}
      </wa-button>
    </div>
  </header>
  <div
    class="fields"
    bind:this={content}
    oninput={() => {
      invalid = false;
      emptySection = false;
    }}
  >
    <fieldset disabled={save.isPending}>
      {#if !showDetails}
        <button type="button" class="title" onclick={() => (showDetails = true)}>
          <span
            ><strong>{nameInput?.value || initial?.name || $messages.recipes.newRecipe}</strong>
            <small
              >{source || "+ " + $messages.recipes.addSource} · {yieldInput?.value ||
                initial?.portions ||
                1}
              {$messages.recipes.targetPortions}</small
            ></span
          >
          <span>{$messages.recipes.editShort}</span>
        </button>
      {/if}
      <div class="details" hidden={!showDetails}>
        <wa-input
          bind:this={nameInput}
          value={initial?.name ?? ""}
          label={$messages.recipes.name}
          maxlength={200}
          required
        ></wa-input>
        <label
          >{$messages.recipes.source}<input
            bind:value={source}
            placeholder={$messages.recipes.sourceHint}
          /></label
        >
        <wa-number-input
          bind:this={yieldInput}
          value={String(initial?.portions ?? 1)}
          label={$messages.recipes.yield}
          min={1}
          max={Number.MAX_SAFE_INTEGER}
          step={1}
          inputmode="numeric"
          required
        >
          <span slot="end">{$messages.recipes.targetPortions}</span>
        </wa-number-input>
        {#if parts.length > 1}<wa-button appearance="plain" onclick={() => (showDetails = false)}
            >{$messages.common.done}</wa-button
          >{/if}
      </div>
      <small>{$messages.recipes.previewNote}</small>
      {#if parts.length > 1}
        <div class="switcher">
          <div>
            <wa-button appearance="plain" disabled={index === 0} onclick={() => select(index - 1)}>
              <wa-icon
                library="system"
                name="chevron-left"
                label={$messages.recipes.previousSection}
              ></wa-icon>
            </wa-button>
            <button type="button" onclick={() => open("sections")} aria-haspopup="dialog">
              <strong>{active.name}</strong>
              <small>{$messages.recipes.position(index + 1, parts.length)}</small>
              <wa-icon library="system" name="chevron-down" label={$messages.recipes.sections}
              ></wa-icon>
            </button>
            <wa-button
              appearance="plain"
              disabled={index === parts.length - 1}
              onclick={() => select(index + 1)}
            >
              <wa-icon library="system" name="chevron-right" label={$messages.recipes.nextSection}
              ></wa-icon>
            </wa-button>
          </div>
        </div>
      {/if}
      {#key active}
        <h2>{$messages.recipes.ingredients}</h2>
        <div class="add">
          <wa-input
            bind:this={ingredientInput}
            value={active.pending}
            enterkeyhint="go"
            placeholder={$messages.items.example}
            oninput={(event: Event) => {
              active.pending = (event.currentTarget as WaInput).value ?? "";
              ingredientError = undefined;
            }}
            onkeydown={onIngredientKeydown}
          >
            <span slot="label" class="wa-visually-hidden-force">{$messages.recipes.ingredient}</span
            >
          </wa-input>
          <wa-button bind:this={addIngredientButton} onclick={addIngredient}>
            <wa-icon name="plus" label={$messages.recipes.addIngredient}></wa-icon>
          </wa-button>
        </div>
        {#if ingredientError}
          <p role="alert">{$messages.recipes[ingredientError]}</p>
        {/if}
        {#if rows.length}
          <ul>
            {#each rows as { key, ingredient } (key)}
              <li>
                <button type="button" aria-haspopup="dialog" onclick={() => openEditor(key)}>
                  <span>
                    {formatQuantity(
                      ingredient.amount,
                      ingredient.unit ? $messages.units[ingredient.unit] : undefined,
                      $language,
                    )}
                  </span>
                  <span>{formatIngredientName(ingredient.name)}</span>
                </button>
                <wa-button
                  variant="danger"
                  appearance="plain"
                  disabled={save.isPending}
                  onclick={(event: MouseEvent) =>
                    removeIngredient(key, event.currentTarget as HTMLElement)}
                >
                  <wa-icon
                    name="trash-can"
                    label={$messages.recipes.removeIngredient(
                      formatIngredientName(ingredient.name),
                    )}
                  ></wa-icon>
                </wa-button>
              </li>
            {/each}
          </ul>
        {/if}
        <h2>{$messages.recipes.steps}</h2>
        {#each active.steps as _, i (i)}
          <div class="step">
            <small>{i + 1}.</small>
            <textarea
              bind:value={active.steps[i]}
              aria-label={`${$messages.recipes.step} ${i + 1}`}
              rows="2"></textarea>
            <wa-button appearance="plain" onclick={() => open("step", i)}>
              <wa-icon
                library="system"
                name="ellipsis"
                label={`${$messages.recipes.editShort} ${$messages.recipes.step} ${i + 1}`}
              ></wa-icon>
            </wa-button>
          </div>
        {/each}
        <wa-button appearance="plain" variant="brand" onclick={() => addStep(active.steps.length)}
          >+ {$messages.recipes.addStep}</wa-button
        >
      {/key}
      <wa-button class="new" appearance="outlined" onclick={() => open("add")}
        >+ {$messages.recipes.addSection}</wa-button
      >
      {#if emptySection}<p role="alert">{$messages.recipes.sectionContent}</p>{/if}
      {#if !ingredientError && (invalid || (save.error instanceof ApiError && save.error.code === "invalid_recipe"))}
        <p role="alert">{$messages.recipes.invalid}</p>
      {:else if !ingredientError && save.isError}
        <p role="alert">{$messages.recipes.saveFailed}</p>
      {/if}
    </fieldset>
  </div>
</form>

<wa-dialog
  bind:this={editDialog}
  label={$messages.recipes.editIngredient}
  light-dismiss
  onwa-after-hide={(event: Event) => {
    if (event.target === editDialog) editingKey = undefined;
  }}
>
  {#if editing}
    {#key editing.key}
      <EditIngredient ingredient={editing.ingredient} onUpdate={updateIngredient} />
    {/key}
  {/if}
</wa-dialog>

<wa-dialog bind:this={dialog} label={titles[mode]} light-dismiss>
  {#if mode === "sections"}
    {#each parts as part, i (part)}
      <div class="option">
        <button class:chosen={index === i} onclick={() => select(i)}>
          <span
            >{part.name}<small
              >{part.rows.length}
              {$messages.recipes.ingredients} · {part.steps.length}
              {$messages.recipes.step}</small
            ></span
          >
        </button>
        <wa-button size="s" disabled={!i} appearance="plain" onclick={() => move(i, i - 1)}>
          <wa-icon library="system" name="arrow-up" label={$messages.recipes.moveUp}></wa-icon>
        </wa-button>
        <wa-button
          size="s"
          disabled={i === parts.length - 1}
          appearance="plain"
          onclick={() => move(i, i + 1)}
        >
          <wa-icon library="system" name="arrow-down" label={$messages.recipes.moveDown}></wa-icon>
        </wa-button>
        <wa-button size="s" appearance="plain" onclick={() => open("rename", i)}
          >{$messages.recipes.editShort}</wa-button
        >
      </div>
    {/each}
    <wa-button variant="brand" slot="footer" onclick={() => open("add")}
      >+ {$messages.recipes.addSection}</wa-button
    >
  {:else if mode === "remove" && parts[row]}
    {@const part = parts[row]}
    <p>
      {$messages.recipes.confirmSection(
        part.name,
        part.rows.length + Number(!!part.pending.trim()),
        part.steps.length,
      )}
    </p>
    <wa-button slot="footer" data-dialog="close">{$messages.common.cancel}</wa-button>
    <wa-button slot="footer" variant="danger" onclick={remove}
      >{$messages.recipes.deleteSection}</wa-button
    >
  {:else if mode === "step"}
    <wa-button
      appearance="plain"
      variant="danger"
      onclick={() => {
        active.steps.splice(row, 1);
        dialog.open = false;
      }}>{$messages.recipes.removeStep}</wa-button
    >
    <wa-button variant="brand" onclick={() => addStep(row + 1)}
      >{$messages.recipes.insertAfter}</wa-button
    >
  {:else}
    <form onsubmit={apply}>
      {#if mode === "add" && parts.length === 1}
        <label>{$messages.recipes.firstSection}<input required bind:value={first} /></label>
      {/if}
      <label>{$messages.recipes.sectionName}<input required bind:value={text} /></label>
      <div class="actions">
        {#if mode === "rename"}
          <wa-button variant="danger" appearance="plain" onclick={() => open("remove", row)}
            >{$messages.recipes.deleteSection}</wa-button
          >
        {/if}
        <wa-button
          type="submit"
          variant="brand"
          disabled={!text.trim() || (mode === "add" && parts.length === 1 && !first.trim())}
          >{$messages.common.done}</wa-button
        >
      </div>
    </form>
  {/if}
</wa-dialog>

<style>
  .details[hidden] {
    display: none;
  }
  .title,
  .switcher div,
  .step,
  .option {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  button {
    font: inherit;
    background: none;
    border: none;
    color: inherit;
    cursor: pointer;
    text-align: start;
    padding: 0;
    min-width: 0;
  }
  h2 {
    font-size: 1.05rem;
    margin: 1rem 0 0.6rem;
  }
  small {
    display: block;
    color: var(--wa-color-text-quiet);
    margin-top: 0.25rem;
    font-size: 0.8rem;
  }

  .option {
    border-bottom: 1px solid var(--wa-color-surface-border);
  }
  .step {
    margin-top: 0.75rem;
    align-items: flex-start;
  }
  .step small {
    padding-top: 0.6rem;
    min-width: 1rem;
  }
  textarea {
    flex: 1;
    field-sizing: content;
    resize: vertical;
    min-height: 3rem;
  }
  .new {
    display: block;
    margin-top: 1rem;
    width: 100%;
  }
  label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.9rem;
    margin: 0.5rem 0;
  }
  .title {
    overflow-wrap: anywhere;
    justify-content: space-between;
    width: 100%;
    padding: 0 0 0.45rem;
  }
  .title strong {
    font-size: 1.3rem;
    letter-spacing: -0.025em;
  }
  .title span:last-child,
  .chosen {
    color: var(--wa-color-brand-on-quiet);
    font-weight: 550;
    font-size: 0.95rem;
  }
  .switcher {
    position: sticky;
    top: 0;
    padding: 0.5rem 0;
    z-index: 1;
    background: var(--wa-color-surface-default);
  }
  .switcher div {
    background: var(--wa-color-brand-fill-quiet);
    border-radius: var(--wa-border-radius-m);
    padding-block: 0.15rem;
  }
  .switcher button {
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 1;
    gap: 0.5rem;
    min-height: 2.75rem;
  }
  .switcher strong {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .switcher small,
  .switcher wa-icon {
    flex: none;
  }
  input,
  textarea {
    padding: 0.65rem 0.75rem;
    background: var(--wa-color-surface-default);
    border: 1px solid var(--wa-color-surface-border);
    border-radius: var(--wa-border-radius-m);
    font: inherit;
    font-size: 1rem;
    color: inherit;
    min-width: 0;
  }
  .option button {
    flex: 1;
    padding: 0.8rem 0;
    overflow-wrap: anywhere;
  }

  form[novalidate] {
    display: flex;
    flex: 1;
    flex-direction: column;
    min-block-size: 0;
  }

  .fields {
    flex: 1;
    min-block-size: 0;
    overflow-y: auto;
  }

  fieldset,
  .actions {
    box-sizing: border-box;
    max-inline-size: 40rem;
    margin: 0 auto;
    padding: var(--wa-space-l);
  }

  fieldset {
    border: 0;
    min-inline-size: 0;
  }

  .details,
  .add {
    display: grid;
    gap: var(--wa-space-s);
  }

  wa-number-input {
    max-inline-size: 18rem;
  }

  wa-number-input::part(stepper) {
    touch-action: manipulation;
  }

  ul {
    display: grid;
    grid-template-columns: fit-content(45%) minmax(0, 1fr) var(--ingredient-row-height);
    column-gap: var(--wa-space-s);
    list-style: none;
    padding: 0;
    margin: var(--wa-space-s) 0 0;
  }

  li {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: subgrid;
    align-items: center;
    border-bottom: 1px solid var(--wa-color-surface-border);
  }

  li > button {
    display: grid;
    grid-column: 1 / 3;
    grid-template-columns: subgrid;
    appearance: none;
    border: 0;
    box-sizing: border-box;
    min-block-size: var(--ingredient-row-height);
    align-self: stretch;
    align-items: center;
    padding: var(--wa-space-2xs) 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: start;
    cursor: pointer;
    overflow-wrap: anywhere;
  }

  li > button:hover {
    background: var(--wa-color-surface-raised);
  }

  li > wa-button {
    --wa-form-control-height: var(--ingredient-row-height);
  }

  .add {
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: end;
  }

  header h1 {
    margin: 0;
    font-size: 1rem;
    text-align: center;
    flex: 1;
  }
  header .actions {
    align-items: center;
    justify-content: space-between;
    flex-wrap: nowrap;
    padding: 0.65rem 0.5rem;
  }
  @media (max-width: 380px) {
    header h1 {
      position: absolute;
      clip-path: inset(50%);
    }
  }
  header {
    flex-shrink: 0;
    border-block-end: 1px solid var(--wa-color-surface-border);
    background-color: var(--wa-color-surface-default);
  }

  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: end;
    gap: var(--wa-space-s);
    padding-block: var(--wa-space-m);
  }
</style>
