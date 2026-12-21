-- +goose Up
CREATE TABLE platform_admins (
    user_id text PRIMARY KEY REFERENCES users(id),
    granted_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE platform_admin_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id text NOT NULL REFERENCES users(id),
    action text NOT NULL CHECK (action IN ('grant', 'revoke')),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE platform_admin_events, platform_admins;
