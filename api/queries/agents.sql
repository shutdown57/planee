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
       labels, start_date, finish_date
FROM tasks WHERE project_id = $1 AND NOT archived AND id > $2
ORDER BY id LIMIT $3;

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
