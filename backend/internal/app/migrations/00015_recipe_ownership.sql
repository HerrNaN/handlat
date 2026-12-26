-- +goose Up
ALTER TABLE mcp_grants ADD COLUMN household_creation INTEGER NOT NULL DEFAULT 0 CHECK (household_creation IN (0,1));

ALTER TABLE cookbook_members RENAME TO recipe_collection_members;
ALTER TABLE recipe_collection_members RENAME COLUMN cookbook_id TO recipe_collection_id;
DROP INDEX cookbook_members_user;
CREATE INDEX recipe_collection_members_user ON recipe_collection_members(user_id, recipe_collection_id);
ALTER TABLE cookbook_invitations RENAME TO recipe_collection_invitations;
ALTER TABLE recipe_collection_invitations RENAME COLUMN cookbook_id TO recipe_collection_id;
DROP INDEX cookbook_invitations_expiry;
CREATE INDEX recipe_collection_invitations_expiry ON recipe_collection_invitations(expires_at);

-- An owner and its internal collection share one ID and one membership list.
-- A NULL user_id identifies a household. Ordinary collections have no owner row.
CREATE TABLE recipe_owners (
    id INTEGER PRIMARY KEY REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB UNIQUE REFERENCES users(id) ON DELETE CASCADE
);
-- No preference means personal ownership. Leaving a household clears the preference.
CREATE TABLE recipe_owner_defaults (
    user_id BLOB PRIMARY KEY NOT NULL,
    owner_id INTEGER NOT NULL REFERENCES recipe_owners(id) ON DELETE CASCADE,
    FOREIGN KEY (owner_id, user_id) REFERENCES recipe_collection_members(recipe_collection_id, user_id) ON DELETE CASCADE
);

CREATE TEMP TABLE shared_books AS
SELECT recipe_collection_id AS old_id,
       recipe_collection_id + (SELECT max(id) FROM recipe_collections) AS new_id
FROM recipe_collection_members GROUP BY recipe_collection_id HAVING count(*) > 1;

INSERT INTO recipe_collections (id, name)
SELECT s.new_id, coalesce(c.name, 'Household ' || c.id)
FROM shared_books s JOIN recipe_collections c ON c.id = s.old_id;
INSERT INTO recipe_owners (id) SELECT new_id FROM shared_books;
INSERT INTO recipe_collection_members
SELECT s.new_id, m.user_id FROM shared_books s
JOIN recipe_collection_members m ON m.recipe_collection_id = s.old_id;
UPDATE recipe_collections SET name = 'Collection ' || id
WHERE name IS NULL AND id IN (SELECT old_id FROM shared_books);

CREATE TEMP TABLE personal_ids AS
SELECT id AS user_id, row_number() OVER (ORDER BY id) + coalesce((SELECT max(id) FROM recipe_collections), 0) AS new_id
FROM users;
INSERT INTO recipe_collections (id) SELECT new_id FROM personal_ids;
INSERT INTO recipe_owners SELECT new_id, user_id FROM personal_ids;
INSERT INTO recipe_collection_members SELECT new_id, user_id FROM personal_ids;

-- +goose StatementBegin
CREATE TRIGGER personal_recipes AFTER INSERT ON users BEGIN
    INSERT INTO recipe_collections (name) VALUES (NULL);
    INSERT INTO recipe_owners (id, user_id) VALUES (last_insert_rowid(), NEW.id);
    INSERT INTO recipe_collection_members (recipe_collection_id, user_id)
        SELECT id, NEW.id FROM recipe_owners WHERE user_id = NEW.id;
END;
-- +goose StatementEnd

CREATE TABLE rebuilt_recipes (
    id TEXT PRIMARY KEY NOT NULL,
    owner_id INTEGER NOT NULL REFERENCES recipe_owners(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991),
    source TEXT
);

