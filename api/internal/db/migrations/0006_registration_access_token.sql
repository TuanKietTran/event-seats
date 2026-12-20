-- +goose Up
-- Hash of the per-registration access token returned once at signup. Nullable:
-- registrations created before this migration have no token and can only be
-- read by an admin.
ALTER TABLE registrations ADD COLUMN access_token_hash BYTEA;

-- +goose Down
ALTER TABLE registrations DROP COLUMN access_token_hash;
