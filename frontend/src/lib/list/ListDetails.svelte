<script lang="ts">
  import "@awesome.me/webawesome/dist/components/badge/badge.js";
  import { messages } from "../i18n";
  import type { ListSummary } from "./api";

  let { list, multiple }: { list: ListSummary; multiple: boolean } = $props();
</script>

<span>
  <span class="count">{list.uncheckedItemCount}</span>
  {$messages.lists.remaining}
  {#if multiple && list.isDefault}
    <wa-badge variant="brand" appearance="filled" pill>{$messages.lists.defaultBadge}</wa-badge>
  {/if}
  {#if list.memberCount > 1}
    <wa-badge variant="neutral" appearance="filled" pill>{$messages.lists.shared}</wa-badge>
  {/if}
</span>

<style>
  span:not(.count) {
    display: inline-flex;
    align-items: center;
    gap: var(--wa-space-2xs);
    flex-wrap: wrap;
    min-height: 1.375rem;
    font-size: var(--wa-font-size-s);
    color: var(--list-detail-color, var(--wa-color-text-quiet));
  }
  wa-badge {
    margin-inline-start: var(--wa-space-2xs);
  }
</style>
