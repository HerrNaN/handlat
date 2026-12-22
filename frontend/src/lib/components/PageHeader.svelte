<script lang="ts">
  import type { Snippet } from "svelte";

  let {
    title,
    multiline = false,
    leading,
    actions,
    titleContent,
  }: {
    title: string;
    multiline?: boolean;
    leading?: Snippet;
    actions?: Snippet;
    titleContent?: Snippet;
  } = $props();
</script>

<header>
  {#if leading}
    <div class="leading">{@render leading()}</div>
  {/if}
  <h1 class:multiline title={title || undefined}>
    {#if titleContent}
      {@render titleContent()}
    {:else}
      {title}
    {/if}
  </h1>
  {#if actions}
    <div>{@render actions()}</div>
  {/if}
</header>

<style>
  header {
    box-sizing: border-box;
    block-size: 4rem;
    flex-shrink: 0;
    z-index: 1;
    position: sticky;
    top: 0;
    display: flex;
    align-items: center;
    gap: var(--wa-space-xs);
    padding-inline: var(--wa-space-l);
    background-color: var(--wa-color-surface-default);
    border-block-end: 1px solid var(--wa-color-surface-border);
  }

  h1 {
    flex: 1;
    min-width: 0;
    margin: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--wa-font-size-xl);
    font-weight: var(--wa-font-weight-normal);
    color: var(--wa-color-text-normal);
  }

  h1.multiline {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    white-space: normal;
    overflow-wrap: anywhere;
    line-height: 1.25;
    font-weight: 600;
    font-size: 1.2rem;
  }

  div {
    flex-shrink: 0;
    display: flex;
    align-items: center;
  }

  .leading {
    margin-inline-start: calc(-1 * var(--wa-space-s));
  }
</style>
