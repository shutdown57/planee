package app

import (
	"database/sql"
	"os"
	"testing"

	"planee/api/internal/db"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestAgingWorkUpgradesExistingData(t *testing.T) {
	url := os.Getenv("PLANEE_TEST_UPGRADE_DATABASE_URL")
	if url == "" {
		t.Skip("set PLANEE_TEST_UPGRADE_DATABASE_URL to an empty disposable database")
	}
	ctx := t.Context()
	migrator, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer migrator.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	const migrations = "../../migrations"
	if err := goose.UpToContext(ctx, migrator, migrations, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.ExecContext(ctx, `
		INSERT INTO users (id, email, name, password_hash) VALUES ('owner', 'owner@example.test', 'Owner', 'test-only');
		INSERT INTO users (id, email, name, password_hash, kind) VALUES ('legacy-agent', 'legacy@agents.invalid', 'Legacy agent', '', 'agent');
		INSERT INTO workspaces (id, name) VALUES ('workspace', 'Legacy workspace');
		INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ('workspace', 'legacy-agent', 'member');
		INSERT INTO agents (user_id, workspace_id) VALUES ('legacy-agent', 'workspace');
		INSERT INTO projects (id, workspace_id, name) VALUES ('project', 'workspace', 'Legacy project');
		INSERT INTO project_members (project_id, workspace_id, user_id, role) VALUES ('project', 'workspace', 'legacy-agent', 'contributor');
		INSERT INTO tasks (id, project_id, created_by, title, status, archived) VALUES
			('active', 'project', 'owner', 'Active work', 'progress', false),
			('archived', 'project', 'owner', 'Archived work', 'blocked', true),
			('done', 'project', 'owner', 'Completed work', 'done', false),
			('legacy-done', 'project', 'owner', 'Recorded legacy work', 'done', false),
			('legacy-ambiguous', 'project', 'owner', 'Ambiguous legacy work', 'done', true),
			('legacy-reopened', 'project', 'owner', 'Reopened legacy work', 'todo', false);
		INSERT INTO task_entries (task_id, actor_id, kind, body, created_at) VALUES
			('legacy-done', 'owner', 'activity', 'Created the task', '2025-01-01 12:00:00+00'),
			('legacy-done', 'owner', 'activity', 'Changed task details, status to Done, schedule', '2025-01-02 12:00:00+00'),
			('legacy-done', 'owner', 'comment', 'Changed status to Done', '2025-01-03 12:00:00+00'),
			('legacy-ambiguous', 'owner', 'activity', 'Changed status to Done', '2025-01-02 12:00:00+00'),
			('legacy-ambiguous', 'owner', 'activity', 'Archived the task', '2025-01-03 12:00:00+00'),
			('legacy-reopened', 'owner', 'activity', 'Changed status to Done', '2025-01-02 12:00:00+00'),
			('legacy-reopened', 'owner', 'activity', 'Changed status to To do', '2025-01-03 12:00:00+00');
	`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpToContext(ctx, migrator, migrations, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.ExecContext(ctx, `
		INSERT INTO tasks (id, project_id, created_by, title, status, archived, version)
		VALUES ('structured', 'project', 'owner', 'Recompleted work', 'done', true, 5);
		INSERT INTO task_status_history (project_id, task_id, actor_id, kind, previous_status, status, previous_archived, archived, recorded_at) VALUES
			('project', 'structured', 'owner', 'created', NULL, 'done', NULL, false, '2025-01-01 12:00:00+00'),
			('project', 'structured', 'owner', 'changed', 'done', 'progress', false, false, '2025-01-02 12:00:00+00'),
			('project', 'structured', 'owner', 'changed', 'progress', 'done', false, false, '2025-01-03 12:00:00+00'),
			('project', 'structured', 'owner', 'changed', 'done', 'done', false, true, '2025-01-04 12:00:00+00');
	`); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, migrator, migrations); err != nil {
		t.Fatal(err)
	}
	// Workspace deletion rolls back only while no deletion is recorded.
	if _, err := migrator.ExecContext(ctx, "INSERT INTO platform_admin_events (user_id, action, subject) VALUES ('owner', 'delete_workspace', 'Old')"); err != nil {
		t.Fatal(err)
	}
	if err := goose.DownToContext(ctx, migrator, migrations, 9); err == nil {
		t.Fatal("rolling back discarded a recorded deletion")
	}
	if _, err := migrator.ExecContext(ctx, "DELETE FROM platform_admin_events"); err != nil {
		t.Fatal(err)
	}
	if err := goose.DownToContext(ctx, migrator, migrations, 9); err != nil {
		t.Fatal(err)
	}
	if err := goose.UpContext(ctx, migrator, migrations); err != nil {
		t.Fatal(err)
	}

	var grantCount int
	if err := migrator.QueryRowContext(ctx, `
		SELECT cardinality(pm.agent_grants)
		FROM project_members pm JOIN projects p ON p.id = pm.project_id
		WHERE pm.user_id = 'legacy-agent' AND pm.role = 'contributor' AND p.revision = 1
	`).Scan(&grantCount); err != nil || grantCount != 0 {
		t.Fatalf("legacy agent membership should retain its role and receive no grants: count=%d, error=%v", grantCount, err)
	}

	var snapshots int
	if err := migrator.QueryRowContext(ctx, `
		SELECT count(*) FROM tasks t JOIN task_status_history h ON h.project_id = t.project_id AND h.task_id = t.id
		WHERE h.kind = 'snapshot' AND h.status = t.status AND h.archived = t.archived
			AND h.actor_id IS NULL AND h.previous_status IS NULL AND h.previous_archived IS NULL
	`).Scan(&snapshots); err != nil || snapshots != 6 {
		t.Fatalf("got %d matching snapshots for six existing tasks: %v", snapshots, err)
	}
	rowsWithTimestamps, err := migrator.QueryContext(ctx, `
		SELECT id, coalesce(to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), ''),
			coalesce(to_char(completed_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'), ''), version
		FROM tasks WHERE id IN ('legacy-done', 'legacy-ambiguous', 'legacy-reopened', 'done', 'structured')
	`)
	if err != nil {
		t.Fatal(err)
	}
	defer rowsWithTimestamps.Close()
	type timestamps struct {
		created, completed string
		version            int
	}
	want := map[string]timestamps{
		"legacy-done":      {"2025-01-01 12:00", "2025-01-02 12:00", 1},
		"legacy-ambiguous": {"", "", 1},
		"legacy-reopened":  {"", "", 1},
		"done":             {"", "", 1},
		"structured":       {"2025-01-01 12:00", "2025-01-03 12:00", 5},
	}
	for rowsWithTimestamps.Next() {
		var id string
		var got timestamps
		if err := rowsWithTimestamps.Scan(&id, &got.created, &got.completed, &got.version); err != nil {
			t.Fatal(err)
		}
		if got != want[id] {
			t.Errorf("%s timestamps/version = %+v, want %+v", id, got, want[id])
		}
		delete(want, id)
	}
	if err := rowsWithTimestamps.Err(); err != nil || len(want) != 0 {
		t.Fatalf("incomplete backfill results: %v, missing %+v", err, want)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	rows, err := db.New(conn).ListAgingWork(ctx, "project")
	if err != nil || len(rows) != 1 || rows[0].ID != "active" || rows[0].StartedAt.Valid {
		t.Fatalf("expected only the unarchived active task with unknown age: %+v, %v", rows, err)
	}
}
