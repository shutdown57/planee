-- name: CreateProject :one
INSERT INTO projects (id, workspace_id, name, description) VALUES ($1,$2,$3,$4) RETURNING *;
-- name: GetProject :one
SELECT * FROM projects WHERE id = $1 AND workspace_id = $2;
-- name: ProjectAccess :one
SELECT sqlc.embed(p), m.role FROM projects p
JOIN project_members m ON m.project_id = p.id AND m.workspace_id = p.workspace_id
JOIN workspace_members w ON w.workspace_id = m.workspace_id AND w.user_id = m.user_id
WHERE p.id = sqlc.arg(project_id) AND p.workspace_id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(user_id);
-- name: LockProject :one
SELECT * FROM projects WHERE id = $1 AND workspace_id = $2 FOR UPDATE;
-- name: ListProjects :many
SELECT p.*, m.role FROM projects p JOIN project_members m ON m.project_id = p.id
WHERE p.workspace_id = $1 AND m.user_id = $2 ORDER BY p.archived, p.name, p.id;
-- name: UpdateProject :one
UPDATE projects SET name = $3, description = $4, archived = $5
WHERE id = $1 AND workspace_id = $2 RETURNING *;
-- name: ListTasks :many
SELECT * FROM tasks WHERE project_id = $1 ORDER BY status, rank, id;
-- name: MyTasks :many
SELECT t.*, p.name AS project_name, p.workspace_id, w.name AS workspace_name
FROM tasks t JOIN projects p ON p.id = t.project_id
JOIN workspaces w ON w.id = p.workspace_id
JOIN project_members m ON m.project_id = p.id AND m.workspace_id = p.workspace_id AND m.user_id = t.assignee_id
WHERE t.assignee_id = sqlc.arg(assignee_id) AND NOT t.archived AND NOT p.archived
AND (sqlc.narg(workspace_id)::text IS NULL OR p.workspace_id = sqlc.narg(workspace_id)::text)
ORDER BY t.finish_date NULLS LAST, t.id;
-- name: SearchTasks :many
SELECT t.*, p.name AS project_name, p.workspace_id FROM tasks t JOIN projects p ON p.id = t.project_id
JOIN project_members m ON m.project_id = p.id
WHERE m.user_id = $1 AND p.workspace_id = $2 AND NOT t.archived AND NOT p.archived AND
(strpos(lower(t.title), lower(sqlc.arg(term)::text)) > 0 OR strpos(lower(t.description), lower(sqlc.arg(term)::text)) > 0)
ORDER BY t.updated_at DESC, t.id LIMIT 50;
-- name: GetTask :one
SELECT * FROM tasks WHERE id = $1 AND project_id = $2;
-- name: CreateTask :one
INSERT INTO tasks (id, project_id, created_by, title, description, status, priority, assignee_id, labels, start_date, finish_date, rank)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,
        (SELECT COALESCE(MAX(t.rank), 0) + 1 FROM tasks t WHERE t.project_id = $2 AND t.status = $6)) RETURNING *;
