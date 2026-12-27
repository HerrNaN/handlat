import z from "zod";

import { readApiError } from "../api";
import { AmountSchema, UnitSchema } from "../list/quantity";
import { clearSession } from "../user/session";

const summarySchema = z.object({ id: z.string(), name: z.string() });
const recipeCollectionSchema = summarySchema.extend({
  householdId: z.string().optional(),
  shared: z.boolean(),
  kind: z.enum(["household", "collection"]),
  isDefault: z.boolean(),
});
const recipeCollectionContentsSchema = recipeCollectionSchema
  .pick({ id: true, name: true })
  .extend({
    recipes: z.array(
      summarySchema.extend({
        ownerId: z.string().optional(),
        editable: z.boolean().optional(),
        referenced: z.boolean().optional(),
      }),
    ),
  });
const recipeCollectionInvitationSchema = z.object({
  name: z.string(),
  household: z.boolean(),
});
const invitationTokenSchema = z.object({ token: z.string() });
const recipeCollectionIDSchema = recipeCollectionSchema.pick({ id: true });
const recipeSchema = summarySchema.extend({
  ownerId: z.string().optional(),
  source: z.string().optional(),
  portions: z.number().int().positive(),
  ingredients: z.array(
    z.object({ name: z.string(), amount: AmountSchema.optional(), unit: UnitSchema.optional() }),
  ),
});

export type RecipeCollection = z.infer<typeof recipeCollectionSchema>;
export type Recipe = z.infer<typeof recipeSchema>;
export type RecipeDraft = Omit<Recipe, "id" | "ownerId">;

const url = "/api/recipes";
const recipeCollectionsURL = "/api/recipe-collections";
const recipeCollectionURL = (id: string) => `${recipeCollectionsURL}/${encodeURIComponent(id)}`;
const invitationURL = (token: string) =>
  `/api/invitations/recipe-collections/${encodeURIComponent(token)}`;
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

export const recipesKey = (account?: string) => ["recipes", account, "collections"] as const;
export const recipeKey = (account: string | undefined, id: string) =>
  ["recipes", account, "detail", id] as const;

export const recipeCollectionsQuery = (account?: string) => ({
  queryKey: [...recipesKey(account), "overview"],
  queryFn: async ({ signal }: { signal: AbortSignal }) =>
    z.array(recipeCollectionSchema).parse(await request(recipeCollectionsURL, { signal })),
  enabled: Boolean(account),
});
export const recipeCollectionQuery = (account?: string, id?: string) => ({
  queryKey: [...recipesKey(account), id],
  queryFn: async ({ signal }: { signal: AbortSignal }) =>
    recipeCollectionContentsSchema.parse(await request(recipeCollectionURL(id ?? ""), { signal })),
  enabled: Boolean(account && id),
});

export const createRecipeCollection = async (name: string, household: boolean) =>
  recipeCollectionIDSchema.parse(
    await request(recipeCollectionsURL, { method: "POST", ...json({ name, household }) }),
  );
export const renameHousehold = (id: string, name: string) =>
  request(`${recipeCollectionURL(id)}/name`, { method: "PUT", ...json({ name }) });
export const setDefaultOwner = (id: string) =>
  request(`${recipeCollectionURL(id)}/default`, { method: "PUT" });
export const leaveRecipeCollection = (id: string) =>
  request(`${recipeCollectionURL(id)}/membership`, { method: "DELETE" });
export const deleteRecipeCollection = (id: string) =>
  request(recipeCollectionURL(id), { method: "DELETE" });
export const createRecipeCollectionInvitation = async (id: string) =>
  invitationTokenSchema.parse(
    await request(`${recipeCollectionURL(id)}/invitations`, { method: "POST" }),
  );
export const getRecipeCollectionInvitation = async (token: string, signal?: AbortSignal) =>
  recipeCollectionInvitationSchema.parse(await request(invitationURL(token), { signal }));
export const acceptRecipeCollectionInvitation = async (token: string) =>
  recipeCollectionIDSchema.parse(
    await request(`${invitationURL(token)}/accept`, { method: "POST" }),
  );

export const getRecipe = async (id: string, signal?: AbortSignal) =>
  recipeSchema.parse(await request(recipeURL(id), { signal }));
export const enableRecipes = () => request(`${url}/enable`, { method: "POST" });

export const saveRecipe = async (
  id: string,
  draft: RecipeDraft,
  create: boolean,
  recipeCollectionId?: string,
  ownerId?: string,
) =>
  recipeSchema.parse(
    await request(create ? url : recipeURL(id), {
      method: create ? "POST" : "PUT",
      ...json(create ? { id, recipeCollectionId, ownerId, ...draft } : draft),
    }),
  );

export const deleteRecipe = (id: string) => request(recipeURL(id), { method: "DELETE" });

export const saveRecipeCopy = async (
  id: string,
  copyFrom: string,
  ownerId: string,
  recipeCollectionId?: string,
) =>
  recipeSchema.parse(
    await request(url, { method: "POST", ...json({ id, copyFrom, ownerId, recipeCollectionId }) }),
  );

export const setRecipeReference = (id: string, collectionId: string, saved: boolean) =>
  request(`${recipeCollectionURL(collectionId)}/references/${encodeURIComponent(id)}`, {
    method: saved ? "PUT" : "DELETE",
  });

export const transferRecipe = (id: string, ownerId: string) =>
  request(`${recipeURL(id)}/owner/${encodeURIComponent(ownerId)}`, { method: "PUT" });
