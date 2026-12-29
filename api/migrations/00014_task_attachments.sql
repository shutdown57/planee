-- +goose Up
-- Files are kept in the database so that a backup, a rollback and a deletion always include them.
CREATE TABLE task_attachments (
    id text PRIMARY KEY,
    task_id text NOT NULL REFERENCES tasks(id),
    created_by text NOT NULL REFERENCES users(id),
    name text NOT NULL CHECK (name <> ''),
    media_type text NOT NULL,
    size integer NOT NULL CHECK (size BETWEEN 1 AND 10485760),
    content bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (octet_length(content) = size)
);
CREATE INDEX task_attachments_by_task ON task_attachments(task_id, created_at, id);
-- Most of these formats are already compressed.
ALTER TABLE task_attachments ALTER COLUMN content SET STORAGE EXTERNAL;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM task_attachments) THEN
        RAISE EXCEPTION 'Cannot remove task attachments with saved files';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE task_attachments;
