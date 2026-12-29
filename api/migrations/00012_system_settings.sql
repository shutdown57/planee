-- +goose Up
-- One row. Platform Admins edit it in the web app, so a change needs no access to the server.
CREATE TABLE system_settings (
    id boolean PRIMARY KEY DEFAULT true CHECK (id),
    version integer NOT NULL DEFAULT 1,
    -- Empty means the address Planee was installed with.
    public_address text NOT NULL DEFAULT '',
    sso_enabled boolean NOT NULL DEFAULT false,
    sso_issuer text NOT NULL DEFAULT '',
    sso_client_id text NOT NULL DEFAULT '',
    -- Encrypted with SETTINGS_KEY, which is not in the database.
    sso_client_secret bytea NOT NULL DEFAULT '',
    trusted_proxies text[] NOT NULL DEFAULT '{}'
);
INSERT INTO system_settings DEFAULT VALUES;
-- Changes to the settings are about no particular account.
ALTER TABLE platform_admin_events ALTER COLUMN user_id DROP NOT NULL,
    DROP CONSTRAINT platform_admin_events_action_check,
    ADD CONSTRAINT platform_admin_events_action_check
        CHECK (action IN ('grant', 'revoke', 'suspend', 'reactivate', 'sign_out', 'password_reset', 'delete_workspace',
            'public_address', 'sso_on', 'sso_off', 'trusted_proxies', 'settings_reset')),
    ADD CONSTRAINT platform_admin_events_subject_check CHECK (user_id IS NOT NULL OR subject IS NOT NULL);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM platform_admin_events WHERE user_id IS NULL) THEN
        RAISE EXCEPTION 'Cannot remove system settings with recorded changes';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE platform_admin_events DROP CONSTRAINT platform_admin_events_subject_check,
    DROP CONSTRAINT platform_admin_events_action_check,
    ADD CONSTRAINT platform_admin_events_action_check
        CHECK (action IN ('grant', 'revoke', 'suspend', 'reactivate', 'sign_out', 'password_reset', 'delete_workspace')),
    ALTER COLUMN user_id SET NOT NULL;
DROP TABLE system_settings;
