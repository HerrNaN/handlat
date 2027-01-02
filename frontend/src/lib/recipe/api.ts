import z from "zod";

import { readApiError } from "../api";
import { AmountSchema, UnitSchema } from "../list/quantity";
import { clearSession } from "../user/session";

const summarySchema = z.object({ id: z.string(), name: z.string() });
const cookbookSchema = summarySchema.extend({
  name: z.string().nullable(),
  shared: z.boolean(),
});
const cookbookContentsSchema = cookbookSchema.pick({ id: true, name: true }).extend({
  recipes: z.array(summarySchema),
});
const cookbookInvitationSchema = z.object({ name: z.string().nullable() });
const invitationTokenSchema = z.object({ token: z.string() });
const cookbookIDSchema = cookbookSchema.pick({ id: true });
const stepSchema = z.object({ id: z.string(), text: z.string() });
const recipeSchema = summarySchema.extend({
  cookbookId: z.string(),
  source: z.string().optional(),
  portions: z.number().int().positive(),
  ingredients: z.array(
    z.object({ name: z.string(), amount: AmountSchema.optional(), unit: UnitSchema.optional() }),
  ),
  steps: z.array(stepSchema).default([]),
});

export type Recipe = z.infer<typeof recipeSchema>;
export type RecipeStep = z.infer<typeof stepSchema>;
export type RecipeDraft = Omit<Recipe, "id" | "cookbookId" | "steps"> & { steps?: RecipeStep[] };

const url = "/api/recipes";
const cookbooksURL = "/api/cookbooks";
const cookbookURL = (id: string) => `${cookbooksURL}/${encodeURIComponent(id)}`;
const invitationURL = (token: string) => `/api/invitations/cookbooks/${encodeURIComponent(token)}`;
const recipeURL = (id: string) => `${url}/${encodeURIComponent(id)}`;
const json = (body: unknown) => ({
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});

const request = async (path: string, init?: RequestInit) => {
  const response = await fetch(path, { cache: "no-store", ...init });
  if (!response.ok) {
    if (response.status === 401) {
      clearSession();
    }
    throw await readApiError(response);
  }
  return response.status === 204 ? undefined : response.json();
};

export const recipesKey = (account?: string) => ["recipes", account, "cookbooks"] as const;
export const recipeKey = (account: string | undefined, id: string) =>
  ["recipes", account, "detail", id] as const;

export const cookbooksQuery = (account?: string) => ({
  queryKey: [...recipesKey(account), "overview"],
  queryFn: async ({ signal }: { signal: AbortSignal }) =>
    z.array(cookbookSchema).parse(await request(cookbooksURL, { signal })),
  enabled: Boolean(account),
});
export const cookbookQuery = (account?: string, id?: string) => ({
  queryKey: [...recipesKey(account), id],
  queryFn: async ({ signal }: { signal: AbortSignal }) =>
    cookbookContentsSchema.parse(await request(cookbookURL(id ?? ""), { signal })),
  enabled: Boolean(account && id),
});

export const createCookbook = async (name: string) =>
  cookbookIDSchema.parse(await request(cookbooksURL, { method: "POST", ...json({ name }) }));
export const leaveCookbook = (id: string) => request(cookbookURL(id), { method: "DELETE" });
export const createCookbookInvitation = async (id: string) =>
  invitationTokenSchema.parse(await request(`${cookbookURL(id)}/invitations`, { method: "POST" }));
export const getCookbookInvitation = async (token: string, signal?: AbortSignal) =>
  cookbookInvitationSchema.parse(await request(invitationURL(token), { signal }));
export const acceptCookbookInvitation = async (token: string) =>
  cookbookIDSchema.parse(await request(`${invitationURL(token)}/accept`, { method: "POST" }));

export const getRecipe = async (id: string, signal?: AbortSignal) =>
  recipeSchema.parse(await request(recipeURL(id), { signal }));
export const enableRecipes = () => request(`${url}/enable`, { method: "POST" });

export const saveRecipe = async (
  id: string,
  draft: RecipeDraft,
  create: boolean,
  cookbookId?: string,
) =>
  recipeSchema.parse(
    await request(create ? url : recipeURL(id), {
      method: create ? "POST" : "PUT",
      ...json(create ? { id, cookbookId, ...draft } : draft),
    }),
  );

export const deleteRecipe = (id: string) => request(recipeURL(id), { method: "DELETE" });
