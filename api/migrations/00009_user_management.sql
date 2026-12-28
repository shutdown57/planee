-- +goose Up
ALTER TABLE users ADD COLUMN suspended_at timestamptz, ADD COLUMN last_sign_in_at timestamptz;
-- A missing actor is the operator CLI.
ALTER TABLE platform_admin_events ADD COLUMN actor_id text REFERENCES users(id),
    DROP CONSTRAINT platform_admin_events_action_check,
    ADD CONSTRAINT platform_admin_events_action_check
        CHECK (action IN ('grant', 'revoke', 'suspend', 'reactivate', 'sign_out', 'password_reset'));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE suspended_at IS NOT NULL)
        OR EXISTS (SELECT 1 FROM platform_admin_events WHERE action NOT IN ('grant', 'revoke')) THEN
        RAISE EXCEPTION 'Cannot remove user management with suspended accounts or recorded actions';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE platform_admin_events DROP CONSTRAINT platform_admin_events_action_check,
    ADD CONSTRAINT platform_admin_events_action_check CHECK (action IN ('grant', 'revoke')),
    DROP COLUMN actor_id;
ALTER TABLE users DROP COLUMN last_sign_in_at, DROP COLUMN suspended_at;
