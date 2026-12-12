<script lang="ts">
  import type { Snippet } from "svelte";
  import "@awesome.me/webawesome/dist/components/icon/icon.js";

  let {
    href,
    icon,
    name,
    details,
    children,
  }: {
    href: string;
    icon: string;
    name: string;
    details?: Snippet;
    children: Snippet;
  } = $props();
</script>

<li>
  <a {href}>
    <wa-icon name={icon} aria-hidden="true"></wa-icon>
    <span>
      <strong>{name}</strong>
      {@render details?.()}
    </span>
  </a>
  {@render children()}
</li>

<style>
  li {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--wa-color-surface-border);
  }

  a {
    flex: 1;
    display: flex;
    align-items: center;
    min-width: 0;
    min-height: 3.25rem;
    padding-block: var(--wa-space-s);
    color: inherit;
    text-decoration: none;
    gap: var(--wa-space-s);
  }

  a:hover {
    color: var(--accent);
  }

  wa-icon {
    flex: none;
    padding: var(--wa-space-s);
    border-radius: var(--wa-border-radius-m);
    font-size: 1.125rem;
    background: var(--accent-soft);
    color: var(--accent);
  }

  span {
    display: flex;
    align-items: center;
    flex: 1;
    gap: var(--wa-space-xs);
    min-width: 0;
  }

  strong {
    flex: 1;
    overflow-wrap: anywhere;
  }

  @media (max-width: 30rem) {
    span {
      flex-wrap: wrap;
    }

    strong {
      flex-basis: 100%;
    }
  }
</style>
