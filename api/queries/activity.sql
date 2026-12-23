-- name: WorkspaceActivity :many
WITH local_entries AS (
    SELECT (e.created_at AT TIME ZONE sqlc.arg(zone)::text)::date AS activity_date
    FROM task_entries e
    JOIN tasks t ON t.id = e.task_id
    JOIN project_members m ON m.project_id = t.project_id AND m.user_id = e.actor_id
    WHERE e.actor_id = sqlc.arg(actor_id)
      AND m.workspace_id = sqlc.arg(workspace_id)
      -- Keep the timestamp index usable. The local date filter below handles
      -- exact boundaries, including zones that move clocks at midnight.
      AND e.created_at >= (sqlc.arg(from_date)::date::timestamp AT TIME ZONE 'UTC') - interval '24 hours'
      AND e.created_at < (sqlc.arg(to_date)::date::timestamp AT TIME ZONE 'UTC') + interval '24 hours'
)
SELECT activity_date AS date, count(*) AS count
FROM local_entries
WHERE activity_date >= sqlc.arg(from_date)::date AND activity_date < sqlc.arg(to_date)::date
GROUP BY activity_date
ORDER BY activity_date;
