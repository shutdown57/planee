-- name: RecordTaskStatus :exec
INSERT INTO task_status_history (project_id, task_id, actor_id, kind, previous_status, status, previous_archived, archived)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListAgingWork :many
SELECT t.id, t.title, t.status, t.assignee_id, started.started_at
FROM tasks t
LEFT JOIN LATERAL (
    SELECT h.recorded_at AS started_at
    FROM task_status_history h
    WHERE h.project_id = t.project_id AND h.task_id = t.id
        AND h.kind <> 'snapshot' AND NOT h.archived AND h.status IN ('progress', 'blocked')
        AND (h.kind = 'created' OR h.previous_archived OR h.previous_status IN ('todo', 'done'))
    ORDER BY h.id DESC
    LIMIT 1
) started ON true
WHERE t.project_id = $1 AND NOT t.archived AND t.status IN ('progress', 'blocked')
ORDER BY started.started_at NULLS LAST, t.id;

-- name: AgentAgingWork :many
SELECT t.id, t.title, t.status, t.assignee_id, started.started_at
FROM tasks t
LEFT JOIN LATERAL (
    SELECT h.recorded_at AS started_at
    FROM task_status_history h
    WHERE h.project_id = t.project_id AND h.task_id = t.id
        AND h.kind <> 'snapshot' AND NOT h.archived AND h.status IN ('progress', 'blocked')
        AND (h.kind = 'created' OR h.previous_archived OR h.previous_status IN ('todo', 'done'))
    ORDER BY h.id DESC
    LIMIT 1
) started ON true
WHERE t.project_id = sqlc.arg(project_id) AND t.id > sqlc.arg(after_id) AND NOT t.archived AND t.status IN ('progress', 'blocked')
ORDER BY t.id LIMIT sqlc.arg(page_size);
