-- name: RecipesEnabled :one
SELECT recipes_enabled FROM users WHERE id = @user_id;

-- name: EnableRecipes :execrows
UPDATE users SET recipes_enabled = 1 WHERE id = @user_id AND recipes_enabled = 0;

-- name: InsertRecipeCollection :one
INSERT INTO recipe_collections (name) VALUES (@name) RETURNING id;

-- name: InsertHousehold :exec
INSERT INTO households (id) VALUES (@id);

-- name: AddRecipeCollectionMember :exec
INSERT INTO recipe_collection_members (recipe_collection_id, user_id) VALUES (@recipe_collection_id, @user_id)
ON CONFLICT DO NOTHING;

-- name: RecipeCollections :many
SELECT c.id, c.name, CAST(CASE WHEN h.id IS NULL THEN 'collection' ELSE 'household' END AS TEXT) AS kind,
    CAST(EXISTS(SELECT 1 FROM recipe_collection_members other
        WHERE other.recipe_collection_id = c.id AND other.user_id <> m.user_id) AS INTEGER) AS shared,
    CAST(d.household_id IS NOT NULL AS INTEGER) AS is_default
FROM recipe_collection_members m JOIN recipe_collections c ON c.id = m.recipe_collection_id
LEFT JOIN households h ON h.id = c.id
LEFT JOIN household_defaults d ON d.user_id = m.user_id AND d.household_id = c.id
WHERE m.user_id = @user_id ORDER BY h.id IS NULL, c.id;

-- name: GetRecipeCollection :one
SELECT c.id, c.name FROM recipe_collections c
JOIN recipe_collection_members m ON m.recipe_collection_id = c.id
WHERE c.id = @id AND m.user_id = @user_id;

-- name: ResolveHousehold :one
SELECT m.household_id, CAST(m.shared AS INTEGER) AS shared
FROM household_members m
LEFT JOIN household_defaults d ON d.user_id = m.user_id
WHERE m.user_id = @user_id AND m.household_id = coalesce(nullif(CAST(@requested AS INTEGER), 0), d.household_id);

-- name: DefaultSoleHousehold :exec
INSERT OR IGNORE INTO household_defaults (user_id, household_id)
SELECT m.user_id, min(m.household_id) FROM household_members m
WHERE m.user_id = @user_id GROUP BY m.user_id HAVING count(*) = 1;

-- name: SetDefaultHousehold :exec
INSERT INTO household_defaults (user_id, household_id) VALUES (@user_id, @household_id)
ON CONFLICT(user_id) DO UPDATE SET household_id = excluded.household_id;

-- name: RemoveRecipeCollectionMember :execrows
DELETE FROM recipe_collection_members WHERE recipe_collection_id = @recipe_collection_id AND recipe_collection_members.user_id = @user_id;

-- name: CollectionAfterDeparture :one
SELECT CAST(EXISTS (SELECT 1 FROM recipe_collection_members WHERE recipe_collection_id = @id) AS INTEGER) AS has_members,
       CAST(EXISTS (SELECT 1 FROM recipes WHERE household_id = @id) AS INTEGER) AS owns_recipes;

-- name: DeleteEmptyRecipeCollection :exec
DELETE FROM recipe_collections WHERE id = @id
AND NOT EXISTS (SELECT 1 FROM recipe_collection_members WHERE recipe_collection_id = @id);

-- name: AddReference :exec
INSERT INTO recipe_collection_references (recipe_collection_id, recipe_id) VALUES (@recipe_collection_id, @recipe_id)
ON CONFLICT DO NOTHING;

-- name: ListRecipes :many
SELECT r.id, r.name, r.household_id, CAST(r.household_id <> @recipe_collection_id AS INTEGER) AS referenced,
    CAST(EXISTS(SELECT 1 FROM recipe_collection_members m
        WHERE m.recipe_collection_id = r.household_id AND m.user_id = @user_id) AS INTEGER) AS editable
FROM recipes r WHERE r.household_id = @recipe_collection_id OR r.id IN (
    SELECT recipe_id FROM recipe_collection_references WHERE recipe_collection_id = @recipe_collection_id
)
ORDER BY r.name COLLATE NOCASE, r.id;

-- name: ListAccessibleRecipes :many
SELECT r.id, r.name FROM recipes r
WHERE r.household_id IN (
    SELECT m.household_id FROM household_members m WHERE m.user_id = @user_id
) OR r.id IN (
    SELECT ref.recipe_id FROM recipe_collection_references ref
    JOIN recipe_collection_members m USING (recipe_collection_id) WHERE m.user_id = @user_id
)
ORDER BY r.name COLLATE NOCASE, r.id;

-- name: GetRecipe :many
SELECT r.id, r.household_id, r.name, r.portions, r.source, i.name AS ingredient_name, i.amount, i.unit,
    CAST(EXISTS(SELECT 1 FROM recipe_collection_members m
        WHERE m.recipe_collection_id = r.household_id AND m.user_id = @user_id) AS INTEGER) AS editable
FROM recipes r
LEFT JOIN recipe_ingredients i ON i.recipe_id = r.id
WHERE r.id = @id
ORDER BY i.position;

-- name: CreateRecipe :execrows
INSERT INTO recipes (id, household_id, name, portions, source)
VALUES (@id, @household_id, @name, @portions, sqlc.narg(source))
ON CONFLICT (id) DO NOTHING;

-- name: UpdateRecipe :execrows
UPDATE recipes SET name = @name, portions = @portions,
    source = NULLIF(COALESCE(sqlc.narg(source), source), '')
WHERE recipes.id = @id AND household_id IN (
    SELECT m.household_id FROM household_members m
    WHERE m.user_id = @user_id
);

-- name: AddRecipeIngredient :exec
INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
VALUES (@recipe_id, @position, @name, @amount, @unit);

-- name: ClearRecipeIngredients :exec
DELETE FROM recipe_ingredients WHERE recipe_id = @recipe_id;

-- name: DeleteRecipe :execrows
DELETE FROM recipes WHERE recipes.id = @id AND household_id IN (
    SELECT m.household_id FROM household_members m
    WHERE m.user_id = @user_id
);

-- name: CreateRecipeCollectionInvitation :execrows
INSERT INTO recipe_collection_invitations (token_hash, recipe_collection_id, expires_at)
SELECT @token_hash, m.recipe_collection_id, @expires_at FROM recipe_collection_members m
WHERE m.recipe_collection_id = @recipe_collection_id AND m.user_id = @user_id;

-- name: PurgeRecipeCollectionInvitations :exec
DELETE FROM recipe_collection_invitations WHERE expires_at <= @now;

-- name: GetRecipeCollectionInvitation :one
SELECT c.name, CAST(h.id IS NOT NULL AS INTEGER) AS household FROM recipe_collection_invitations i
JOIN recipe_collections c ON c.id = i.recipe_collection_id
LEFT JOIN households h ON h.id=c.id
WHERE i.token_hash = @token_hash AND i.expires_at > @now;

-- name: ConsumeRecipeCollectionInvitation :one
DELETE FROM recipe_collection_invitations WHERE token_hash = @token_hash AND expires_at > @now
RETURNING recipe_collection_id;

-- name: RecipeHousehold :one
SELECT household_id FROM recipes WHERE id = @id;

-- name: RenameHousehold :execrows
UPDATE recipe_collections SET name = @name
WHERE recipe_collections.id = @id AND recipe_collections.id IN (
    SELECT m.household_id FROM household_members m WHERE m.user_id = @user_id
);
