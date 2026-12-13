<script lang="ts">
  import { type Snippet } from "svelte";

  import InstallBanner from "./lib/components/InstallBanner.svelte";
  import { messages } from "./lib/i18n";
  import { navigateToDefaultList } from "./lib/list/navigation";

  import "@awesome.me/webawesome/dist/components/icon/icon.js";
  import "@awesome.me/webawesome/dist/components/tab-group/tab-group.js";
  import "@awesome.me/webawesome/dist/components/tab-panel/tab-panel.js";
  import "@awesome.me/webawesome/dist/components/tab/tab.js";
  import "@awesome.me/webawesome/dist/components/button/button.js";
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

  <nav hidden={!$session || route.pathname === "/connect" || route.pathname === "/login"}>
    <ul>
      <li>
        <wa-button
          id={recipesEnabled ? undefined : "recipes-nav"}
          onclick={recipesEnabled ? navigateFromRecipesTab : undefined}
          aria-current={route.pathname.startsWith("/recipes") ? "page" : undefined}
          appearance="plain"
        >
          <span>
            <wa-icon
              name="kitchen-set"
              label={recipesEnabled ? $messages.nav.recipes : $messages.nav.recipesInfo}
            ></wa-icon>
            <span aria-hidden="true">{$messages.nav.recipes}</span>
          </span>
        </wa-button>
        {#if !recipesEnabled}
          <wa-popover for="recipes-nav" placement="top-start">
            <strong>
              <wa-icon name="flask" aria-hidden="true"></wa-icon>
              {$messages.nav.recipesExperimental}
            </strong>
            <a href="/user">{$messages.nav.recipesEnableInProfile}</a>
          </wa-popover>
        {/if}
      </li>
      <li>
        <wa-button
          onclick={navigateToDefaultList}
          aria-current={route.pathname.startsWith("/lists") ? "page" : undefined}
          appearance="plain"
          disabled={!$session}
        >
          <span>
            <wa-icon name="list-check" aria-hidden="true"></wa-icon>
            {$messages.lists.title}
          </span>
        </wa-button>
      </li>
      <li>
        <wa-button
          onclick={() => navigate("/user")}
          aria-current={route.pathname.startsWith("/user") ? "page" : undefined}
          appearance="plain"
          disabled={!$session}
        >
          <span>
            <wa-icon name="user" aria-hidden="true"></wa-icon>
            {$messages.profile.title}
          </span>
        </wa-button>
      </li>
    </ul>
  </nav>
</main>

<style>
  :global(body) {
    margin: 0;
    -webkit-tap-highlight-color: transparent;
  }

  main {
    height: 100dvh;
    max-height: 100svh;
    display: flex;
    flex-direction: column;
  }

  .wrapper {
    flex: 1;
    overflow-y: auto;
  }

  nav {
    height: 4rem;

    wa-button > span {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      min-width: 5.25rem;
      min-height: 3rem;
      font-size: var(--wa-font-size-xs);
    }

    wa-button wa-icon {
      font-size: var(--wa-font-size-m);
    }

    #recipes-nav wa-icon {
      opacity: 0.5;
    }

    wa-popover {
      &::part(body) {
        padding: var(--wa-space-s) var(--wa-space-m);
      }

      strong {
        display: flex;
        align-items: center;
        gap: var(--wa-space-xs);
      }
    }

    wa-button {
      width: 100%;
      height: 100%;

      &::part(base) {
        width: 100%;
        height: 100%;
        padding-inline: 0;
        background-color: transparent;
      }
    }

    ul {
      width: 100%;
      height: 100%;
      padding: 0;
      margin: 0;
      list-style: none;
      display: flex;

      li {
        width: 100%;
        height: 100%;
        flex: 1;
        display: flex;
        justify-content: center;
        align-items: center;

        wa-button[aria-current] > span {
          color: var(--wa-color-brand-on-normal);
          border-radius: var(--wa-border-radius-l);
          background-color: var(--wa-color-brand-fill-normal);
        }
      }
    }
  }
</style>
