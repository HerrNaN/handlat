<script lang="ts">
  import "@awesome.me/webawesome/dist/components/button/button.js";
  import WaDialog from "@awesome.me/webawesome/dist/components/dialog/dialog.js";
  import WaDropdownItem from "@awesome.me/webawesome/dist/components/dropdown-item/dropdown-item.js";
  import "@awesome.me/webawesome/dist/components/dropdown/dropdown.js";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import "@awesome.me/webawesome/dist/components/option/option.js";
  import WaSelect from "@awesome.me/webawesome/dist/components/select/select.js";
  import type { WaSelectEvent } from "@awesome.me/webawesome/dist/events/select.js";
  import { createMutation } from "@tanstack/svelte-query";

  import { navigate } from "../../router";
  import { messages } from "../i18n";
  import { queryClient } from "../query";
  import { session } from "../user/session";
  import {
    deleteRecipe,
    type Recipe,
    type RecipeCollection,
    recipeKey,
    recipesKey,
    saveRecipeCopy,
    setRecipeReference,
    transferRecipe,
  } from "./api";

  type Action = "reference" | "copy" | "transfer" | "remove" | "delete";
  let {
    recipe,
    account,
    collections = [],
    current,
    onEdit,
    onDeleted,
  }: {
    recipe: Pick<Recipe, "id" | "name" | "ownerId"> & { editable?: boolean; referenced?: boolean };
    account: string;
    collections?: RecipeCollection[];
    current?: string;
    onEdit?: () => void;
    onDeleted?: () => Promise<unknown>;
  } = $props();

  const editable = $derived(recipe.editable || Boolean(recipe.ownerId));
  const owners = $derived(collections.filter((item) => item.kind === "household"));
  const transferTargets = $derived(owners.filter((item) => item.householdId !== recipe.ownerId));
  const collectionForHousehold = (householdId: string) =>
    owners.find((item) => item.householdId === householdId)?.id;
  const label = (item: RecipeCollection) =>
    item.kind === "household" ? $messages.collections.householdName(item.name) : item.name;
  let dialog = $state<WaDialog>();
  let closingAfterSave = false;
  let action = $state<Action>("delete");
  let owner = $state("");
  let destination = $state("");
  let copyId = "";
  const referenceTargets = $derived(
    collections.filter(
      (item) => item.id !== current && !(recipe.ownerId && item.householdId === recipe.ownerId),
    ),
  );
  const targets = $derived(
    action === "copy"
      ? collections.filter((item) => !(owner && item.householdId === owner))
      : referenceTargets,
  );
  const title = $derived(
    action === "delete" ? $messages.recipes.delete : $messages.collections[action],
  );

  const change = createMutation(() => ({
    mutationFn: async () => {
      switch (action) {
        case "delete":
          await deleteRecipe(recipe.id);
          break;
        case "remove":
          if (current) {
            await setRecipeReference(recipe.id, current, false);
          }
          break;
        case "reference":
          await setRecipeReference(recipe.id, destination, true);
          break;
        case "transfer":
          await transferRecipe(recipe.id, owner);
          break;
        case "copy":
          return saveRecipeCopy(copyId, recipe.id, owner, destination || undefined);
      }
    },
    onSuccess: async (copy) => {
      if (account !== $session?.id) {
        return;
      }
      if (dialog) {
        closingAfterSave = true;
        dialog.open = false;
      }
      await queryClient.invalidateQueries({ queryKey: recipesKey(account) });
      if (account !== $session?.id) {
        return;
      }
      if (action === "delete") {
        await onDeleted?.();
        queryClient.removeQueries({ queryKey: recipeKey(account, recipe.id), exact: true });
      } else if (copy) {
        queryClient.setQueryData(recipeKey(account, copy.id), copy);
        await navigate("/recipes/:recipeId", {
          params: { recipeId: copy.id },
          state: destination || collectionForHousehold(owner),
        });
      } else if (action === "transfer" || action === "reference") {
        if (action === "transfer") {
          await queryClient.invalidateQueries({ queryKey: recipeKey(account, recipe.id) });
        }
        await navigate("/recipes/collections/:recipeCollectionId", {
          params: {
            recipeCollectionId:
              action === "transfer" ? (collectionForHousehold(owner) ?? "") : destination,
          },
        });
      }
    },
  }));

  const selectAction = (event: WaSelectEvent) => {
    const value = (event.detail.item as WaDropdownItem).value;
    if (value === "edit") {
      onEdit?.();
      return;
    }
    if (!dialog || change.isPending) {
      return;
    }
    if (
      value !== "delete" &&
      value !== "remove" &&
      value !== "reference" &&
      value !== "copy" &&
      value !== "transfer"
    ) {
      return;
    }
    action = value;
    change.reset();
    owner =
      action === "transfer"
        ? transferTargets.length === 1
          ? (transferTargets[0].householdId ?? "")
          : ""
        : (owners.find((item) => item.isDefault)?.householdId ?? "");
    if (action === "copy") {
      copyId = crypto.randomUUID();
    }
    destination =
      action === "reference"
        ? (targets[0]?.id ?? "")
        : (targets.find((item) => item.id === current && item.kind === "collection")?.id ?? "");
    closingAfterSave = false;
    dialog.open = true;
  };
