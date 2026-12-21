-- +goose Up
ALTER TABLE users ADD COLUMN kind text NOT NULL DEFAULT 'human' CHECK (kind IN ('human', 'agent'));

CREATE TABLE agents (
    user_id text PRIMARY KEY REFERENCES users(id),
    workspace_id text NOT NULL REFERENCES workspaces(id),
    create_projects boolean NOT NULL DEFAULT false,
    token_hash text UNIQUE,
    expires_at timestamptz,
    CHECK ((token_hash IS NULL) = (expires_at IS NULL))
);
CREATE INDEX agents_workspace ON agents(workspace_id, user_id);

ALTER TABLE projects ADD COLUMN lead_id text;
ALTER TABLE projects ADD CONSTRAINT projects_lead_member FOREIGN KEY (id, lead_id)
    REFERENCES project_members(project_id, user_id) ON DELETE SET NULL (lead_id);

CREATE TABLE agent_receipts (
    agent_id text NOT NULL REFERENCES agents(user_id),
    operation text NOT NULL,
    scope_id text NOT NULL,
    request_key text NOT NULL,
    fingerprint text NOT NULL,
    response jsonb NOT NULL,
    PRIMARY KEY (agent_id, operation, scope_id, request_key)
);

-- +goose Down
DROP TABLE agent_receipts;
ALTER TABLE projects DROP COLUMN lead_id;
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM agents) THEN
        RAISE EXCEPTION 'Cannot remove agent identities with recorded activity';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE agents;
ALTER TABLE users DROP COLUMN kind;
