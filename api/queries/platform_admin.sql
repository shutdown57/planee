-- name: GrantPlatformAdmin :execrows
INSERT INTO platform_admins (user_id) VALUES ($1) ON CONFLICT DO NOTHING;
-- name: RevokePlatformAdmin :execrows
DELETE FROM platform_admins WHERE user_id = $1;
-- name: AuditPlatformAdminChange :exec
INSERT INTO platform_admin_events (user_id, action, actor_id) VALUES (sqlc.arg(user_id)::text, $1, $2);
-- name: IsPlatformAdmin :one
SELECT EXISTS (SELECT 1 FROM platform_admins WHERE user_id = $1);
-- name: PlatformAdminEvents :many
SELECT e.id, a.name AS actor_name, e.action, coalesce(e.subject, u.email)::text AS subject, e.created_at
FROM platform_admin_events e LEFT JOIN users u ON u.id = e.user_id LEFT JOIN users a ON a.id = e.actor_id
ORDER BY e.id DESC LIMIT 100;
-- name: ListUsers :many
SELECT u.id, u.email, u.name, u.suspended_at, u.last_sign_in_at,
EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = u.id) AS platform_admin,
ARRAY(SELECT w.name FROM workspace_members m JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = u.id ORDER BY w.name, w.id)::text[] AS workspaces
FROM users u
WHERE u.kind = 'human' AND u.email > sqlc.arg(after)
AND (sqlc.arg(search)::text = '' OR strpos(lower(u.name || ' ' || u.email), lower(sqlc.arg(search))) > 0)
AND CASE sqlc.arg(filter)::text
WHEN 'active' THEN u.suspended_at IS NULL
WHEN 'suspended' THEN u.suspended_at IS NOT NULL
WHEN 'admin' THEN EXISTS (SELECT 1 FROM platform_admins a WHERE a.user_id = u.id)
ELSE true END
ORDER BY u.email LIMIT sqlc.arg(page_size);
-- name: LockUserByID :one
SELECT * FROM users WHERE id = $1 AND kind = 'human' FOR UPDATE;
-- name: SuspendUser :execrows
UPDATE users SET suspended_at = now() WHERE id = $1 AND suspended_at IS NULL;
-- name: ReactivateUser :execrows
UPDATE users SET suspended_at = NULL WHERE id = $1 AND suspended_at IS NOT NULL;
