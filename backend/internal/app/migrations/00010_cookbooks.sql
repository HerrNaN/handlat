-- +goose Up
CREATE TEMP TABLE legacy_members AS SELECT id, user_id FROM recipe_collections;
CREATE TABLE rebuilt_collections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT CHECK (length(trim(name)) BETWEEN 1 AND 200)
);
CREATE TABLE rebuilt_recipes (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id INTEGER NOT NULL REFERENCES rebuilt_collections(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991)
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

INSERT INTO rebuilt_collections SELECT id, NULL FROM recipe_collections;
INSERT INTO rebuilt_recipes SELECT * FROM recipes;
INSERT INTO rebuilt_ingredients SELECT * FROM recipe_ingredients;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
DROP TABLE recipe_collections;
ALTER TABLE rebuilt_collections RENAME TO recipe_collections;
ALTER TABLE rebuilt_recipes RENAME TO recipes;
ALTER TABLE rebuilt_ingredients RENAME TO recipe_ingredients;
CREATE INDEX recipes_collection ON recipes(collection_id, name, id);

CREATE TABLE cookbook_members (
    cookbook_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    user_id BLOB NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (cookbook_id, user_id)
);
CREATE INDEX cookbook_members_user ON cookbook_members(user_id, cookbook_id);
CREATE TABLE default_cookbooks (
    user_id BLOB PRIMARY KEY NOT NULL,
    cookbook_id INTEGER NOT NULL,
    FOREIGN KEY (cookbook_id, user_id) REFERENCES cookbook_members(cookbook_id, user_id) ON DELETE CASCADE
);
CREATE TABLE cookbook_invitations (
    token_hash BLOB PRIMARY KEY NOT NULL,
    cookbook_id INTEGER NOT NULL REFERENCES recipe_collections(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);
CREATE INDEX cookbook_invitations_expiry ON cookbook_invitations(expires_at);

INSERT INTO cookbook_members SELECT id, user_id FROM legacy_members;
INSERT INTO default_cookbooks SELECT user_id, id FROM legacy_members;
DROP TABLE legacy_members;

-- +goose Down
-- Consolidate each member's assigned cookbooks into one private collection.
CREATE TEMP TABLE rollback_owners AS
SELECT cookbook_id, min(user_id) AS user_id FROM cookbook_members GROUP BY cookbook_id;
DROP TABLE cookbook_invitations;
DROP TABLE default_cookbooks;
DROP TABLE cookbook_members;
CREATE TABLE rebuilt_collections (
    id INTEGER PRIMARY KEY,
    user_id BLOB NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE
);
CREATE TABLE rebuilt_recipes (
    id TEXT PRIMARY KEY NOT NULL,
    collection_id INTEGER NOT NULL REFERENCES rebuilt_collections(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 200),
    portions INTEGER NOT NULL CHECK (portions BETWEEN 1 AND 9007199254740991)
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

INSERT INTO rebuilt_collections SELECT min(cookbook_id), user_id FROM rollback_owners GROUP BY user_id;
INSERT INTO rebuilt_recipes
SELECT r.id, c.id, r.name, r.portions FROM recipes r
JOIN rollback_owners o ON o.cookbook_id = r.collection_id
JOIN rebuilt_collections c ON c.user_id = o.user_id;
INSERT INTO rebuilt_ingredients SELECT * FROM recipe_ingredients;
DROP TABLE recipe_ingredients;
DROP TABLE recipes;
DROP TABLE recipe_collections;
ALTER TABLE rebuilt_collections RENAME TO recipe_collections;
ALTER TABLE rebuilt_recipes RENAME TO recipes;
ALTER TABLE rebuilt_ingredients RENAME TO recipe_ingredients;
CREATE INDEX recipes_collection ON recipes(collection_id, name, id);
DROP TABLE rollback_owners;
