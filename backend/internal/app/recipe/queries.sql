-- name: RecipesEnabled :one
SELECT recipes_enabled FROM users WHERE id = @user_id;

-- name: EnableRecipes :execrows
UPDATE users SET recipes_enabled = 1 WHERE id = @user_id AND recipes_enabled = 0;

-- name: InsertCookbook :one
INSERT INTO recipe_collections (name) VALUES (sqlc.narg(name)) RETURNING id;

-- name: AddCookbookMember :exec
INSERT INTO cookbook_members (cookbook_id, user_id) VALUES (@cookbook_id, @user_id)
ON CONFLICT DO NOTHING;

-- name: EnsureDefaultCookbook :exec
INSERT INTO default_cookbooks (user_id, cookbook_id)
SELECT m.user_id, m.cookbook_id FROM cookbook_members m WHERE m.user_id = @user_id
ORDER BY m.cookbook_id LIMIT 1
ON CONFLICT (user_id) DO NOTHING;

-- name: SetDefaultCookbook :execrows
INSERT INTO default_cookbooks (user_id, cookbook_id)
SELECT m.user_id, m.cookbook_id FROM cookbook_members m WHERE m.user_id = @user_id AND m.cookbook_id = @cookbook_id
ON CONFLICT (user_id) DO UPDATE SET cookbook_id = excluded.cookbook_id;

-- name: DefaultCookbook :one
SELECT cookbook_id FROM default_cookbooks WHERE user_id = @user_id;

-- name: PrivateCookbook :one
SELECT m.cookbook_id FROM cookbook_members m
LEFT JOIN default_cookbooks d ON d.user_id = m.user_id
WHERE m.user_id = @user_id AND NOT EXISTS (
    SELECT 1 FROM cookbook_members other WHERE other.cookbook_id = m.cookbook_id AND other.user_id <> m.user_id
)
ORDER BY (m.cookbook_id = d.cookbook_id) DESC, m.cookbook_id LIMIT 1;

-- name: Cookbooks :many
SELECT c.id, c.name, CAST(EXISTS(
    SELECT 1 FROM cookbook_members other WHERE other.cookbook_id = c.id AND other.user_id <> m.user_id
) AS INTEGER) AS shared, CAST(EXISTS(
    SELECT 1 FROM default_cookbooks d WHERE d.user_id = m.user_id AND d.cookbook_id = c.id
) AS INTEGER) AS is_default
FROM cookbook_members m JOIN recipe_collections c ON c.id = m.cookbook_id
WHERE m.user_id = @user_id ORDER BY c.id;

-- name: GetCookbook :one
SELECT c.id, c.name FROM recipe_collections c
JOIN cookbook_members m ON m.cookbook_id = c.id
WHERE c.id = @id AND m.user_id = @user_id;

-- name: RemoveCookbookMember :execrows
DELETE FROM cookbook_members WHERE cookbook_id = @cookbook_id AND user_id = @user_id;

-- name: DeleteEmptyCookbook :exec
DELETE FROM recipe_collections WHERE id = @id
AND NOT EXISTS (SELECT 1 FROM cookbook_members WHERE cookbook_id = @id);

-- name: ListRecipes :many
SELECT r.id, r.name FROM recipes r
JOIN cookbook_members m ON m.cookbook_id = r.collection_id
WHERE r.collection_id = @cookbook_id AND m.user_id = @user_id
ORDER BY r.name COLLATE NOCASE, r.id;

-- name: ListPrivateRecipes :many
SELECT r.id, r.name FROM recipes r
JOIN cookbook_members m ON m.cookbook_id = r.collection_id
WHERE m.user_id = @user_id AND NOT EXISTS (
    SELECT 1 FROM cookbook_members other WHERE other.cookbook_id = m.cookbook_id AND other.user_id <> m.user_id
)
ORDER BY r.name COLLATE NOCASE, r.id;

-- name: GetRecipe :many
SELECT r.id, r.collection_id, r.name, r.portions, i.name AS ingredient_name, i.amount, i.unit
FROM recipes r
JOIN cookbook_members m ON m.cookbook_id = r.collection_id
LEFT JOIN recipe_ingredients i ON i.recipe_id = r.id
WHERE r.id = @id AND m.user_id = @user_id
AND (CAST(@private_only AS INTEGER) = 0 OR NOT EXISTS (
    SELECT 1 FROM cookbook_members other WHERE other.cookbook_id = m.cookbook_id AND other.user_id <> m.user_id
))
ORDER BY i.position;

-- name: CreateRecipe :execrows
INSERT INTO recipes (id, collection_id, name, portions)
SELECT @id, cookbook_id, @name, @portions FROM cookbook_members
WHERE cookbook_id = @cookbook_id AND user_id = @user_id
ON CONFLICT (id) DO NOTHING;

-- name: UpdateRecipe :execrows
UPDATE recipes SET name = @name, portions = @portions
WHERE id = @id AND collection_id IN (
    SELECT m.cookbook_id FROM cookbook_members m WHERE m.user_id = @user_id
    AND (CAST(@private_only AS INTEGER) = 0 OR NOT EXISTS (
        SELECT 1 FROM cookbook_members other WHERE other.cookbook_id = m.cookbook_id AND other.user_id <> m.user_id
    ))
);

-- name: AddRecipeIngredient :exec
INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
VALUES (@recipe_id, @position, @name, @amount, @unit);

-- name: ClearRecipeIngredients :exec
DELETE FROM recipe_ingredients WHERE recipe_id = @recipe_id;

-- name: DeleteRecipe :execrows
DELETE FROM recipes WHERE id = @id AND collection_id IN (
    SELECT m.cookbook_id FROM cookbook_members m WHERE m.user_id = @user_id
    AND (CAST(@private_only AS INTEGER) = 0 OR NOT EXISTS (
        SELECT 1 FROM cookbook_members other WHERE other.cookbook_id = m.cookbook_id AND other.user_id <> m.user_id
    ))
);

-- name: CreateCookbookInvitation :execrows
INSERT INTO cookbook_invitations (token_hash, cookbook_id, expires_at)
SELECT @token_hash, m.cookbook_id, @expires_at FROM cookbook_members m
WHERE m.cookbook_id = @cookbook_id AND m.user_id = @user_id;

-- name: PurgeCookbookInvitations :exec
DELETE FROM cookbook_invitations WHERE expires_at <= @now;

-- name: GetCookbookInvitation :one
SELECT c.name FROM cookbook_invitations i
JOIN recipe_collections c ON c.id = i.cookbook_id
WHERE i.token_hash = @token_hash AND i.expires_at > @now;

-- name: ConsumeCookbookInvitation :one
DELETE FROM cookbook_invitations WHERE token_hash = @token_hash AND expires_at > @now
RETURNING cookbook_id;
