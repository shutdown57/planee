-- name: CreateUser :exec
INSERT INTO users (id, email, name, password_hash) VALUES ($1, $2, $3, $4);
-- name: UserByEmail :one
SELECT * FROM users WHERE email = $1 AND kind = 'human';
-- name: SessionUser :one
SELECT u.id, u.email, u.name,
EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = u.id) AS platform_admin,
(u.sso_subject IS NOT NULL)::boolean AS sso_connected, u.default_workspace_id
FROM users u JOIN sessions s ON s.user_id = u.id
WHERE s.token_hash = $1 AND s.expires_at > now() AND u.kind = 'human' AND u.suspended_at IS NULL;
-- name: CreateSession :exec
WITH signed_in AS (UPDATE users SET last_sign_in_at = now() WHERE id = $2)
INSERT INTO sessions (token_hash, user_id, sso_sid, sso_id_token, expires_at) VALUES ($1, $2, $3, $4, now() + interval '7 days');
-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;
-- name: EndSession :one
DELETE FROM sessions WHERE token_hash = $1 RETURNING sso_sid, sso_id_token;
-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;
-- name: CreatePasswordReset :exec
INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, now() + interval '30 minutes');
-- name: ConsumePasswordReset :one
DELETE FROM password_resets WHERE token_hash = $1 AND expires_at > now() RETURNING user_id;
-- name: SetPassword :one
UPDATE users SET password_hash = $2 WHERE id = $1 RETURNING email;
-- name: DeleteUserResets :exec
DELETE FROM password_resets WHERE user_id = $1;
-- name: CreateWorkspace :exec
INSERT INTO workspaces (id, name) VALUES ($1, $2);
-- name: LockWorkspace :one
SELECT id FROM workspaces WHERE id = $1 FOR UPDATE;
-- name: MyWorkspaces :many
SELECT w.id, w.name, m.role
FROM workspaces w
LEFT JOIN workspace_members m ON m.workspace_id = w.id AND m.user_id = sqlc.arg(user_id)
WHERE m.user_id IS NOT NULL OR EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = sqlc.arg(user_id))
ORDER BY (m.user_id IS NULL), w.name, w.id;
-- name: SetDefaultWorkspace :exec
UPDATE users SET default_workspace_id = $2 WHERE id = $1;
-- name: WorkspaceAccess :one
SELECT m.role, EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = sqlc.arg(user_id)) AS platform_admin
FROM workspaces w
LEFT JOIN workspace_members m ON m.workspace_id = w.id AND m.user_id = sqlc.arg(user_id)
WHERE w.id = sqlc.arg(workspace_id);
-- name: WorkspaceOwner :one
SELECT user_id FROM workspace_members WHERE workspace_id = $1 AND role = 'owner';
-- name: WorkspaceRole :one
SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2;
-- name: WorkspacePeople :many
SELECT u.id, u.name, (CASE WHEN u.kind = 'agent' THEN '' ELSE u.email END)::text AS email, u.kind, m.role FROM users u JOIN workspace_members m ON m.user_id = u.id
WHERE m.workspace_id = $1 ORDER BY u.name, u.id;
-- name: AddWorkspaceMember :exec
INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING;
-- name: SetWorkspaceRole :execrows
UPDATE workspace_members SET role = $3 WHERE workspace_id = $1 AND user_id = $2;
-- name: DeleteWorkspaceMember :execrows
DELETE FROM workspace_members WHERE workspace_id = $1 AND user_id = $2 AND role <> 'owner';
-- name: ProjectRole :one
SELECT m.role FROM project_members m JOIN workspace_members w
ON w.workspace_id = m.workspace_id AND w.user_id = m.user_id
WHERE m.project_id = $1 AND m.user_id = $2;
-- name: ProjectPeople :many
SELECT u.id, u.name, (CASE WHEN u.kind = 'agent' THEN '' ELSE u.email END)::text AS email, u.kind, m.role, m.agent_grants FROM users u JOIN project_members m ON m.user_id = u.id
WHERE m.project_id = $1 ORDER BY u.name, u.id;
-- name: AddProjectMember :exec
INSERT INTO project_members (project_id, workspace_id, user_id, role) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING;
-- name: SetProjectRole :execrows
UPDATE project_members SET role = $3,
agent_grants = CASE WHEN $3 = 'contributor' THEN ARRAY(SELECT unnest(agent_grants) INTERSECT SELECT unnest(ARRAY['tasks', 'chat']::text[])) ELSE agent_grants END
WHERE project_id = $1 AND user_id = $2;
-- name: DeleteProjectMember :execrows
DELETE FROM project_members WHERE project_id = $1 AND user_id = $2;
-- name: CountProjectManagers :one
SELECT count(*) FROM project_members WHERE project_id = $1 AND role = 'manager';
-- name: CreateInvite :exec
INSERT INTO invitations (id, workspace_id, project_id, email, role, token_hash, created_by, expires_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,now() + interval '7 days');
-- name: InviteByToken :one
SELECT * FROM invitations WHERE token_hash = $1 AND expires_at > now()
AND accepted_at IS NULL AND revoked_at IS NULL;
-- name: LockInvite :one
SELECT * FROM invitations WHERE token_hash = $1 AND expires_at > now()
AND accepted_at IS NULL AND revoked_at IS NULL FOR UPDATE;
-- name: ClaimInvite :exec
UPDATE invitations SET accepted_at = now() WHERE id = $1;
-- name: InviteByID :one
SELECT * FROM invitations WHERE id = $1 AND workspace_id = $2
AND project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::text AND accepted_at IS NULL AND revoked_at IS NULL;
-- name: PendingInvites :many
SELECT id, email, role, expires_at FROM invitations WHERE workspace_id = $1
AND project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::text AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY expires_at DESC;
-- name: RotateInvite :execrows
UPDATE invitations SET token_hash = $2, expires_at = now() + interval '7 days'
WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL;
-- name: RevokeInvite :execrows
UPDATE invitations SET revoked_at = now() WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL;
-- name: RevokeInvitesForMember :exec
UPDATE invitations AS i SET revoked_at = now() WHERE i.workspace_id = $1 AND i.email =
(SELECT u.email FROM users u WHERE u.id = sqlc.arg(user_id)) AND accepted_at IS NULL AND revoked_at IS NULL;
-- name: Audit :exec
INSERT INTO audit_events (workspace_id, project_id, actor_id, action, subject) VALUES ($1,$2,$3,$4,$5);
-- name: AuditList :many
SELECT e.id, e.actor_id, u.name AS actor_name, e.action, e.subject, e.created_at
FROM audit_events e LEFT JOIN users u ON u.id = e.actor_id
WHERE e.workspace_id = $1 AND e.project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::text
ORDER BY e.id DESC LIMIT 100;
-- name: RecoveryProjects :many
SELECT p.id FROM projects p WHERE p.workspace_id = $1
AND NOT EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = p.id AND m.role = 'manager')
ORDER BY p.id;
-- name: UpdateWorkspaceName :one
UPDATE workspaces SET name = $2 WHERE id = $1 RETURNING *;
-- name: WorkspaceName :one
SELECT name FROM workspaces WHERE id = $1;
-- name: LockUserByEmail :one
SELECT * FROM users WHERE email = $1 AND kind = 'human' FOR UPDATE;
