<script lang="ts">
  import type { Snippet } from "svelte";

  import EmptyShoppingList from "../list/EmptyShoppingList.svelte";

  let { title, children }: { title: string; children: Snippet } = $props();
</script>

<section>
  <div>
    <EmptyShoppingList />
    <h1>{title}</h1>
    {@render children()}
  </div>
</section>

<style>
  section {
    display: flex;
    box-sizing: border-box;
    min-height: 100%;
    padding: var(--wa-space-l);
    background: linear-gradient(var(--accent-soft), transparent 60%);
  }

  div {
    display: flex;
    flex-direction: column;
    text-align: center;
    width: min(100%, 22rem);
    margin: auto;
    gap: var(--wa-space-m);
    overflow-wrap: anywhere;
  }

  h1 {
    margin: 0;
    font-size: clamp(1.5rem, 7vw, 1.875rem);
    letter-spacing: -0.04em;
  }

  div :global(p) {
    margin: 0;
    color: var(--wa-color-text-quiet);
    text-wrap: balance;
  }
</style>
