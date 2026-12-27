-- +goose Up
-- v1.2.0 could leave an empty personal collection even if the user had no recipes.
DELETE FROM recipe_collections
WHERE name IS NULL
  AND id NOT IN (SELECT collection_id FROM recipes)
  AND id NOT IN (SELECT cookbook_id FROM cookbook_invitations)
  AND id IN (SELECT cookbook_id FROM cookbook_members GROUP BY cookbook_id HAVING count(*) = 1);

UPDATE recipe_collections
SET name = CASE WHEN id IN (SELECT cookbook_id FROM cookbook_members GROUP BY cookbook_id HAVING count(*) > 1)
    THEN 'Household ' || id ELSE 'My Recipes' END
WHERE name IS NULL;

ALTER TABLE cookbook_invitations RENAME TO recipe_collection_invitations;
ALTER TABLE recipe_collection_invitations RENAME COLUMN cookbook_id TO recipe_collection_id;
DROP INDEX cookbook_invitations_expiry;
CREATE INDEX recipe_collection_invitations_expiry ON recipe_collection_invitations(expires_at);

CREATE TABLE recipe_collection_members (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, user_id)
);
CREATE INDEX recipe_collection_members_user ON recipe_collection_members(user_id, recipe_collection_id);

ALTER TABLE recipe_ingredients RENAME TO old_ingredients;
ALTER TABLE recipes RENAME TO old_recipes;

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

INSERT INTO households (internal_collection_id)
SELECT id FROM recipe_collections;

INSERT INTO household_members (household_id, user_id)
SELECT h.id, m.user_id
FROM households h JOIN cookbook_members m ON m.cookbook_id = h.internal_collection_id;
DROP TABLE cookbook_members;

-- Users with multiple households choose their own default.
INSERT INTO household_defaults (user_id, household_id)
SELECT user_id, min(household_id) FROM household_members GROUP BY user_id HAVING count(*) = 1;

INSERT INTO recipes (id, household_id, name, portions, source)
SELECT r.id, h.id, r.name, r.portions, r.source
FROM old_recipes r LEFT JOIN households h ON h.internal_collection_id = r.collection_id;

INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
SELECT recipe_id, position, name, amount, unit FROM old_ingredients;

DROP TABLE old_ingredients;
DROP TABLE old_recipes;

-- +goose Down
-- Cookbooks cannot represent saved references or separate collection access.
CREATE TEMP TABLE rollback_check (compatible INTEGER CHECK (compatible = 1));
INSERT INTO rollback_check SELECT
    NOT EXISTS (SELECT 1 FROM recipe_collection_references)
    AND NOT EXISTS (SELECT 1 FROM recipe_collection_members)
    AND NOT EXISTS (SELECT 1 FROM recipe_collections WHERE id NOT IN (SELECT internal_collection_id FROM households));
DROP TABLE rollback_check;

DROP VIEW collection_members;
DROP TABLE recipe_collection_references;
DROP TABLE recipe_collection_members;
DROP TABLE household_defaults;

ALTER TABLE recipe_collection_invitations RENAME TO cookbook_invitations;
ALTER TABLE cookbook_invitations RENAME COLUMN recipe_collection_id TO cookbook_id;
DROP INDEX recipe_collection_invitations_expiry;
CREATE INDEX cookbook_invitations_expiry ON cookbook_invitations(expires_at);

CREATE TABLE cookbook_members (
    cookbook_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (cookbook_id, user_id)
);
CREATE INDEX cookbook_members_user ON cookbook_members(user_id, cookbook_id);

INSERT INTO cookbook_members (cookbook_id, user_id)
SELECT h.internal_collection_id, m.user_id
FROM households h JOIN household_members m ON m.household_id = h.id;

ALTER TABLE recipe_ingredients RENAME TO old_ingredients;
ALTER TABLE recipes RENAME TO old_recipes;

CREATE TABLE recipes (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991),
    source TEXT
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

INSERT INTO recipes (id, collection_id, name, portions, source)
SELECT r.id, h.internal_collection_id, r.name, r.portions, r.source
FROM old_recipes r JOIN households h ON h.id = r.household_id;

INSERT INTO recipe_ingredients (recipe_id, position, name, amount, unit)
SELECT recipe_id, position, name, amount, unit FROM old_ingredients;

DROP TABLE old_ingredients;
DROP TABLE old_recipes;
DROP TABLE household_members;
DROP TABLE households;
