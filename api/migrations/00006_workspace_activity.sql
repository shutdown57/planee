-- +goose Up
CREATE INDEX task_entries_by_actor_date ON task_entries(actor_id, created_at);

-- +goose Down
DROP INDEX task_entries_by_actor_date;
