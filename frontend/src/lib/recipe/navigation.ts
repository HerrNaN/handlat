import { get } from "svelte/store";

import { navigate, route } from "../../router";
import { queryClient } from "../query";
import { session } from "../user/session";
import { recipeCollectionsQuery } from "./api";

export const navigateFromRecipesTab = async () => {
  const account = get(session)?.id;
  const pathname = route.pathname;
  if (!account) {
    return;
  }

  const collections = await queryClient.fetchQuery(recipeCollectionsQuery(account)).catch(() => []);
  if (account !== get(session)?.id || pathname !== route.pathname) {
    return;
  }

  if (collections.length === 1 && collections[0].kind === "household") {
    return navigate("/recipes/collections/:recipeCollectionId", {
      params: { recipeCollectionId: collections[0].id },
    });
  }
  return navigate("/recipes");
};
