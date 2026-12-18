-- +goose Up
CREATE TABLE recipe_steps (
    recipe_id TEXT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    id TEXT NOT NULL,
    position INTEGER NOT NULL CHECK (typeof(position) = 'integer' AND position >= 0),
    text TEXT NOT NULL CHECK (text <> ''),
    PRIMARY KEY (recipe_id, id),
    UNIQUE (recipe_id, position)
);

-- +goose Down
DROP TABLE recipe_steps;