CREATE TABLE rebuilt_ingredients (
    recipe_id TEXT NOT NULL REFERENCES rebuilt_recipes(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (typeof(position) = 'integer' AND position >= 0),
    name TEXT NOT NULL CHECK (name <> ''),
    amount TEXT,
    unit TEXT CONSTRAINT recipe_ingredient_supported_unit CHECK (
        unit IN ('st', 'pkt', 'kg', 'g', 'l', 'dl', 'cl', 'ml', 'msk', 'tsk', 'krm')
    ),
    PRIMARY KEY (recipe_id, position)
);

CREATE TEMP TABLE saved_recipes AS
SELECT r.collection_id, r.id FROM recipes r JOIN recipe_collections c ON c.id = r.collection_id
WHERE c.name IS NOT NULL;

-- A missing owner fails the migration instead of silently dropping a recipe.
INSERT INTO rebuilt_recipes
SELECT r.id, coalesce(s.new_id, (
    SELECT p.new_id FROM personal_ids p JOIN recipe_collection_members m ON m.user_id = p.user_id
    WHERE m.recipe_collection_id = r.collection_id
)), r.name, r.portions, r.source
FROM recipes r LEFT JOIN shared_books s ON s.old_id = r.collection_id;
INSERT INTO rebuilt_ingredients SELECT * FROM recipe_ingredients;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
ALTER TABLE rebuilt_recipes RENAME TO recipes;
ALTER TABLE rebuilt_ingredients RENAME TO recipe_ingredients;
CREATE INDEX recipes_owner ON recipes(owner_id, name, id);

CREATE TABLE recipe_collection_references (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, recipe_id)
);
CREATE INDEX recipe_collection_references_recipe ON recipe_collection_references(recipe_id);
INSERT INTO recipe_collection_references SELECT * FROM saved_recipes;
DELETE FROM recipe_collections WHERE name IS NULL AND id NOT IN (SELECT id FROM recipe_owners);
DROP TABLE saved_recipes;
DROP TABLE shared_books;
DROP TABLE personal_ids;

-- +goose Down
-- Keep each owner's recipes together. Version 14 cannot represent references.
DROP TRIGGER personal_recipes;
DROP TABLE recipe_collection_references;
DROP TABLE recipe_owner_defaults;
CREATE TABLE rebuilt_recipes (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991),
    source TEXT
);

CREATE TABLE rebuilt_ingredients (
    recipe_id TEXT NOT NULL REFERENCES rebuilt_recipes(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (typeof(position) = 'integer' AND position >= 0),
    name TEXT NOT NULL CHECK (name <> ''),
    amount TEXT,
    unit TEXT CONSTRAINT recipe_ingredient_supported_unit CHECK (
        unit IN ('st', 'pkt', 'kg', 'g', 'l', 'dl', 'cl', 'ml', 'msk', 'tsk', 'krm')
    ),
    PRIMARY KEY (recipe_id, position)
);

INSERT INTO rebuilt_recipes SELECT id, owner_id, name, portions, source FROM recipes;
INSERT INTO rebuilt_ingredients SELECT * FROM recipe_ingredients;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
ALTER TABLE rebuilt_recipes RENAME TO recipes;
ALTER TABLE rebuilt_ingredients RENAME TO recipe_ingredients;
CREATE INDEX recipes_collection ON recipes(collection_id, name, id);
DROP TABLE recipe_owners;
DROP INDEX recipe_collection_members_user;
ALTER TABLE recipe_collection_members RENAME COLUMN recipe_collection_id TO cookbook_id;
ALTER TABLE recipe_collection_members RENAME TO cookbook_members;
CREATE INDEX cookbook_members_user ON cookbook_members(user_id, cookbook_id);
DROP INDEX recipe_collection_invitations_expiry;
ALTER TABLE recipe_collection_invitations RENAME COLUMN recipe_collection_id TO cookbook_id;
ALTER TABLE recipe_collection_invitations RENAME TO cookbook_invitations;
CREATE INDEX cookbook_invitations_expiry ON cookbook_invitations(expires_at);
ALTER TABLE mcp_grants DROP COLUMN household_creation;
