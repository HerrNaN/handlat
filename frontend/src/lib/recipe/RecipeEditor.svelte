<script lang="ts">
  import WaButton from "@awesome.me/webawesome/dist/components/button/button.js";
  import WaDialog from "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import WaInput from "@awesome.me/webawesome/dist/components/input/input.js";
  import WaNumberInput from "@awesome.me/webawesome/dist/components/number-input/number-input.js";
  import WaSelect from "@awesome.me/webawesome/dist/components/select/select.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import "@awesome.me/webawesome/dist/components/option/option.js";
  import { createMutation } from "@tanstack/svelte-query";
  import { tick, untrack } from "svelte";

  import "@awesome.me/webawesome/dist/styles/utilities/visually-hidden.css";

  import { ApiError } from "../api";
  import PageHeader from "../components/PageHeader.svelte";
  import { language, messages } from "../i18n";
  import { formatQuantity, parseItemInput } from "../list/quantity";
  import { saveRecipe, type Recipe, type RecipeDraft, type RecipeCollection } from "./api";
  import EditIngredient from "./EditIngredient.svelte";
  import { formatIngredientName } from "./ingredientName";
  import { parsePortions } from "./scale";

  const maxIngredients = 100;
  type Ingredient = RecipeDraft["ingredients"][number];
  let nextKey = 0;

  let {
    recipe,
    collection,
    owners = [],
    onSave,
    onCancel,
  }: {
    recipe?: Recipe;
    collection?: RecipeCollection;
    owners?: RecipeCollection[];
    onSave: (value: Recipe) => void;
    onCancel: () => void;
  } = $props();

  // The draft is seeded once so background refetches cannot overwrite unsaved edits.
  const initial = untrack(() => recipe);
  let ownerId = $state(
    untrack(() =>
      owners.length === 1
        ? owners[0].householdId
        : owners.find((item) => item.isDefault)?.householdId,
    ),
  );
  const id = initial?.id ?? crypto.randomUUID();
  let rows = $state(
    initial?.ingredients.map((ingredient) => ({ key: nextKey++, ingredient })) ?? [],
  );
  let sourceInput = $state<WaInput>();
  let sourceVisible = $state(Boolean(initial?.source));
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
    mutationFn: (draft: RecipeDraft) => saveRecipe(id, draft, !initial, collection?.id, ownerId),
    onSuccess: onSave,
  }));

  const appendIngredient = () => {
    if (!ingredientInput) {
      return true;
    }
    const input = ingredientInput.value?.trim();
    if (!input) {
      return true;
    }
    if (rows.length >= maxIngredients) {
      ingredientError = "tooManyIngredients";
      return false;
    }
    const { text, amount, unit } = parseItemInput(input);
    if ([...text].length > 200) {
      ingredientError = "invalidIngredientName";
      return false;
    }
    rows.push({ key: nextKey++, ingredient: { name: text, amount, unit } });
    ingredientInput.value = "";
    ingredientError = undefined;
    invalid = false;
    return true;
  };

  const addIngredient = () => {
    if (save.isPending) {
      return;
    }
    appendIngredient();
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
    if (!appendIngredient()) {
      ingredientInput?.focus();
      return;
    }
    invalid = !name || portions === undefined || rows.length === 0;
    if (name && portions !== undefined && rows.length) {
      const source = sourceInput?.value?.trim() ?? "";
      save.mutate({
        name,
        portions,
        source: source === (initial?.source ?? "") ? undefined : source,
        ingredients: rows.map(({ ingredient }) => ingredient),
      });
    }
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

    rows = rows.filter(({ key }) => key !== ingredientKey);
    ingredientError = undefined;
    focusTarget?.focus();
  };
  const addSource = async () => {
    sourceVisible = true;
    await tick();
    sourceInput?.focus();
  };
</script>

<form onsubmit={submit}>
  <PageHeader title={initial ? $messages.recipes.edit : $messages.recipes.newRecipe} multiline>
    {#snippet leading()}
      <wa-button appearance="plain" onclick={onCancel} disabled={save.isPending}>
        <wa-icon name="xmark" library="system" label={$messages.common.cancel}></wa-icon>
      </wa-button>
    {/snippet}
    {#snippet actions()}
      <wa-button
        variant="brand"
        type="submit"
        disabled={!initial && !ownerId}
        loading={save.isPending}
      >
        {$messages.recipes.save}
      </wa-button>
    {/snippet}
  </PageHeader>
  <div class="fields">
    <fieldset disabled={save.isPending}>
      <div class="details">
        <wa-input
          bind:this={nameInput}
          value={initial?.name ?? ""}
          label={$messages.recipes.name}
          maxlength={200}
          required
        ></wa-input>
        {#if !initial && owners.length > 1}
          <wa-select
            label={$messages.collections.household}
            hint={$messages.collections.ownerHint}
            value={ownerId ?? ""}
            required
            disabled={save.isPending}
            onchange={(event: Event) => {
              const value = (event.currentTarget as WaSelect).value;
              if (typeof value === "string") {
                ownerId = value;
              }
            }}
          >
            {#each owners as owner (owner.householdId)}
              <wa-option value={owner.householdId ?? ""}>{owner.name}</wa-option>
            {/each}
          </wa-select>
        {:else if !initial && owners.length === 1 && (owners[0].shared || collection?.kind === "collection")}
          <p>{$messages.collections.householdEditors(owners[0].name)}</p>
        {/if}
        {#if collection?.kind === "collection"}
          <p>{$messages.collections.alsoInCollection(collection.name)}</p>
        {/if}
        {#if sourceVisible}
          <wa-input
            bind:this={sourceInput}
            value={initial?.source ?? ""}
            label={$messages.recipes.source}
            placeholder={$messages.recipes.sourceHint}
          ></wa-input>
        {:else}
          <wa-button
            appearance="plain"
            variant="brand"
            size="small"
            onclick={addSource}
            class="add-source"
          >
            <wa-icon slot="start" name="plus" aria-hidden="true"></wa-icon>
            {$messages.recipes.addSource}
          </wa-button>
        {/if}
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
      </div>
      <h2>{$messages.recipes.ingredients}</h2>
      <div class="add">
        <wa-input
          bind:this={ingredientInput}
          enterkeyhint="go"
          placeholder={$messages.items.example}
          oninput={() => (ingredientError = undefined)}
          onkeydown={onIngredientKeydown}
        >
          <span slot="label" class="wa-visually-hidden-force">{$messages.recipes.ingredient}</span>
        </wa-input>
        <wa-button variant="brand" bind:this={addIngredientButton} onclick={addIngredient}>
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
                  label={$messages.recipes.removeIngredient(formatIngredientName(ingredient.name))}
                ></wa-icon>
              </wa-button>
            </li>
          {/each}
        </ul>
      {/if}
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

<style>
  form {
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

  fieldset {
    box-sizing: border-box;
    max-inline-size: 40rem;
    margin: 0 auto;
    padding: var(--wa-space-l);
    border: 0;
    min-inline-size: 0;
  }

  .details,
  .add {
    display: grid;
    gap: var(--wa-space-s);
  }

  .details p {
    margin: 0;
    font-size: var(--wa-font-size-s);
    color: var(--wa-color-text-quiet);
    overflow-wrap: anywhere;
  }

  wa-number-input {
    max-inline-size: 18rem;
  }

  wa-number-input::part(stepper) {
    touch-action: manipulation;
  }

  .add-source {
    justify-self: start;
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

  h2 {
    font-size: var(--wa-font-size-l);
    margin-block: var(--wa-space-l) var(--wa-space-s);
  }
</style>
