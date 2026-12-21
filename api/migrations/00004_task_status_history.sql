-- +goose Up
CREATE TABLE task_status_history (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id text NOT NULL,
    task_id text NOT NULL,
    actor_id text REFERENCES users(id),
    kind text NOT NULL CHECK (kind IN ('snapshot', 'created', 'changed')),
    previous_status text CHECK (previous_status IN ('todo', 'progress', 'blocked', 'done')),
    status text NOT NULL CHECK (status IN ('todo', 'progress', 'blocked', 'done')),
    previous_archived boolean,
    archived boolean NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    FOREIGN KEY (task_id, project_id) REFERENCES tasks(id, project_id),
    CHECK ((kind = 'snapshot') = (actor_id IS NULL)),
    CHECK (CASE WHEN kind = 'changed' THEN
        previous_status IS NOT NULL AND previous_archived IS NOT NULL
        AND (previous_status <> status OR previous_archived <> archived)
        ELSE previous_status IS NULL AND previous_archived IS NULL END)
);

INSERT INTO task_status_history (project_id, task_id, kind, status, archived, recorded_at)
SELECT project_id, id, 'snapshot', status, archived, statement_timestamp() FROM tasks;

CREATE INDEX task_status_history_by_task ON task_status_history(project_id, task_id, id DESC);

-- +goose Down
DROP TABLE task_status_history;
