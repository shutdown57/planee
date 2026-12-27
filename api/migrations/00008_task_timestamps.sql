-- +goose Up
ALTER TABLE tasks ADD COLUMN created_at timestamptz, ADD COLUMN completed_at timestamptz;

WITH timestamps AS (
    SELECT t.id, coalesce(creation.created_at, history_creation.recorded_at) AS created_at,
           CASE
               WHEN t.status <> 'done' THEN NULL
               WHEN transition.status = 'done' THEN transition.recorded_at
               WHEN transition.status IS NULL AND snapshot.status = 'done' AND legacy.entered_done
                   THEN legacy.created_at
           END AS completed_at
    FROM tasks t
    LEFT JOIN LATERAL (
        SELECT e.created_at FROM task_entries e
        WHERE e.task_id = t.id AND e.actor_id = t.created_by
          AND e.kind = 'activity' AND e.body = 'Created the task'
        ORDER BY e.id LIMIT 1
    ) creation ON true
    LEFT JOIN LATERAL (
        SELECT h.recorded_at FROM task_status_history h
        WHERE h.project_id = t.project_id AND h.task_id = t.id AND h.kind = 'created'
        ORDER BY h.id LIMIT 1
    ) history_creation ON creation.created_at IS NULL
    LEFT JOIN LATERAL (
        SELECT h.status, h.recorded_at FROM task_status_history h
        WHERE h.project_id = t.project_id AND h.task_id = t.id
          AND (h.kind = 'created' OR (h.kind = 'changed' AND h.previous_status <> h.status))
        ORDER BY h.id DESC LIMIT 1
    ) transition ON t.status = 'done'
    LEFT JOIN LATERAL (
        SELECT h.status, h.recorded_at FROM task_status_history h
        WHERE h.project_id = t.project_id AND h.task_id = t.id AND h.kind = 'snapshot'
        ORDER BY h.id LIMIT 1
    ) snapshot ON t.status = 'done' AND transition.status IS NULL
    LEFT JOIN LATERAL (
        SELECT e.created_at, 'status to Done' = ANY(string_to_array(substr(e.body, 9), ', ')) AS entered_done
        FROM task_entries e
        WHERE e.task_id = t.id AND e.kind = 'activity' AND e.created_at <= snapshot.recorded_at
          AND (
              -- Older archive/restore messages could conceal a simultaneous status change.
              e.body IN ('Archived the task', 'Restored the task')
              OR (e.body LIKE 'Changed %' AND string_to_array(substr(e.body, 9), ', ')
                  && ARRAY['status to To do', 'status to In progress', 'status to Blocked', 'status to Done'])
          )
        ORDER BY e.id DESC LIMIT 1
    ) legacy ON snapshot.status = 'done'
)
UPDATE tasks t SET created_at = history.created_at, completed_at = history.completed_at
FROM timestamps history
WHERE t.id = history.id AND (history.created_at IS NOT NULL OR history.completed_at IS NOT NULL);

ALTER TABLE tasks ADD CONSTRAINT task_completion_requires_done
    CHECK (completed_at IS NULL OR status = 'done');

-- +goose StatementBegin
CREATE FUNCTION set_task_timestamps() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        NEW.created_at := clock_timestamp();
        NEW.completed_at := CASE WHEN NEW.status = 'done' THEN NEW.created_at END;
    ELSE
        NEW.created_at := OLD.created_at;
        NEW.completed_at := CASE
            WHEN NEW.status <> 'done' THEN NULL
            WHEN OLD.status <> 'done' THEN clock_timestamp()
            ELSE OLD.completed_at
        END;
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER task_timestamps BEFORE INSERT OR UPDATE OF status, created_at, completed_at ON tasks
FOR EACH ROW EXECUTE FUNCTION set_task_timestamps();

-- +goose Down
DROP TRIGGER task_timestamps ON tasks;
DROP FUNCTION set_task_timestamps();
ALTER TABLE tasks DROP CONSTRAINT task_completion_requires_done,
    DROP COLUMN completed_at, DROP COLUMN created_at;
