-- name: RecipesEnabled :one
SELECT recipes_enabled FROM users WHERE id = @user_id;

-- name: EnableRecipes :execrows
UPDATE users SET recipes_enabled = 1 WHERE id = @user_id AND recipes_enabled = 0;

-- name: InsertRecipeCollection :one
INSERT INTO recipe_collections (name) VALUES (@name) RETURNING id;

-- name: InsertHousehold :exec
INSERT INTO recipe_owners (id) VALUES (@id);

-- name: AddRecipeCollectionMember :exec
INSERT INTO recipe_collection_members (recipe_collection_id, user_id) VALUES (@recipe_collection_id, @user_id)
ON CONFLICT DO NOTHING;

-- name: RecipeCollections :many
SELECT c.id, c.name, CAST(CASE WHEN o.id IS NULL THEN 'collection' ELSE 'household' END AS TEXT) AS kind,
    CAST(EXISTS(SELECT 1 FROM recipe_collection_members other
        WHERE other.recipe_collection_id = c.id AND other.user_id <> m.user_id) AS INTEGER) AS shared,
    CAST(d.owner_id IS NOT NULL AS INTEGER) AS is_default
FROM recipe_collection_members m JOIN recipe_collections c ON c.id = m.recipe_collection_id
LEFT JOIN recipe_owners o ON o.id = c.id
LEFT JOIN recipe_owner_defaults d ON d.user_id = m.user_id AND d.owner_id = c.id
WHERE m.user_id = @user_id ORDER BY o.id IS NULL, c.id;

-- name: GetRecipeCollection :one
SELECT c.id, c.name FROM recipe_collections c
JOIN recipe_collection_members m ON m.recipe_collection_id = c.id
WHERE c.id = @id AND m.user_id = @user_id;

-- name: ResolveOwner :one
SELECT m.owner_id, CAST(m.shared AS INTEGER) AS shared
FROM recipe_household_members m
LEFT JOIN recipe_owner_defaults d ON d.user_id = m.user_id
WHERE m.user_id = @user_id AND m.owner_id = coalesce(nullif(CAST(@requested AS INTEGER), 0), d.owner_id);

-- name: DefaultSoleHousehold :exec
INSERT OR IGNORE INTO recipe_owner_defaults (user_id, owner_id)
SELECT m.user_id, min(m.owner_id) FROM recipe_household_members m
WHERE m.user_id = @user_id GROUP BY m.user_id HAVING count(*) = 1;

-- name: SetDefaultOwner :exec
INSERT INTO recipe_owner_defaults (user_id, owner_id) VALUES (@user_id, @owner_id)
ON CONFLICT(user_id) DO UPDATE SET owner_id = excluded.owner_id;

-- name: RemoveRecipeCollectionMember :execrows
DELETE FROM recipe_collection_members WHERE recipe_collection_id = @recipe_collection_id AND recipe_collection_members.user_id = @user_id;

-- name: AbandonedRecipes :one
SELECT count(*) FROM recipes WHERE owner_id = @id AND NOT EXISTS (
    SELECT 1 FROM recipe_collection_members WHERE recipe_collection_id = @id
);

-- name: DeleteEmptyRecipeCollection :exec
DELETE FROM recipe_collections WHERE id = @id
AND NOT EXISTS (SELECT 1 FROM recipe_collection_members WHERE recipe_collection_id = @id);

-- name: AddReference :exec
INSERT INTO recipe_collection_references (recipe_collection_id, recipe_id) VALUES (@recipe_collection_id, @recipe_id)
ON CONFLICT DO NOTHING;

-- name: ListRecipes :many
SELECT r.id, r.name, r.owner_id, CAST(r.owner_id <> @recipe_collection_id AS INTEGER) AS referenced,
    CAST(EXISTS(SELECT 1 FROM recipe_collection_members m
        WHERE m.recipe_collection_id = r.owner_id AND m.user_id = @user_id) AS INTEGER) AS editable
FROM recipes r WHERE r.owner_id = @recipe_collection_id OR r.id IN (
    SELECT recipe_id FROM recipe_collection_references WHERE recipe_collection_id = @recipe_collection_id
)
ORDER BY r.name COLLATE NOCASE, r.id;

-- name: ListAccessibleRecipes :many
SELECT r.id, r.name FROM recipes r
WHERE r.owner_id IN (
    SELECT m.owner_id FROM recipe_household_members m WHERE m.user_id = @user_id
    AND (CAST(@private_only AS INTEGER) = 0 OR m.shared = 0)
) OR (CAST(@private_only AS INTEGER) = 0 AND r.id IN (
    SELECT ref.recipe_id FROM recipe_collection_references ref
    JOIN recipe_collection_members m USING (recipe_collection_id) WHERE m.user_id = @user_id
))
ORDER BY r.name COLLATE NOCASE, r.id;

