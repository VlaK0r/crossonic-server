-- +migrate Up
ALTER TABLE users ADD COLUMN is_admin boolean NOT NULL DEFAULT false;

-- Preserve the existing single-user setup as its server administrator.
-- Multi-user installations must assign administrators explicitly via the admin CLI.
UPDATE users SET is_admin = TRUE WHERE (SELECT COUNT(*) FROM users) = 1;

-- +migrate Down
ALTER TABLE users DROP COLUMN is_admin;
