import type { Language } from "../i18n";
import { queryClient } from "../query";
import type { Recipe } from "./api";

// PoC only. The API still receives one flat, ordered list of ingredients.
export type RecipeDetails = {
  source: string;
  sections: { name: string; count: number; steps: string[] }[];
};

// Keep the preview for this session, including when moving between cookbooks.
// The query client is cleared at sign-out. Ignore stale boundaries after an external edit.
const previewKey = ["recipe-details-preview"] as const;
queryClient.setQueryDefaults(previewKey, { gcTime: Infinity });
const key = (account: string, recipe: Recipe) => [...previewKey, account, recipe.id] as const;
type Preview = { ingredients: string; details: RecipeDetails };

export const rememberDetails = (account: string, recipe: Recipe, details: RecipeDetails) =>
  queryClient.setQueryData<Preview>(key(account, recipe), {
    ingredients: JSON.stringify(recipe.ingredients),
    details,
  });

export const mockDetails = (
  account: string,
  recipe: Recipe | undefined,
  language: Language,
): RecipeDetails => {
  if (recipe) {
    const saved = queryClient.getQueryData<Preview>(key(account, recipe));
    if (saved?.ingredients === JSON.stringify(recipe.ingredients)) return saved.details;
  }
  const count = recipe?.ingredients.length ?? 0;
  if (count < 4 || !import.meta.env.DEV)
    return { source: "", sections: [{ name: "", count, steps: [] }] };

  // Let developers try the section switcher on existing recipes without inventing shopping rows.
  const sv = language === "sv";
  const first = Math.ceil(count * 0.6);
  return {
    source: sv ? "Exempelkokboken, s. 42" : "Example cookbook, p. 42",
    sections: [
      {
        name: sv ? "Förberedelser" : "Preparation",
        count: first,
        steps: [sv ? "Förbered ingredienserna." : "Prepare the ingredients."],
      },
      {
        name: sv ? "Servering" : "Serving",
        count: count - first,
        steps: [sv ? "Lägg upp och servera." : "Plate and serve."],
      },
    ],
  };
};

export const groupIngredients = <T>(details: RecipeDetails, ingredients: T[]) => {
  let start = 0;
  return details.sections.map(({ name, count, steps }) => {
    const rows = ingredients.slice(start, start + count);
    start += count;
    return { name, steps: [...steps], rows };
  });
};
