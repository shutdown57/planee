-- +goose Up
ALTER TABLE projects ADD COLUMN revision bigint NOT NULL DEFAULT 1;
ALTER TABLE project_members ADD COLUMN agent_grants text[] NOT NULL DEFAULT '{}'
    CHECK (agent_grants <@ ARRAY['tasks', 'settings', 'chat', 'invitations', 'membership', 'audit']::text[]);

-- Retire invitations if their agent loses the project authority that issued them.
-- +goose StatementBegin
CREATE FUNCTION revoke_agent_project_invites() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT ('invitations' = ANY(OLD.agent_grants)) THEN
        RETURN NULL;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF NEW.role = 'manager' AND 'invitations' = ANY(NEW.agent_grants) THEN
            RETURN NULL;
        END IF;
    END IF;
    UPDATE invitations SET revoked_at = now()
    WHERE workspace_id = OLD.workspace_id AND project_id = OLD.project_id AND created_by = OLD.user_id
    AND accepted_at IS NULL AND revoked_at IS NULL;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER project_agent_invite_authority
AFTER UPDATE OF role, agent_grants OR DELETE ON project_members
FOR EACH ROW EXECUTE FUNCTION revoke_agent_project_invites();

-- +goose Down
DROP TRIGGER project_agent_invite_authority ON project_members;
DROP FUNCTION revoke_agent_project_invites();
ALTER TABLE project_members DROP COLUMN agent_grants;
ALTER TABLE projects DROP COLUMN revision;