-- name: UpdateTask :one
UPDATE tasks AS current_task SET title = $3, description = $4, status = $5, priority = $6, assignee_id = $7,
labels = $8, start_date = $9, finish_date = $10, archived = $11, version = version + 1,
rank = CASE WHEN status = $5 THEN rank ELSE
(SELECT COALESCE(MAX(t.rank), 0) + 1 FROM tasks t WHERE t.project_id = $2 AND t.status = $5) END, updated_at = now()
WHERE current_task.id = $1 AND current_task.project_id = $2 AND current_task.version = sqlc.arg(expected_version) RETURNING *;
-- name: MoveTask :one
UPDATE tasks SET status = $3, rank = $4, version = version + 1, updated_at = now()
WHERE id = $1 AND project_id = $2 AND version = sqlc.arg(expected_version) AND NOT archived RETURNING *;
-- name: ColumnRanks :many
SELECT id, rank FROM tasks WHERE project_id = $1 AND status = $2 AND NOT archived ORDER BY rank, id;
-- name: SetTaskRanks :exec
UPDATE tasks AS t SET rank = o.rank
FROM (SELECT unnest(sqlc.arg(ids)::text[]) AS id, unnest(sqlc.arg(ranks)::bigint[]) AS rank) o
WHERE t.id = o.id AND t.project_id = sqlc.arg(project_id);
-- name: ClearProjectAssignments :exec
UPDATE tasks SET assignee_id = NULL, version = version + 1, updated_at = now() WHERE project_id = $1 AND assignee_id = $2;
-- name: ClearWorkspaceAssignments :exec
UPDATE tasks t SET assignee_id = NULL, version = t.version + 1, updated_at = now()
FROM projects p WHERE p.id = t.project_id AND p.workspace_id = $1 AND t.assignee_id = $2;
-- name: CreateEntry :exec
INSERT INTO task_entries (task_id, actor_id, kind, body) VALUES ($1,$2,$3,$4);
-- name: ListEntries :many
SELECT e.id, e.actor_id, u.name AS actor_name, e.kind, e.body, e.created_at
FROM task_entries e JOIN users u ON u.id = e.actor_id
WHERE e.task_id = $1 ORDER BY e.id DESC LIMIT 100;
-- name: ListDependencies :many
SELECT * FROM dependencies WHERE project_id = $1 ORDER BY predecessor_id, successor_id;
-- name: WouldCycle :one
WITH RECURSIVE reachable(task_id) AS (
 SELECT sqlc.arg(successor_id)::text
 UNION
 SELECT d.successor_id FROM dependencies d JOIN reachable r ON d.predecessor_id = r.task_id
 WHERE d.project_id = sqlc.arg(project_id)
)
SELECT EXISTS (SELECT 1 FROM reachable WHERE task_id = sqlc.arg(predecessor_id)::text);
-- name: AddDependency :exec
INSERT INTO dependencies (project_id, predecessor_id, successor_id) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING;
-- name: DeleteDependency :exec
DELETE FROM dependencies WHERE project_id = $1 AND predecessor_id = $2 AND successor_id = $3;
-- name: ListMilestones :many
SELECT * FROM milestones WHERE project_id = $1 ORDER BY date,id;
-- name: CreateMilestone :one
INSERT INTO milestones (id, project_id, title, date) VALUES ($1,$2,$3,$4) RETURNING *;
-- name: UpdateMilestone :one
UPDATE milestones SET title = $3, date = $4 WHERE id = $1 AND project_id = $2 RETURNING *;
-- name: DeleteMilestone :execrows
DELETE FROM milestones WHERE id = $1 AND project_id = $2;
-- name: DeleteTaskNotifications :exec
DELETE FROM notifications WHERE workspace_id = $1 AND link = $2;
-- name: DeleteTaskHistory :exec
DELETE FROM task_status_history WHERE project_id = $1 AND task_id = $2;
-- name: DeleteTaskEntries :exec
DELETE FROM task_entries WHERE task_id = $1;
-- name: DeleteTaskDependencies :exec
DELETE FROM dependencies WHERE project_id = $1 AND (predecessor_id = sqlc.arg(task_id) OR successor_id = sqlc.arg(task_id));
-- name: DeleteTask :exec
DELETE FROM tasks WHERE id = $1 AND project_id = $2;
-- name: CreateAttachment :one
INSERT INTO task_attachments (id, task_id, created_by, name, media_type, size, content) VALUES ($1,$2,$3,$4,$5,$6,$7)
RETURNING id, name, media_type, size, created_by, created_at;
-- name: CountAttachments :one
SELECT count(*) FROM task_attachments WHERE task_id = $1;
-- name: ListAttachments :many
SELECT a.id, a.name, a.media_type, a.size, a.created_by, u.name AS actor_name, a.created_at
FROM task_attachments a JOIN users u ON u.id = a.created_by
WHERE a.task_id = $1 ORDER BY a.created_at, a.id;
-- name: GetAttachment :one
SELECT a.id, a.name, a.media_type, a.size, a.content
FROM task_attachments a JOIN tasks t ON t.id = a.task_id
WHERE a.id = $1 AND a.task_id = $2 AND t.project_id = $3;
-- name: AttachmentOwner :one
SELECT a.name, a.created_by FROM task_attachments a JOIN tasks t ON t.id = a.task_id
WHERE a.id = $1 AND a.task_id = $2 AND t.project_id = $3;
-- name: DeleteAttachment :exec
DELETE FROM task_attachments WHERE id = $1;
-- name: DeleteTaskAttachments :exec
DELETE FROM task_attachments WHERE task_id = $1;
