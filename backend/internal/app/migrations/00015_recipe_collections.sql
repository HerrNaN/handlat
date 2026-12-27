-- +goose Up
ALTER TABLE cookbook_members RENAME TO recipe_collection_members;
ALTER TABLE recipe_collection_members RENAME COLUMN cookbook_id TO recipe_collection_id;
DROP INDEX cookbook_members_user;
CREATE INDEX recipe_collection_members_user ON recipe_collection_members(user_id, recipe_collection_id);
ALTER TABLE cookbook_invitations RENAME TO recipe_collection_invitations;
ALTER TABLE recipe_collection_invitations RENAME COLUMN cookbook_id TO recipe_collection_id;
DROP INDEX cookbook_invitations_expiry;
CREATE INDEX recipe_collection_invitations_expiry ON recipe_collection_invitations(expires_at);

-- +goose Down
DROP INDEX recipe_collection_invitations_expiry;
ALTER TABLE recipe_collection_invitations RENAME COLUMN recipe_collection_id TO cookbook_id;
ALTER TABLE recipe_collection_invitations RENAME TO cookbook_invitations;
CREATE INDEX cookbook_invitations_expiry ON cookbook_invitations(expires_at);
DROP INDEX recipe_collection_members_user;
ALTER TABLE recipe_collection_members RENAME COLUMN recipe_collection_id TO cookbook_id;
ALTER TABLE recipe_collection_members RENAME TO cookbook_members;
CREATE INDEX cookbook_members_user ON cookbook_members(user_id, cookbook_id);
