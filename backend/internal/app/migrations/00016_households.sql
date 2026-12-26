-- +goose Up
DROP TRIGGER personal_recipes;

-- Only people with content need a household on upgrade.
DELETE FROM recipe_collections WHERE id IN (
    SELECT o.id FROM recipe_owners o WHERE o.user_id IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM recipes r WHERE r.owner_id = o.id)
    AND NOT EXISTS (SELECT 1 FROM recipe_collection_references ref WHERE ref.recipe_collection_id = o.id)
);
UPDATE recipe_collections SET name = 'My Recipes' WHERE id IN (
    SELECT id FROM recipe_owners WHERE user_id IS NOT NULL
);
INSERT OR IGNORE INTO recipe_owner_defaults (user_id, owner_id)
SELECT user_id, id FROM recipe_owners WHERE user_id IS NOT NULL;

-- SQLite cannot drop a UNIQUE column. Preserve dependent rows while replacing the owner table.
CREATE TEMP TABLE saved_households AS SELECT id FROM recipe_owners;
CREATE TEMP TABLE saved_defaults AS SELECT * FROM recipe_owner_defaults;
CREATE TEMP TABLE saved_recipes AS SELECT * FROM recipes;
CREATE TEMP TABLE saved_ingredients AS SELECT * FROM recipe_ingredients;
CREATE TEMP TABLE saved_references AS SELECT * FROM recipe_collection_references;
DELETE FROM recipes;
DROP TABLE recipe_owners;
CREATE TABLE recipe_owners (
    id INTEGER PRIMARY KEY REFERENCES recipe_collections(id) ON DELETE CASCADE
);
INSERT INTO recipe_owners SELECT id FROM saved_households;
INSERT INTO recipe_owner_defaults SELECT * FROM saved_defaults;
INSERT INTO recipes SELECT * FROM saved_recipes;
INSERT INTO recipe_ingredients SELECT * FROM saved_ingredients;
INSERT INTO recipe_collection_references SELECT * FROM saved_references;
DROP TABLE saved_households;
DROP TABLE saved_defaults;
DROP TABLE saved_recipes;
DROP TABLE saved_ingredients;
DROP TABLE saved_references;

CREATE VIEW recipe_household_members AS
SELECT m.recipe_collection_id AS owner_id, m.user_id,
       CAST(EXISTS (SELECT 1 FROM recipe_collection_members other
                    WHERE other.recipe_collection_id = m.recipe_collection_id
                      AND other.user_id <> m.user_id) AS INTEGER) AS shared
FROM recipe_collection_members m JOIN recipe_owners o ON o.id = m.recipe_collection_id;

INSERT OR IGNORE INTO recipe_owner_defaults (user_id, owner_id)
SELECT user_id, min(owner_id) FROM recipe_household_members GROUP BY user_id HAVING count(*) = 1;

-- +goose Down
DROP VIEW recipe_household_members;
ALTER TABLE recipe_owners ADD COLUMN user_id BLOB REFERENCES users(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX recipe_owners_user ON recipe_owners(user_id);

-- Keep all existing households intact. Version 15 also needs a personal owner per user.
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

DROP TABLE personal_ids;
