<script lang="ts">
  import { type Snippet } from "svelte";

  import { appName } from "./lib/brand";
  import InstallBanner from "./lib/components/InstallBanner.svelte";
  import { messages } from "./lib/i18n";
  import { navigateToDefaultList } from "./lib/list/navigation";

  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import "@awesome.me/webawesome/dist/components/popover/popover.js";

  import { navigateFromRecipesTab } from "./lib/recipe/navigation";
  import { session } from "./lib/user/session";
  import { navigate, route } from "./router";

  let { children }: { children?: Snippet } = $props();
  const recipesEnabled = $derived($session?.recipesEnabled === true);

  $effect(() => {
    if (
      $session === null &&
      route.pathname !== "/login" &&
      route.pathname !== "/connect" &&
      !route.pathname.startsWith("/invitations/") &&
      !route.pathname.startsWith("/cookbook-invitations/")
    ) {
      void navigate("/login", { replace: true });
    }
  });
</script>

<main>
  {#if route.pathname !== "/connect"}
    <InstallBanner />
  {/if}
  <div class="wrapper">
    {#if children}
      {@render children()}
    {/if}
  </div>

  {#if $session && route.pathname !== "/connect" && route.pathname !== "/login"}
    <nav>
      <strong><img src="/favicon.svg" alt="" width="34" height="34" />{appName}</strong>
      <button
        onclick={navigateToDefaultList}
        aria-current={route.pathname.startsWith("/lists") ? "page" : undefined}
      >
        <wa-icon name="list-check" aria-hidden="true"></wa-icon>
        {$messages.lists.title}
      </button>
      {#if recipesEnabled}
        <button
          onclick={navigateFromRecipesTab}
          aria-current={route.pathname.startsWith("/recipes") ? "page" : undefined}
        >
          <wa-icon name="book-open" aria-hidden="true"></wa-icon>
          {$messages.nav.recipes}
        </button>
      {:else}
        <button id="recipes-nav" aria-label={$messages.nav.recipesInfo}>
          <wa-icon name="book-open" aria-hidden="true"></wa-icon>
          {$messages.nav.recipes}
        </button>
        <wa-popover for="recipes-nav" placement="top">
          <strong
            ><wa-icon name="flask" aria-hidden="true"></wa-icon>{$messages.nav
              .recipesExperimental}</strong
          >
          <a href="/user">{$messages.nav.recipesEnableInProfile}</a>
        </wa-popover>
      {/if}
      <button
        onclick={() => navigate("/user")}
        aria-current={route.pathname === "/user" ? "page" : undefined}
      >
        <wa-icon name="user" aria-hidden="true"></wa-icon>
        {$messages.profile.title}
      </button>
    </nav>
  {/if}
</main>

<style>
  :global(body) {
    margin: 0;
    -webkit-tap-highlight-color: transparent;
  }

  main {
    box-sizing: border-box;
    height: 100dvh;
    max-height: 100svh;
    max-width: var(--content-width);
    margin-inline: auto;
    display: flex;
    flex-direction: column;
  }

  .wrapper {
    flex: 1;
    overflow-y: auto;
    background: var(--wa-color-surface-default);
  }

  nav {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--wa-space-xs);
    padding: var(--wa-space-xs) var(--wa-space-s);
    padding-bottom: max(var(--wa-space-xs), env(safe-area-inset-bottom));
    background: var(--wa-color-surface-default);
    border-top: 1px solid var(--wa-color-surface-border);
  }

  nav > strong {
    display: none;
    margin-right: auto;
    letter-spacing: -0.04em;
    font-size: 1.375rem;
  }

  strong {
    display: flex;
    align-items: center;
    gap: var(--wa-space-xs);
  }

  button {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: var(--wa-space-2xs);
    border: 0;
    border-radius: 1rem;
    background: transparent;
    color: var(--wa-color-text-quiet);
    font: inherit;
    font-weight: 600;
    font-size: 0.8125rem;
    min-height: 3.25rem;
    cursor: pointer;
  }

  button wa-icon {
    font-size: 1.125rem;
  }

  button:hover,
  button[aria-current] {
    background: var(--accent-soft);
    color: var(--accent);
  }

  @media (min-width: 46rem) {
    main {
      padding-bottom: var(--wa-space-l);
    }

    .wrapper {
      border-radius: 1.25rem;
      border: 1px solid var(--wa-color-surface-border);
      box-shadow: 0 6px 24px rgb(21 38 88 / 5%);
    }

    nav {
      order: -1;
      padding: var(--wa-space-m) 0;
      background: transparent;
      border: 0;
    }

    nav > strong {
      display: flex;
    }

    button {
      flex: none;
      flex-direction: row;
      min-height: 2.75rem;
      padding-inline: var(--wa-space-m);
      gap: var(--wa-space-xs);
      font-size: 0.9375rem;
    }
  }
</style>
