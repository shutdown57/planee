-- +goose Up
CREATE INDEX notifications_unread_chat ON notifications(user_id, conversation_id) WHERE read_at IS NULL;
CREATE INDEX audit_events_by_workspace ON audit_events(workspace_id, id DESC);
CREATE INDEX milestones_by_project ON milestones(project_id, date, id);

-- +goose Down
DROP INDEX milestones_by_project, audit_events_by_workspace, notifications_unread_chat;
