-- name: GrantPlatformAdmin :execrows
INSERT INTO platform_admins (user_id) VALUES ($1) ON CONFLICT DO NOTHING;
-- name: RevokePlatformAdmin :execrows
DELETE FROM platform_admins WHERE user_id = $1;
-- name: AuditPlatformAdminChange :exec
INSERT INTO platform_admin_events (user_id, action) VALUES ($1, $2);
