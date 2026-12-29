-- +goose Up
-- Deleting a workspace also deletes its own history, so the platform history keeps the name.
ALTER TABLE platform_admin_events ADD COLUMN subject text,
    DROP CONSTRAINT platform_admin_events_action_check,
    ADD CONSTRAINT platform_admin_events_action_check
        CHECK (action IN ('grant', 'revoke', 'suspend', 'reactivate', 'sign_out', 'password_reset', 'delete_workspace'));
-- Deleting a task checks both ends of its dependencies. The primary key only covers the predecessor.
CREATE INDEX dependencies_by_successor ON dependencies(successor_id, project_id);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM platform_admin_events WHERE action = 'delete_workspace') THEN
        RAISE EXCEPTION 'Cannot remove workspace deletion with recorded deletions';
    END IF;
END $$;
-- +goose StatementEnd
DROP INDEX dependencies_by_successor;
ALTER TABLE platform_admin_events DROP CONSTRAINT platform_admin_events_action_check,
    ADD CONSTRAINT platform_admin_events_action_check
        CHECK (action IN ('grant', 'revoke', 'suspend', 'reactivate', 'sign_out', 'password_reset')),
    DROP COLUMN subject;
