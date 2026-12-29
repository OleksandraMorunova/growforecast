-- +goose Up
ALTER TABLE ops_admins ADD COLUMN last_totp_step bigint;
-- +goose Down
ALTER TABLE ops_admins DROP COLUMN last_totp_step;
