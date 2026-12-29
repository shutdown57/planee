-- name: DeleteWorkspaceNotifications :exec
DELETE FROM notifications WHERE workspace_id = $1;
-- name: DeleteWorkspaceReads :exec
DELETE FROM conversation_reads r USING conversations c WHERE c.id = r.conversation_id AND c.workspace_id = $1;
-- name: DeleteWorkspaceMessages :exec
DELETE FROM messages m USING conversations c WHERE c.id = m.conversation_id AND c.workspace_id = $1;
-- name: DeleteWorkspaceConversations :exec
DELETE FROM conversations WHERE workspace_id = $1;
-- name: DeleteWorkspaceInvitations :exec
DELETE FROM invitations WHERE workspace_id = $1;
-- name: DeleteWorkspaceAudit :exec
DELETE FROM audit_events WHERE workspace_id = $1;
-- name: DeleteWorkspaceStatusHistory :exec
DELETE FROM task_status_history h USING projects p WHERE p.id = h.project_id AND p.workspace_id = $1;
-- name: DeleteWorkspaceTaskEntries :exec
DELETE FROM task_entries e USING tasks t, projects p WHERE t.id = e.task_id AND p.id = t.project_id AND p.workspace_id = $1;
-- name: DeleteWorkspaceDependencies :exec
DELETE FROM dependencies d USING projects p WHERE p.id = d.project_id AND p.workspace_id = $1;
-- name: DeleteWorkspaceMilestones :exec
DELETE FROM milestones m USING projects p WHERE p.id = m.project_id AND p.workspace_id = $1;
-- name: DeleteWorkspaceAttachments :exec
DELETE FROM task_attachments a USING tasks t, projects p WHERE t.id = a.task_id AND p.id = t.project_id AND p.workspace_id = $1;
-- name: DeleteWorkspaceTasks :exec
DELETE FROM tasks t USING projects p WHERE p.id = t.project_id AND p.workspace_id = $1;
-- name: DeleteWorkspaceAgentReceipts :exec
DELETE FROM agent_receipts r USING agents a WHERE a.user_id = r.agent_id AND a.workspace_id = $1;
-- name: DeleteWorkspaceProjectMembers :exec
DELETE FROM project_members WHERE workspace_id = $1;
-- name: DeleteWorkspaceProjects :exec
DELETE FROM projects WHERE workspace_id = $1;
-- name: DeleteWorkspaceAgents :many
DELETE FROM agents WHERE workspace_id = $1 RETURNING user_id;
-- name: DeleteWorkspaceMembers :exec
DELETE FROM workspace_members WHERE workspace_id = $1;
-- name: DeleteWorkspace :exec
DELETE FROM workspaces WHERE id = $1;
-- name: DeleteAgentUsers :exec
DELETE FROM users WHERE id = ANY(sqlc.arg(ids)::text[]) AND kind = 'agent';
-- name: AuditWorkspaceDeletion :exec
INSERT INTO platform_admin_events (user_id, action, actor_id, subject) VALUES (sqlc.arg(actor_id)::text, 'delete_workspace', sqlc.arg(actor_id)::text, sqlc.arg(name)::text);
