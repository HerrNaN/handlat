import type { ListSummary } from "./api";

export const nextListName = (base: string, lists: ListSummary[]) => {
  const names = new Set(lists.map((list) => list.name));
  let name = base;
  for (let suffix = 2; names.has(name); suffix++) {
    name = `${base} ${suffix}`;
  }
  return name;
};

// Shared and renamed lists can still have the same name. Keep the same numbering
// in the overview and the ingredient picker without changing the saved names.
export const listLabel = (list: ListSummary, lists: ListSummary[]) => {
  const matches = lists.filter(({ name }) => name === list.name);
  return matches.length > 1
    ? `${list.name} (${matches.findIndex(({ id }) => id === list.id) + 1})`
    : list.name;
};
