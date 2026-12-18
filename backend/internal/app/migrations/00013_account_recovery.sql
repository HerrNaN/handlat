-- +goose Up
CREATE TABLE credentials_next (
    id BLOB PRIMARY KEY NOT NULL,
    user_id BLOB NOT NULL REFERENCES users(id),
    data TEXT NOT NULL,
    created_at INTEGER DEFAULT (unixepoch())
);
INSERT INTO credentials_next (id, user_id, data, created_at)
SELECT id, user_id, data, NULL FROM credentials;
DROP TABLE credentials;
ALTER TABLE credentials_next RENAME TO credentials;
CREATE INDEX credentials_user_id ON credentials (user_id);

CREATE TABLE recovery_codes (
    user_id BLOB PRIMARY KEY NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    verifier BLOB NOT NULL UNIQUE
);

CREATE TABLE recovery_attempts (
    token_hash BLOB PRIMARY KEY NOT NULL,
    verifier BLOB NOT NULL,
    ceremony TEXT NOT NULL,
    expires_at INTEGER NOT NULL
);
CREATE INDEX recovery_attempts_expiry ON recovery_attempts (expires_at);

-- +goose Down
CREATE TABLE credentials_previous (
    id BLOB PRIMARY KEY NOT NULL,
    user_id BLOB NOT NULL UNIQUE REFERENCES users(id),
    data TEXT NOT NULL
);
-- This fails without dropping any credentials once an account has multiple passkeys.
INSERT INTO credentials_previous (id, user_id, data)
SELECT id, user_id, data FROM credentials;
DROP TABLE credentials;
ALTER TABLE credentials_previous RENAME TO credentials;
DROP TABLE recovery_attempts;
DROP TABLE recovery_codes;
