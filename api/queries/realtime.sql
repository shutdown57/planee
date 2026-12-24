-- name: CreateProjectChat :exec
INSERT INTO conversations (id, workspace_id, project_id) VALUES ($1,$2,$3);
-- name: CreateDirectChat :one
INSERT INTO conversations (id, workspace_id, participant_a, participant_b) VALUES ($1,$2,$3,$4)
ON CONFLICT (workspace_id, participant_a, participant_b) DO UPDATE SET workspace_id = excluded.workspace_id
RETURNING id;
-- name: GetConversation :one
SELECT * FROM conversations WHERE id = $1;
-- name: ListConversations :many
SELECT c.id, c.project_id, COALESCE(p.name, peer.name, 'Direct message')::text AS title,
c.sequence > COALESCE(r.sequence, 0) AS unread
FROM conversations c
LEFT JOIN projects p ON p.id = c.project_id
LEFT JOIN users peer ON peer.id = CASE WHEN c.participant_a = sqlc.arg(user_id) THEN c.participant_b ELSE c.participant_a END
LEFT JOIN conversation_reads r ON r.conversation_id = c.id AND r.user_id = sqlc.arg(user_id)
WHERE c.workspace_id = sqlc.arg(workspace_id) AND (
(c.project_id IS NULL AND sqlc.arg(user_id)::text IN (c.participant_a, c.participant_b)
 AND EXISTS (SELECT 1 FROM workspace_members m WHERE m.workspace_id = c.workspace_id AND m.user_id = peer.id))
 OR EXISTS (SELECT 1 FROM project_members m WHERE m.project_id = c.project_id AND m.user_id = sqlc.arg(user_id))
) ORDER BY c.project_id IS NULL, title, c.id;
-- name: LockConversation :one
SELECT id FROM conversations WHERE id = $1 FOR UPDATE;
-- name: NextMessageSequence :one
UPDATE conversations SET sequence = sequence + 1 WHERE id = $1 RETURNING sequence;
-- name: MessageByClientID :one
SELECT * FROM messages WHERE conversation_id = $1 AND sender_id = $2 AND client_id = $3;
-- name: CreateMessage :one
INSERT INTO messages (conversation_id, sequence, sender_id, client_id, body) VALUES ($1,$2,$3,$4,$5) RETURNING *;
-- name: RecentMessages :many
SELECT m.*, u.name AS sender_name FROM messages m JOIN users u ON u.id = m.sender_id
WHERE m.conversation_id = sqlc.arg(conversation_id) AND (sqlc.arg(before)::bigint = 0 OR m.sequence < sqlc.arg(before))
ORDER BY m.sequence DESC LIMIT 50;
-- name: MessagesAfter :many
SELECT m.*, u.name AS sender_name FROM messages m JOIN users u ON u.id = m.sender_id
WHERE m.conversation_id = sqlc.arg(conversation_id) AND m.sequence > sqlc.arg(after)::bigint ORDER BY m.sequence LIMIT 100;
-- name: MarkConversationRead :exec
INSERT INTO conversation_reads (conversation_id,user_id,sequence) VALUES ($1,$2,$3)
ON CONFLICT (conversation_id,user_id) DO UPDATE SET sequence = greatest(conversation_reads.sequence,excluded.sequence);
-- name: NextEventSequence :one
UPDATE users SET event_counter = event_counter + 1 WHERE id = $1 RETURNING event_counter;
-- name: EventCursor :one
SELECT event_counter FROM users WHERE id = $1;
-- name: CreateNotification :exec
INSERT INTO notifications (user_id,sequence,workspace_id,project_id,conversation_id,kind,body,link)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8);
-- name: NotificationsAfter :many
SELECT * FROM notifications n WHERE n.user_id = $1 AND n.sequence > sqlc.arg(after)::bigint ORDER BY n.sequence LIMIT 100;
-- name: RecentNotifications :many
SELECT * FROM notifications n WHERE n.user_id = $1 AND (sqlc.arg(before)::bigint = 0 OR n.sequence < sqlc.arg(before))
ORDER BY n.sequence DESC LIMIT 100;
-- name: MarkNotificationRead :execrows
UPDATE notifications SET read_at = coalesce(read_at,now()) WHERE user_id = $1 AND sequence = $2;
-- name: ClearChatNotifications :exec
UPDATE notifications SET read_at = now() WHERE user_id = $1 AND conversation_id = $2 AND read_at IS NULL;
-- name: EnqueueEvent :exec
INSERT INTO outbox (topic) VALUES ($1);
-- name: ClaimOutbox :many
SELECT id, topic FROM outbox ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED;
-- name: DeleteOutbox :exec
DELETE FROM outbox WHERE id = ANY(sqlc.arg(ids)::bigint[]);
-- name: OutboxStatus :one
SELECT count(*) AS pending, coalesce(extract(epoch FROM (now() - min(created_at))), 0)::double precision AS lag_seconds
FROM outbox;
