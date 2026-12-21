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
			('done', 'project', 'owner', 'Completed work', 'done', false);
	`); err != nil {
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
	`).Scan(&snapshots); err != nil || snapshots != 3 {
		t.Fatalf("got %d matching snapshots for three existing tasks: %v", snapshots, err)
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
