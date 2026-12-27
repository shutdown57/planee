-- name: CreateAgentUser :exec
INSERT INTO users (id, email, name, password_hash, kind)
VALUES ($1, $1 || '@agents.invalid', $2, '', 'agent');

-- name: RegisterAgent :exec
INSERT INTO agents (user_id, workspace_id, create_projects) VALUES ($1, $2, $3);

-- name: WorkspaceAgents :many
SELECT u.id, u.name, a.create_projects, a.expires_at,
       (m.user_id IS NOT NULL)::boolean AS workspace_member
FROM agents a JOIN users u ON u.id = a.user_id
LEFT JOIN workspace_members m ON m.workspace_id = a.workspace_id AND m.user_id = a.user_id
WHERE a.workspace_id = $1 ORDER BY u.name, u.id;

-- name: AgentInWorkspace :one
SELECT u.id FROM agents a JOIN users u ON u.id = a.user_id
JOIN workspace_members m ON m.workspace_id = a.workspace_id AND m.user_id = a.user_id
WHERE a.workspace_id = $1 AND a.user_id = $2;

-- name: UpdateAgent :execrows
UPDATE agents SET create_projects = $3 WHERE workspace_id = $1 AND user_id = $2;

-- name: RotateAgentToken :one
UPDATE agents SET token_hash = $3, expires_at = now() + interval '90 days'
WHERE workspace_id = $1 AND user_id = $2 RETURNING expires_at;

-- name: RevokeAgentToken :execrows
UPDATE agents SET token_hash = NULL, expires_at = NULL WHERE workspace_id = $1 AND user_id = $2;

-- name: AgentByToken :one
SELECT u.id, u.name, a.workspace_id, w.name AS workspace_name, a.create_projects
FROM agents a JOIN users u ON u.id = a.user_id
JOIN workspaces w ON w.id = a.workspace_id
JOIN workspace_members m ON m.workspace_id = a.workspace_id AND m.user_id = a.user_id
WHERE a.token_hash = $1 AND a.expires_at > now() AND u.kind = 'agent';

-- name: GetAgentReceipt :one
SELECT fingerprint, response FROM agent_receipts
WHERE agent_id = $1 AND operation = $2 AND scope_id = $3 AND request_key = $4;

-- name: SaveAgentReceipt :exec
INSERT INTO agent_receipts (agent_id, operation, scope_id, request_key, fingerprint, response)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListAgentProjects :many
SELECT p.*, m.role FROM projects p JOIN project_members m ON m.project_id = p.id
WHERE p.workspace_id = $1 AND m.user_id = $2 AND NOT p.archived AND p.id > $3
ORDER BY p.id LIMIT $4;

-- name: ListAgentTasks :many
SELECT id, title, left(description, 400)::text AS description_excerpt, status, priority, assignee_id, version,
       labels, start_date, finish_date, rank, archived, created_at, completed_at
FROM tasks WHERE project_id = sqlc.arg(project_id) AND id > sqlc.arg(after_id)
AND (sqlc.arg(archive_filter)::text = 'all' OR archived = (sqlc.arg(archive_filter)::text = 'archived'))
AND (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter))
AND (sqlc.arg(assignee_filter)::text = '' OR coalesce(assignee_id, 'unassigned') = sqlc.arg(assignee_filter))
AND (sqlc.arg(search)::text = '' OR strpos(lower(title || ' ' || description), lower(sqlc.arg(search))) > 0)
ORDER BY id LIMIT sqlc.arg(page_size);

-- name: SetProjectLead :one
UPDATE projects SET lead_id = $3 WHERE workspace_id = $1 AND id = $2 RETURNING *;

-- name: AvailableProjectAgents :many
SELECT u.id, u.name
FROM agents a JOIN users u ON u.id = a.user_id
JOIN workspace_members w ON w.workspace_id = a.workspace_id AND w.user_id = a.user_id
WHERE a.workspace_id = $1
AND NOT EXISTS (SELECT 1 FROM project_members p WHERE p.project_id = $2 AND p.user_id = a.user_id)
ORDER BY u.name, u.id;

-- name: ClaimAgentTask :one
UPDATE tasks SET assignee_id = $3, version = version + 1, updated_at = now()
WHERE project_id = $1 AND id = $2 AND assignee_id IS NULL AND NOT archived AND status <> 'done'
RETURNING *;

-- name: UpdateAgentTaskStatus :one
UPDATE tasks AS current_task SET status = $3, version = version + 1, updated_at = now(),
rank = CASE WHEN status = $3 THEN rank ELSE
(SELECT COALESCE(MAX(t.rank), 0) + 1 FROM tasks t WHERE t.project_id = $1 AND t.status = $3) END
WHERE current_task.project_id = $1 AND current_task.id = $2 AND current_task.version = sqlc.arg(expected_version)
  AND current_task.assignee_id = sqlc.arg(assignee_id) AND NOT current_task.archived
