-- +goose Up
ALTER TABLE recipes ADD COLUMN source TEXT;

-- +goose Down
ALTER TABLE recipes DROP COLUMN source;
