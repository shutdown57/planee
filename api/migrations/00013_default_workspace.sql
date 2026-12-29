-- +goose Up
-- The workspace a person opens after signing in. It can name one they no longer have access to, so readers check access.
ALTER TABLE users ADD COLUMN default_workspace_id text REFERENCES workspaces(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN default_workspace_id;
