-- +goose Up
-- A household and its internal collection share one ID and one membership list.
-- Ordinary collections have no household row.
CREATE TABLE households (
    id INTEGER PRIMARY KEY REFERENCES recipe_collections(id) ON DELETE CASCADE
);
CREATE TABLE household_defaults (
    user_id BLOB PRIMARY KEY NOT NULL,
    household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE CASCADE,
    FOREIGN KEY (household_id, user_id) REFERENCES recipe_collection_members(recipe_collection_id, user_id) ON DELETE CASCADE
);

-- A shared cookbook becomes a household and remains a collection with the same members.
CREATE TEMP TABLE shared_books AS
SELECT recipe_collection_id AS old_id,
       recipe_collection_id + (SELECT max(id) FROM recipe_collections) AS new_id
FROM recipe_collection_members GROUP BY recipe_collection_id HAVING count(*) > 1;

INSERT INTO recipe_collections (id, name)
SELECT s.new_id, coalesce(c.name, 'Household ' || c.id)
FROM shared_books s JOIN recipe_collections c ON c.id = s.old_id;
INSERT INTO households (id) SELECT new_id FROM shared_books;
INSERT INTO recipe_collection_members
SELECT s.new_id, m.user_id FROM shared_books s
JOIN recipe_collection_members m ON m.recipe_collection_id = s.old_id;
UPDATE recipe_collections SET name = 'Collection ' || id
WHERE name IS NULL AND id IN (SELECT old_id FROM shared_books);

-- Private recipes move to a one-person household. Users without recipes need no household.
CREATE TEMP TABLE personal_ids AS
SELECT user_id, row_number() OVER (ORDER BY user_id) + coalesce((SELECT max(id) FROM recipe_collections), 0) AS new_id
FROM (
    SELECT DISTINCT m.user_id
    FROM recipe_collection_members m
    JOIN recipes r ON r.collection_id = m.recipe_collection_id
    WHERE m.recipe_collection_id NOT IN (SELECT old_id FROM shared_books)
);
INSERT INTO recipe_collections (id, name) SELECT new_id, 'My Recipes' FROM personal_ids;
INSERT INTO households (id) SELECT new_id FROM personal_ids;
INSERT INTO recipe_collection_members SELECT new_id, user_id FROM personal_ids;

CREATE TEMP TABLE saved_recipes AS
SELECT r.collection_id, r.id FROM recipes r JOIN recipe_collections c ON c.id = r.collection_id
WHERE c.name IS NOT NULL;

CREATE TABLE rebuilt_recipes (
    id TEXT PRIMARY KEY NOT NULL,
    household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE RESTRICT,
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

-- A missing household fails the migration instead of silently dropping a recipe.
INSERT INTO rebuilt_recipes (id, household_id, name, portions, source)
SELECT r.id, coalesce(s.new_id, p.new_id), r.name, r.portions, r.source
FROM recipes r
LEFT JOIN shared_books s ON s.old_id = r.collection_id
LEFT JOIN recipe_collection_members m
    ON s.new_id IS NULL AND m.recipe_collection_id = r.collection_id
LEFT JOIN personal_ids p ON p.user_id = m.user_id;
INSERT INTO rebuilt_ingredients SELECT * FROM recipe_ingredients;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
ALTER TABLE rebuilt_recipes RENAME TO recipes;
ALTER TABLE rebuilt_ingredients RENAME TO recipe_ingredients;
CREATE INDEX recipes_household ON recipes(household_id, name, id);

CREATE TABLE recipe_collection_references (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, recipe_id)
);
CREATE INDEX recipe_collection_references_recipe ON recipe_collection_references(recipe_id);
INSERT INTO recipe_collection_references SELECT * FROM saved_recipes;
DELETE FROM recipe_collections WHERE name IS NULL AND id NOT IN (SELECT id FROM households);

CREATE VIEW household_members AS
SELECT m.recipe_collection_id AS household_id, m.user_id,
       CAST(EXISTS (SELECT 1 FROM recipe_collection_members other
                    WHERE other.recipe_collection_id = m.recipe_collection_id
                      AND other.user_id <> m.user_id) AS INTEGER) AS shared
FROM recipe_collection_members m JOIN households h ON h.id = m.recipe_collection_id;

INSERT OR IGNORE INTO household_defaults (user_id, household_id)
SELECT user_id, new_id FROM personal_ids;
INSERT OR IGNORE INTO household_defaults (user_id, household_id)
SELECT user_id, min(household_id) FROM household_members GROUP BY user_id HAVING count(*) = 1;

DROP TABLE saved_recipes;
DROP TABLE shared_books;
DROP TABLE personal_ids;

-- +goose Down
-- Version 15 cannot represent references. Keep each household's recipes together.
DROP VIEW household_members;
DROP TABLE recipe_collection_references;
DROP TABLE household_defaults;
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

INSERT INTO rebuilt_recipes (id, collection_id, name, portions, source)
SELECT id, household_id, name, portions, source FROM recipes;
INSERT INTO rebuilt_ingredients SELECT * FROM recipe_ingredients;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
ALTER TABLE rebuilt_recipes RENAME TO recipes;
ALTER TABLE rebuilt_ingredients RENAME TO recipe_ingredients;
CREATE INDEX recipes_collection ON recipes(collection_id, name, id);
DROP TABLE households;
