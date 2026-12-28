-- +goose Up

-- 1. Remove empty, unnamed personal cookbooks and their invitations.
-- v1.2.0 could create a personal collection before the user added any recipes.
DELETE FROM recipe_collections
WHERE name IS NULL
  AND id NOT IN (SELECT collection_id FROM recipes)
  AND id IN (SELECT cookbook_id FROM cookbook_members GROUP BY cookbook_id HAVING count(*) = 1);

-- 2. Name the remaining unnamed cookbooks.
UPDATE recipe_collections
SET name = CASE WHEN id IN (SELECT cookbook_id FROM cookbook_members GROUP BY cookbook_id HAVING count(*) > 1)
    THEN 'Household ' || id ELSE 'My Recipes' END
WHERE name IS NULL;

-- 3. Rename the invitation table and keep existing tokens.
ALTER TABLE cookbook_invitations RENAME TO recipe_collection_invitations;
ALTER TABLE recipe_collection_invitations RENAME COLUMN cookbook_id TO recipe_collection_id;
DROP INDEX cookbook_invitations_expiry;
CREATE INDEX recipe_collection_invitations_expiry ON recipe_collection_invitations(expires_at);

-- 4. Store direct collection memberships separately from household memberships.
CREATE TABLE recipe_collection_members (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, user_id)
);
CREATE INDEX recipe_collection_members_user ON recipe_collection_members(user_id, recipe_collection_id);

-- 5. Define households, their internal collections, members and defaults.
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

-- 6. Combine direct membership with access inherited from a household.
CREATE VIEW collection_members AS
SELECT recipe_collection_id, user_id FROM recipe_collection_members
UNION
SELECT h.internal_collection_id AS recipe_collection_id, hm.user_id
FROM households h JOIN household_members hm ON hm.household_id = h.id;

-- 7. Separate recipe ownership from saved references.
CREATE TABLE recipe_ownership (
    recipe_id TEXT PRIMARY KEY NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    household_id INTEGER NOT NULL REFERENCES households(id) ON DELETE RESTRICT
);
CREATE INDEX recipe_ownership_household ON recipe_ownership(household_id, recipe_id);

CREATE TABLE recipe_collection_references (
    recipe_collection_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    PRIMARY KEY (recipe_collection_id, recipe_id)
);
CREATE INDEX recipe_collection_references_recipe ON recipe_collection_references(recipe_id);

-- 8. Turn each cookbook into one household, keeping its collection and members.
INSERT INTO households (internal_collection_id)
SELECT id FROM recipe_collections;

INSERT INTO household_members (household_id, user_id)
SELECT h.id, m.user_id
FROM households h JOIN cookbook_members m ON m.cookbook_id = h.internal_collection_id;
DROP TABLE cookbook_members;

-- 9. Set a default only for users with one household.
INSERT INTO household_defaults (user_id, household_id)
SELECT user_id, min(household_id) FROM household_members GROUP BY user_id HAVING count(*) = 1;

-- 10. Move ownership from each recipe's collection to its household.
-- The LEFT JOIN makes a missing household fail the NOT NULL check instead of skipping the recipe.
INSERT INTO recipe_ownership (recipe_id, household_id)
SELECT r.id, h.id FROM recipes r
LEFT JOIN households h ON h.internal_collection_id = r.collection_id;

DROP INDEX recipes_collection;
ALTER TABLE recipes DROP COLUMN collection_id;

-- +goose Down

-- 1. Stop if reverting to cookbooks would lose references, memberships or collections.
CREATE TEMP TABLE rollback_check (compatible INTEGER CHECK (compatible = 1));
INSERT INTO rollback_check SELECT
    NOT EXISTS (SELECT 1 FROM recipe_collection_references)
    AND NOT EXISTS (SELECT 1 FROM recipe_collection_members)
    AND NOT EXISTS (SELECT 1 FROM recipe_collections WHERE id NOT IN (SELECT internal_collection_id FROM households));
DROP TABLE rollback_check;

-- 2. Remove separate collection access, references and household defaults.
DROP VIEW collection_members;
DROP TABLE recipe_collection_references;
DROP TABLE recipe_collection_members;
DROP TABLE household_defaults;

-- 3. Restore the original invitation table and column names.
ALTER TABLE recipe_collection_invitations RENAME TO cookbook_invitations;
ALTER TABLE cookbook_invitations RENAME COLUMN recipe_collection_id TO cookbook_id;
DROP INDEX recipe_collection_invitations_expiry;
CREATE INDEX cookbook_invitations_expiry ON cookbook_invitations(expires_at);

-- 4. Restore cookbook memberships from household memberships.
CREATE TABLE cookbook_members (
    cookbook_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (cookbook_id, user_id)
);
CREATE INDEX cookbook_members_user ON cookbook_members(user_id, cookbook_id);

INSERT INTO cookbook_members (cookbook_id, user_id)
SELECT h.internal_collection_id, m.user_id
FROM households h JOIN household_members m ON m.household_id = h.id;

-- 5. Link each recipe directly to its household's collection again.
ALTER TABLE recipes ADD COLUMN collection_id INTEGER REFERENCES recipe_collections(id) ON DELETE CASCADE;
UPDATE recipes SET collection_id = (
    SELECT h.internal_collection_id FROM recipe_ownership o
    JOIN households h ON h.id = o.household_id
    WHERE o.recipe_id = recipes.id
);
ALTER TABLE recipes ALTER COLUMN collection_id SET NOT NULL;
CREATE INDEX recipes_collection ON recipes(collection_id, name, id);

-- 6. Remove the household and ownership tables.
DROP TABLE recipe_ownership;
DROP TABLE household_members;
DROP TABLE households;
