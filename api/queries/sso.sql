-- name: DeleteExpiredSignIns :exec
WITH ended AS (DELETE FROM sessions WHERE expires_at < now())
DELETE FROM sso_logins WHERE expires_at < now();
-- name: CreateSSOLogin :exec
INSERT INTO sso_logins (state_hash, browser_hash, nonce, verifier, next, silent, session_hash, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now() + interval '10 minutes');
-- name: TakeSSOLogin :one
DELETE FROM sso_logins WHERE state_hash = $1 AND browser_hash = $2 AND expires_at > now() RETURNING *;
-- name: LockUserBySSOSubject :one
SELECT * FROM users WHERE sso_subject = sqlc.arg(subject)::text AND kind = 'human' FOR UPDATE;
-- name: CreateSSOUser :exec
INSERT INTO users (id, email, name, password_hash, sso_subject)
VALUES (sqlc.arg(id), sqlc.arg(email), sqlc.arg(name), '', sqlc.arg(subject)::text);
-- name: ReleaseSSOSubject :exec
UPDATE users SET sso_subject = NULL WHERE sso_subject = sqlc.arg(subject)::text;
-- name: ConnectSSOSubject :exec
UPDATE users SET sso_subject = sqlc.arg(subject)::text WHERE id = $1;
-- name: DeleteUserSSOSessions :exec
DELETE FROM sessions WHERE user_id = $1 AND sso_sid IS NOT NULL;
-- name: DeleteSSOSessions :exec
DELETE FROM sessions WHERE sso_sid = sqlc.arg(sid)::text OR (sqlc.arg(sid)::text = '' AND user_id =
(SELECT u.id FROM users u WHERE u.sso_subject = sqlc.arg(subject)::text));
