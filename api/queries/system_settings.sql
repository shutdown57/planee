-- name: SystemSettings :one
SELECT * FROM system_settings;
-- name: LockSystemSettings :one
SELECT * FROM system_settings FOR UPDATE;
-- name: ShareSystemSettings :one
SELECT * FROM system_settings FOR SHARE;
-- name: SavePublicAddress :exec
UPDATE system_settings SET public_address = $1, version = version + 1;
-- name: SaveTrustedProxies :exec
UPDATE system_settings SET trusted_proxies = $1, version = version + 1;
-- name: SaveSSO :exec
UPDATE system_settings SET sso_enabled = true, sso_issuer = $1, sso_client_id = $2, sso_client_secret = $3, version = version + 1;
-- name: DisableSSO :exec
UPDATE system_settings SET sso_enabled = false, version = version + 1;
-- name: ResetSystemSettings :exec
UPDATE system_settings SET public_address = '', sso_enabled = false, trusted_proxies = '{}', version = version + 1;
-- name: AuditSystemSettings :exec
INSERT INTO platform_admin_events (action, actor_id, subject) VALUES ($1, $2, sqlc.arg(subject)::text);
-- name: CompanyAccountCounts :one
SELECT count(*) AS connected, count(*) FILTER (WHERE password_hash = '') AS without_password
FROM users WHERE kind = 'human' AND sso_subject IS NOT NULL AND suspended_at IS NULL;
-- name: SignedInRecently :one
-- Sessions last 7 days and are never extended, so the end tells when the person signed in.
SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash = $1 AND expires_at > now() + interval '7 days' - interval '15 minutes');
-- name: HasPassword :one
SELECT password_hash <> '' FROM users WHERE id = $1;
-- name: DisconnectCompanyAccounts :exec
UPDATE users SET sso_subject = NULL WHERE sso_subject IS NOT NULL;
-- name: DeletePendingSSOLogins :exec
DELETE FROM sso_logins;
-- name: DeleteOtherSSOSessions :exec
DELETE FROM sessions WHERE sso_sid IS NOT NULL AND token_hash <> $1;
-- name: ForgetSessionSSO :exec
UPDATE sessions SET sso_sid = NULL, sso_id_token = NULL WHERE token_hash = $1;
