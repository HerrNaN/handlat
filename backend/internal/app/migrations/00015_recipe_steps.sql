-- +goose Up
-- The instructions PR preview already created this table at version 12.
CREATE TABLE IF NOT EXISTS recipe_steps (
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    position INTEGER NOT NULL CHECK (typeof(position) = 'integer' AND position >= 0),
    text TEXT NOT NULL CHECK (text <> ''),
    PRIMARY KEY (recipe_id, id),
    UNIQUE (recipe_id, position)
);

-- +goose Down
-- Use the earlier migration set to downgrade past version 12 on that preview.
DROP TABLE recipe_steps;
