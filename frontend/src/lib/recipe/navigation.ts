import { get } from "svelte/store";

import { navigate, route } from "../../router";
import { queryClient } from "../query";
import { session } from "../user/session";
import { cookbooksQuery } from "./api";

export const navigateFromRecipesTab = async () => {
  const account = get(session)?.id;
  const pathname = route.pathname;
  if (!account) {
    return;
  }

  const cookbooks = await queryClient.fetchQuery(cookbooksQuery(account)).catch(() => []);
  if (account !== get(session)?.id || pathname !== route.pathname) {
    return;
  }

  if (cookbooks.length === 1) {
    return navigate("/recipes/cookbooks/:cookbookId", {
      params: { cookbookId: cookbooks[0].id },
    });
  }
  return navigate("/recipes");
};