</script>

{#if editable || owners.length || referenceTargets.length || (recipe.referenced && current)}
  <wa-dropdown placement="bottom-end" onwa-select={selectAction}>
    <wa-button slot="trigger" appearance="plain" disabled={change.isPending}>
      <wa-icon name="ellipsis-vertical" label={$messages.recipes.actionsFor(recipe.name)}></wa-icon>
    </wa-button>
    {#if onEdit && editable}
      <wa-dropdown-item value="edit"
        ><wa-icon slot="icon" name="pen"></wa-icon>{$messages.recipes.edit}</wa-dropdown-item
      >
    {/if}
    {#if referenceTargets.length}
      <wa-dropdown-item value="reference"
        ><wa-icon slot="icon" name="link"></wa-icon>{$messages.collections
          .reference}</wa-dropdown-item
      >
    {/if}
    {#if owners.length}
      <wa-dropdown-item value="copy"
        ><wa-icon slot="icon" name="copy"></wa-icon>{$messages.collections.copy}</wa-dropdown-item
      >
    {/if}
    {#if recipe.ownerId && transferTargets.length}
      <wa-dropdown-item value="transfer"
        ><wa-icon slot="icon" name="house"></wa-icon>{$messages.collections
          .transfer}</wa-dropdown-item
      >
    {/if}
    {#if recipe.referenced && current}
      <wa-dropdown-item value="remove"
        ><wa-icon slot="icon" name="minus"></wa-icon>{$messages.collections
          .remove}</wa-dropdown-item
      >
    {/if}
    {#if editable}
      <wa-dropdown-item value="delete" variant="danger">
        <wa-icon slot="icon" name="trash-can" variant="solid"></wa-icon>
        {$messages.recipes.delete}
      </wa-dropdown-item>
    {/if}
  </wa-dropdown>
{/if}

<wa-dialog
  bind:this={dialog}
  label={action === "delete" ? $messages.recipes.confirmDelete : title}
  onwa-hide={(event: Event) => {
    if (change.isPending && !closingAfterSave) {
      event.preventDefault();
    }
  }}
>
  {#if action === "delete"}
    <p>{$messages.recipes.deleteDescription(recipe.name)}</p>
  {:else}
    <strong>{recipe.name}</strong>
    <p>{$messages.collections[`${action}Info`]}</p>
  {/if}
  {#if action === "copy" || action === "transfer"}
    <wa-select
      label={$messages.collections.household}
      hint={action === "copy" ? $messages.collections.copyOwnerHint : ""}
      value={owner}
      required
      disabled={change.isPending}
      onchange={(event: Event) => {
        const value = (event.currentTarget as WaSelect).value;
        if (typeof value === "string") {
          owner = value;
          if (collections.find((item) => item.id === destination)?.householdId === owner) {
            destination = "";
          }
        }
      }}
    >
      {#each action === "transfer" ? transferTargets : owners as item (item.householdId)}
        <wa-option value={item.householdId ?? ""}>{item.name}</wa-option>
      {/each}
    </wa-select>
  {/if}
  {#if action === "reference" || (action === "copy" && targets.length)}
    <wa-select
      label={action === "copy"
        ? $messages.collections.copyDestination
        : $messages.collections.destination}
      value={destination || "owner"}
      disabled={change.isPending}
      onchange={(event: Event) => {
        const value = (event.currentTarget as WaSelect).value;
        if (typeof value === "string") destination = value === "owner" ? "" : value;
      }}
    >
      {#if action === "copy"}<wa-option value="owner">{$messages.collections.ownerOnly}</wa-option
        >{/if}
      {#each targets as item (item.id)}
        <wa-option value={item.id}>{label(item)}</wa-option>
      {/each}
    </wa-select>
  {/if}
  {#if change.isError}<p role="alert">
      {action === "delete" ? $messages.recipes.deleteFailed : $messages.collections.saveFailed}
    </p>{/if}
  <wa-button slot="footer" data-dialog="close" disabled={change.isPending}
    >{$messages.common.cancel}</wa-button
  >
  <wa-button
    slot="footer"
    variant={action === "delete" || action === "remove" ? "danger" : "brand"}
    disabled={((action === "copy" || action === "transfer") && !owner) ||
      (action === "reference" && !destination)}
    loading={change.isPending}
    onclick={() => change.mutate()}>{title}</wa-button
  >
</wa-dialog>

<style>
  wa-select + wa-select {
    margin-top: var(--wa-space-s);
  }
</style>
