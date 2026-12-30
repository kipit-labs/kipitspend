-- +goose Up
-- The person's id at kipitid, which their avatar is drawn from; '' for none. Those synced before get theirs at start
-- (FillAvatars), where the provider is known to be kipitid: here an identity's issuer may be any other.
ALTER TABLE users ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN avatar_id;
