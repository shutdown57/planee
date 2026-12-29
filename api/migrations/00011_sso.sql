-- +goose Up
-- The identity provider's permanent user ID. Email addresses can change, so they never identify an SSO account.
ALTER TABLE users ADD COLUMN sso_subject text UNIQUE;
-- The provider ends sessions by its own session ID. Signing out there needs the ID token.
ALTER TABLE sessions ADD COLUMN sso_sid text, ADD COLUMN sso_id_token text;
CREATE INDEX sessions_by_sso_sid ON sessions(sso_sid) WHERE sso_sid IS NOT NULL;
-- Sign-ins that are waiting for the provider to send the browser back.
CREATE TABLE sso_logins (
    state_hash text PRIMARY KEY,
    browser_hash text NOT NULL,
    nonce text NOT NULL,
    verifier text NOT NULL,
    next text NOT NULL,
    silent boolean NOT NULL,
    -- Set when a signed-in person connects their account.
    session_hash text,
    expires_at timestamptz NOT NULL
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE kind = 'human' AND password_hash = '') THEN
        RAISE EXCEPTION 'Cannot remove SSO while accounts without a password exist';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE sso_logins;
DROP INDEX sessions_by_sso_sid;
ALTER TABLE sessions DROP COLUMN sso_id_token, DROP COLUMN sso_sid;
ALTER TABLE users DROP COLUMN sso_subject;