RETURNING *;

-- name: ProjectAgentGrants :one
SELECT agent_grants FROM project_members WHERE project_id = $1 AND user_id = $2;

-- name: SetProjectAgentGrants :execrows
UPDATE project_members SET agent_grants = $3 WHERE project_id = $1 AND user_id = $2;

-- name: BumpProjectRevision :one
UPDATE projects SET revision = revision + 1 WHERE id = $1 RETURNING revision;

-- name: ProjectConversation :one
SELECT * FROM conversations WHERE workspace_id = $1 AND project_id = $2;

-- name: RevokeProjectMemberInvites :exec
UPDATE invitations SET revoked_at = now()
WHERE project_id = $1 AND email = (SELECT email FROM users WHERE users.id = $2)
AND accepted_at IS NULL AND revoked_at IS NULL;

-- name: ProjectMemberKind :one
SELECT u.kind FROM project_members m JOIN users u ON u.id = m.user_id
WHERE m.project_id = $1 AND m.user_id = $2;

-- name: AgentInviteDelivery :exec
UPDATE agent_receipts SET response = jsonb_set(response, '{delivery}', to_jsonb(sqlc.arg(delivery)::text))
WHERE agent_id = $1 AND operation = $2 AND scope_id = $3 AND request_key = $4;

-- name: AgentBoardCards :many
SELECT * FROM tasks
WHERE project_id = sqlc.arg(project_id) AND status = sqlc.arg(status) AND NOT archived
AND (rank, id) > (sqlc.arg(after_rank)::bigint, sqlc.arg(after_id)::text)
ORDER BY rank, id LIMIT sqlc.arg(page_size);

-- name: AgentDependencyPage :many
SELECT d.predecessor_id, d.successor_id,
       (NOT p.archived AND NOT s.archived AND p.finish_date IS NOT NULL AND s.start_date IS NOT NULL AND s.start_date <= p.finish_date)::boolean AS date_conflict
FROM dependencies d
JOIN tasks p ON p.id = d.predecessor_id
JOIN tasks s ON s.id = d.successor_id
WHERE d.project_id = sqlc.arg(project_id)
AND (d.predecessor_id, d.successor_id) > (sqlc.arg(after_predecessor)::text, sqlc.arg(after_successor)::text)
ORDER BY d.predecessor_id, d.successor_id LIMIT sqlc.arg(page_size);

-- name: AgentMilestonePage :many
SELECT * FROM milestones WHERE project_id = $1 AND id > $2 ORDER BY id LIMIT $3;

-- name: AgentPeoplePage :many
SELECT u.id, u.name, u.kind, m.role FROM project_members m JOIN users u ON u.id = m.user_id
WHERE m.project_id = $1 AND m.user_id > $2 ORDER BY m.user_id LIMIT $3;

-- name: AgentInvitationPage :many
SELECT id, email, role, expires_at FROM invitations
WHERE workspace_id = $1 AND project_id = $2 AND id > $3 AND role = 'contributor'
AND accepted_at IS NULL AND revoked_at IS NULL
ORDER BY id LIMIT $4;

-- name: AgentAuditPage :many
SELECT e.id, e.actor_id, u.name AS actor_name, e.action, e.subject, e.created_at
FROM audit_events e LEFT JOIN users u ON u.id = e.actor_id
WHERE e.workspace_id = sqlc.arg(workspace_id) AND e.project_id = sqlc.arg(project_id)
AND (sqlc.arg(before_id)::bigint = 0 OR e.id < sqlc.arg(before_id))
ORDER BY e.id DESC LIMIT sqlc.arg(page_size);

-- name: AgentTaskEntryPage :many
SELECT e.id, e.actor_id, u.name AS actor_name, e.kind, e.body, e.created_at
FROM task_entries e JOIN users u ON u.id = e.actor_id
WHERE e.task_id = sqlc.arg(task_id) AND (sqlc.arg(before_id)::bigint = 0 OR e.id < sqlc.arg(before_id))
ORDER BY e.id DESC LIMIT sqlc.arg(page_size);

-- name: AgentProjectMessages :many
SELECT m.sequence, m.sender_id, u.name AS sender_name, m.body, m.created_at
FROM messages m JOIN users u ON u.id = m.sender_id
WHERE m.conversation_id = sqlc.arg(conversation_id)
AND (sqlc.arg(before_sequence)::bigint = 0 OR m.sequence < sqlc.arg(before_sequence))
ORDER BY m.sequence DESC LIMIT sqlc.arg(page_size);

-- name: UserKind :one
SELECT kind FROM users WHERE id = $1;
