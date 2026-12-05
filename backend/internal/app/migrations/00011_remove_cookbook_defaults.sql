-- +goose Up
DROP TABLE default_cookbooks;

-- +goose Down
CREATE TABLE default_cookbooks (
    user_id BLOB PRIMARY KEY NOT NULL,
    cookbook_id INTEGER NOT NULL,
    FOREIGN KEY (cookbook_id, user_id) REFERENCES cookbook_members(cookbook_id, user_id) ON DELETE CASCADE
);

INSERT INTO default_cookbooks (user_id, cookbook_id)
SELECT user_id, min(cookbook_id) FROM cookbook_members GROUP BY user_id;