-- name: GetRecipe :many
SELECT r.id, r.owner_id, r.name, r.portions, r.source, i.name AS ingredient_name, i.amount, i.unit,
    CAST(EXISTS(SELECT 1 FROM recipe_collection_members m
        WHERE m.recipe_collection_id = r.owner_id AND m.user_id = @user_id) AS INTEGER) AS editable
FROM recipes r
LEFT JOIN recipe_ingredients i ON i.recipe_id = r.id
WHERE r.id = @id AND (CAST(@private_only AS INTEGER) = 0 OR EXISTS (
    SELECT 1 FROM recipe_household_members m
    WHERE m.owner_id = r.owner_id AND m.user_id = @user_id AND m.shared = 0
))
ORDER BY i.position;

-- name: CreateRecipe :execrows
INSERT INTO recipes (id, owner_id, name, portions, source)
VALUES (@id, @owner_id, @name, @portions, sqlc.narg(source))
ON CONFLICT (id) DO NOTHING;

-- name: UpdateRecipe :execrows
UPDATE recipes SET name = @name, portions = @portions,
    source = NULLIF(COALESCE(sqlc.narg(source), source), '')
WHERE recipes.id = @id AND owner_id IN (
    SELECT m.owner_id FROM recipe_household_members m
    WHERE m.user_id = @user_id AND (CAST(@private_only AS INTEGER) = 0 OR m.shared = 0)
);

-- name: AddRecipeIngredient :exec
INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
VALUES (@recipe_id, @position, @name, @amount, @unit);

-- name: ClearRecipeIngredients :exec
DELETE FROM recipe_ingredients WHERE recipe_id = @recipe_id;

-- name: DeleteRecipe :execrows
DELETE FROM recipes WHERE recipes.id = @id AND owner_id IN (
    SELECT m.owner_id FROM recipe_household_members m
    WHERE m.user_id = @user_id AND (CAST(@private_only AS INTEGER) = 0 OR m.shared = 0)
);

-- name: CreateRecipeCollectionInvitation :execrows
INSERT INTO recipe_collection_invitations (token_hash, recipe_collection_id, expires_at)
SELECT @token_hash, m.recipe_collection_id, @expires_at FROM recipe_collection_members m
WHERE m.recipe_collection_id = @recipe_collection_id AND m.user_id = @user_id;

-- name: PurgeRecipeCollectionInvitations :exec
DELETE FROM recipe_collection_invitations WHERE expires_at <= @now;

-- name: GetRecipeCollectionInvitation :one
SELECT c.name, CAST(o.id IS NOT NULL AS INTEGER) AS household FROM recipe_collection_invitations i
JOIN recipe_collections c ON c.id = i.recipe_collection_id
LEFT JOIN recipe_owners o ON o.id=c.id
WHERE i.token_hash = @token_hash AND i.expires_at > @now;

-- name: ConsumeRecipeCollectionInvitation :one
DELETE FROM recipe_collection_invitations WHERE token_hash = @token_hash AND expires_at > @now
RETURNING recipe_collection_id;

-- name: RecipeOwner :one
SELECT owner_id FROM recipes WHERE id = @id;

-- name: RemoveReference :exec
DELETE FROM recipe_collection_references
WHERE recipe_collection_id = @recipe_collection_id AND recipe_id = @recipe_id;

-- name: TransferRecipe :execrows
UPDATE recipes SET owner_id = @owner_id
WHERE recipes.id = @recipe_id
AND recipes.owner_id <> @owner_id
AND recipes.owner_id IN (SELECT m.owner_id FROM recipe_household_members m WHERE m.user_id = @user_id)
AND EXISTS (
    SELECT 1 FROM recipe_household_members m WHERE m.owner_id = @owner_id AND m.user_id = @user_id
);

-- name: CopyRecipe :execrows
INSERT INTO recipes (id, owner_id, name, portions, source)
SELECT @new_id, @owner_id, r.name, r.portions, r.source FROM recipes r WHERE r.id = @original_id
ON CONFLICT (id) DO NOTHING;

-- name: CopyIngredients :exec
INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
SELECT @new_id, i.position, i.name, i.amount, i.unit FROM recipe_ingredients i WHERE i.recipe_id = @original_id;

-- name: RenameHousehold :execrows
UPDATE recipe_collections SET name = @name
WHERE recipe_collections.id = @id AND recipe_collections.id IN (
    SELECT m.owner_id FROM recipe_household_members m WHERE m.user_id = @user_id
);
