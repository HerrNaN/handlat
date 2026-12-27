-- +goose Up
-- Versions 10–16 were experimental. Upgrade directly from v1.2.0 (version 9).
ALTER TABLE recipe_ingredients RENAME TO old_ingredients;
ALTER TABLE recipes RENAME TO old_recipes;
ALTER TABLE recipe_collections RENAME TO old_collections;

CREATE TABLE recipe_collections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT CHECK (length(trim(name)) BETWEEN 1 AND 200)
);
CREATE TABLE recipe_collection_members (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, user_id)
);
CREATE INDEX recipe_collection_members_user ON recipe_collection_members(user_id, recipe_collection_id);
CREATE TABLE recipe_collection_invitations (
    token_hash BLOB PRIMARY KEY NOT NULL,
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);
CREATE INDEX recipe_collection_invitations_expiry ON recipe_collection_invitations(expires_at);

CREATE TABLE households (
    id INTEGER PRIMARY KEY,
    internal_collection_id INTEGER NOT NULL UNIQUE REFERENCES recipe_collections(id) ON DELETE CASCADE
);
CREATE TABLE household_members (
    household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (household_id, user_id)
);
CREATE TABLE household_defaults (
    user_id BLOB PRIMARY KEY NOT NULL,
    household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE CASCADE,
    FOREIGN KEY (household_id, user_id) REFERENCES household_members(household_id, user_id) ON DELETE CASCADE
);

CREATE VIEW collection_members AS
SELECT recipe_collection_id, user_id FROM recipe_collection_members
UNION
SELECT h.internal_collection_id AS recipe_collection_id, hm.user_id
FROM households h JOIN household_members hm ON hm.household_id = h.id;

CREATE TABLE recipes (
    id TEXT PRIMARY KEY NOT NULL,
    household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991),
    source TEXT
);

CREATE INDEX recipes_household ON recipes(household_id, name, id);

CREATE TABLE recipe_ingredients (
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (typeof(position) = 'integer' AND position >= 0),
    name TEXT NOT NULL CHECK (name <> ''),
    amount TEXT,
    unit TEXT CONSTRAINT recipe_ingredient_supported_unit CHECK (
        unit IN ('st', 'pkt', 'kg', 'g', 'l', 'dl', 'cl', 'ml', 'msk', 'tsk', 'krm')
    ),
    PRIMARY KEY (recipe_id, position)
);

CREATE TABLE recipe_collection_references (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, recipe_id)
);
CREATE INDEX recipe_collection_references_recipe ON recipe_collection_references(recipe_id);

-- Only users with recipes need a household. Keep their collection IDs.
INSERT INTO recipe_collections (id, name)
SELECT id, 'My Recipes' FROM old_collections
WHERE id IN (SELECT collection_id FROM old_recipes);

INSERT INTO households (internal_collection_id)
SELECT id FROM recipe_collections;

INSERT INTO household_members (household_id, user_id)
SELECT h.id, c.user_id
FROM households h JOIN old_collections c ON c.id = h.internal_collection_id;

INSERT INTO household_defaults (user_id, household_id)
SELECT user_id, household_id FROM household_members;

INSERT INTO recipes (id, household_id, name, portions)
SELECT r.id, h.id, r.name, r.portions
FROM old_recipes r LEFT JOIN households h ON h.internal_collection_id = r.collection_id;

INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
SELECT recipe_id, position, name, amount, unit FROM old_ingredients;

DROP TABLE old_ingredients;
DROP TABLE old_recipes;
DROP TABLE old_collections;

-- +goose Down
-- Refuse to discard data that personal collections cannot represent.
CREATE TEMP TABLE rollback_check (compatible INTEGER CHECK (compatible = 1));
INSERT INTO rollback_check SELECT
    NOT EXISTS (SELECT 1 FROM recipes WHERE source IS NOT NULL)
    AND NOT EXISTS (SELECT 1 FROM recipe_collection_references)
    AND NOT EXISTS (SELECT 1 FROM recipe_collection_members)
    AND NOT EXISTS (SELECT 1 FROM recipe_collection_invitations)
    AND NOT EXISTS (SELECT 1 FROM recipe_collections WHERE name IS NOT 'My Recipes');
DROP TABLE rollback_check;

DROP VIEW collection_members;
DROP TABLE recipe_collection_references;
DROP TABLE recipe_collection_invitations;
DROP TABLE recipe_collection_members;
DROP TABLE household_defaults;
ALTER TABLE recipe_ingredients RENAME TO old_ingredients;
ALTER TABLE recipes RENAME TO old_recipes;
ALTER TABLE recipe_collections RENAME TO old_collections;

CREATE TABLE recipe_collections (
    id INTEGER PRIMARY KEY,
    user_id BLOB NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE recipes (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991)
);

CREATE INDEX recipes_collection ON recipes(collection_id, name, id);

CREATE TABLE recipe_ingredients (
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (typeof(position) = 'integer' AND position >= 0),
    name TEXT NOT NULL CHECK (name <> ''),
    amount TEXT,
    unit TEXT CONSTRAINT recipe_ingredient_supported_unit CHECK (
        unit IN ('st', 'pkt', 'kg', 'g', 'l', 'dl', 'cl', 'ml', 'msk', 'tsk', 'krm')
    ),
    PRIMARY KEY (recipe_id, position)
);

-- The original primary key and unique user_id require one household per sole owner.
INSERT INTO recipe_collections (id, user_id)
SELECT h.internal_collection_id, m.user_id
FROM households h LEFT JOIN household_members m ON m.household_id = h.id;

INSERT INTO recipes (id, collection_id, name, portions)
SELECT r.id, h.internal_collection_id, r.name, r.portions
FROM old_recipes r JOIN households h ON h.id = r.household_id;

INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
SELECT recipe_id, position, name, amount, unit FROM old_ingredients;

DROP TABLE old_ingredients;
DROP TABLE old_recipes;
DROP TABLE household_members;
DROP TABLE households;
DROP TABLE old_collections;
