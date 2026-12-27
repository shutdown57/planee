package app

import (
	"os"
	"testing"
	"time"

	"planee/api/internal/db"
)

func TestAgingWorkLifecycle(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	ctx := t.Context()
	service, err := Open(ctx, Config{DatabaseURL: databaseURL, Origin: "http://planee.test", Development: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	server := service.HTTP()
	address := newID() + "@example.test"
	link, err := service.Bootstrap(ctx, "Aging work test", address)
	if err != nil {
		t.Fatal(err)
	}
	owner, account := verifyInvitation(t, server, link, "Owner", "")
	var workspaces []struct{ ID string }
	invoke(t, server, owner, "GET", "/workspaces", nil, 200, &workspaces)
	workspace := "/workspaces/" + workspaces[0].ID
	var project struct{ ID string }
	invoke(t, server, owner, "POST", workspace+"/projects", map[string]any{"name": "Private workflow"}, 201, &project)
	path := workspace + "/projects/" + project.ID

	var invite struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, server, owner, "POST", workspace+"/invites", map[string]string{"email": newID() + "@example.test"}, 201, &invite)
	outsider, _ := verifyInvitation(t, server, invite.Link, "Outside the project", "")
	invoke(t, server, outsider, "GET", path+"/aging-work", nil, 404, nil)

	list := func() []db.ListAgingWorkRow {
		t.Helper()
		var response agingWorkResponse
		invoke(t, server, owner, "GET", path+"/aging-work", nil, 200, &response)
		if response.AsOf.IsZero() || response.Tasks == nil {
			t.Fatalf("incomplete aging response: %+v", response)
		}
		return response.Tasks
	}
	if rows := list(); len(rows) != 0 {
		t.Fatalf("empty project: %+v", rows)
	}
	var first, second db.Task
	invoke(t, server, owner, "POST", path+"/tasks", map[string]string{"title": "First"}, 201, &first)
	created := first.CreatedAt
	if !created.Valid || first.CompletedAt.Valid {
		t.Fatalf("unexpected new task timestamps: %+v / %+v", created, first.CompletedAt)
	}
	firstPath := path + "/tasks/" + first.ID
	move := func(status string) {
		t.Helper()
		invoke(t, server, owner, "POST", firstPath+"/move", map[string]any{"status": status, "version": first.Version}, 200, &first)
	}
	move("blocked")
	rows := list()
	if len(rows) != 1 || rows[0].ID != first.ID || !rows[0].StartedAt.Valid || rows[0].Status != "blocked" {
		t.Fatalf("direct move to Blocked should start aging: %+v", rows)
	}
	start := rows[0].StartedAt.Time
	move("progress")
	move("progress")
	invoke(t, server, owner, "POST", firstPath+"/move", map[string]any{"status": "done", "version": first.Version - 1}, 409, nil)

	legacyID := newID()
	if _, err := service.pool.Exec(ctx, `
		WITH legacy AS (
			INSERT INTO tasks (id, project_id, created_by, title, status)
			VALUES ($1, $2, $3, 'Legacy active work', 'progress') RETURNING *
		)
		INSERT INTO task_status_history (project_id, task_id, kind, status, archived)
		SELECT project_id, id, 'snapshot', status, archived FROM legacy`, legacyID, project.ID, account.ID); err != nil {
		t.Fatal(err)
	}
	invoke(t, server, owner, "POST", path+"/tasks", map[string]string{"title": "Second", "status": "progress"}, 201, &second)
	rows = list()
	if len(rows) != 3 || rows[0].ID != first.ID || !rows[0].StartedAt.Time.Equal(start) ||
		rows[1].ID != second.ID || !rows[1].StartedAt.Valid || rows[2].ID != legacyID || rows[2].StartedAt.Valid {
		t.Fatalf("expected oldest work first, unchanged start, and unknown age last: %+v", rows)
	}

	move("done")
	firstCompletion := first.CompletedAt
	if !firstCompletion.Valid || firstCompletion.Time.Before(created.Time) || !first.CreatedAt.Time.Equal(created.Time) {
		t.Fatalf("unexpected timestamps after move to Done: %+v / %+v", first.CreatedAt, firstCompletion)
	}
	if rows := list(); len(rows) != 2 || rows[0].ID != second.ID {
		t.Fatalf("done work still in list: %+v", rows)
	}
	move("progress")
	if first.CompletedAt.Valid || !first.CreatedAt.Time.Equal(created.Time) {
		t.Fatalf("reopened task should retain creation and clear completion: %+v / %+v", first.CreatedAt, first.CompletedAt)
	}
	rows = list()
	if len(rows) != 3 || rows[1].ID != first.ID || !rows[1].StartedAt.Time.After(start) {
		t.Fatalf("reopened work should have a fresh start: %+v", rows)
	}
	reopened := rows[1].StartedAt.Time
	invoke(t, server, owner, "PUT", firstPath, map[string]any{
		"title": "First", "status": "blocked", "priority": "none", "archived": true, "version": first.Version,
	}, 200, &first)
	if rows := list(); len(rows) != 2 || rows[0].ID != second.ID {
		t.Fatalf("archived work still in list: %+v", rows)
	}
	invoke(t, server, owner, "PUT", firstPath, map[string]any{
		"title": "First restored", "status": "blocked", "priority": "none", "archived": false, "version": first.Version,
	}, 200, &first)
	rows = list()
	if len(rows) != 3 || rows[1].ID != first.ID || !rows[1].StartedAt.Time.After(reopened) {
		t.Fatalf("restored work should have a fresh start: %+v", rows)
	}
	invoke(t, server, owner, "PUT", firstPath, map[string]any{
		"title": "Edited title", "status": "blocked", "priority": "none", "version": first.Version,
	}, 200, &first)
	move("todo")
	if rows := list(); len(rows) != 2 || rows[0].ID != second.ID {
		t.Fatalf("work returned to To do still in list: %+v", rows)
	}

	var count int
	var archiveBefore, archiveAfter bool
	var statusBefore, statusAfter string
	err = service.pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM task_status_history WHERE task_id = $1),
			previous_archived, archived, previous_status, status
		FROM task_status_history WHERE task_id = $1 AND previous_archived = false AND archived = true`, first.ID).
		Scan(&count, &archiveBefore, &archiveAfter, &statusBefore, &statusAfter)
	if err != nil || count != 8 || archiveBefore || !archiveAfter || statusBefore != "progress" || statusAfter != "blocked" {
		t.Fatalf("unexpected archived transition or event count: %d, %t -> %t, %s -> %s, %v",
			count, archiveBefore, archiveAfter, statusBefore, statusAfter, err)
	}
	if start.After(time.Now()) {
		t.Fatalf("start is in the future: %v", start)
	}

	invoke(t, server, owner, "PUT", firstPath, map[string]any{
		"title": "Finished again", "status": "done", "priority": "none", "version": first.Version,
	}, 200, &first)
	recompleted := first.CompletedAt
	if !recompleted.Valid || !recompleted.Time.After(firstCompletion.Time) {
		t.Fatalf("expected a fresh time after recompletion: %+v", recompleted)
	}
	move("done")
	invoke(t, server, owner, "PUT", firstPath, map[string]any{
		"title": "Archived after completion", "status": "done", "priority": "none", "archived": true, "version": first.Version,
	}, 200, &first)
	if !first.CompletedAt.Time.Equal(recompleted.Time) || !first.CreatedAt.Time.Equal(created.Time) {
		t.Fatalf("reordering and archiving changed timestamps: %+v / %+v", first.CreatedAt, first.CompletedAt)
	}
	var detail struct{ Task db.Task }
	invoke(t, server, owner, "GET", firstPath, nil, 200, &detail)
	if !detail.Task.CompletedAt.Time.Equal(recompleted.Time) || !detail.Task.CreatedAt.Time.Equal(created.Time) {
		t.Fatalf("task detail timestamps differ from write response: %+v", detail.Task)
	}

	var directlyDone db.Task
	invoke(t, server, owner, "POST", path+"/tasks", map[string]string{"title": "Already done", "status": "done"}, 201, &directlyDone)
	if !directlyDone.CreatedAt.Valid || !directlyDone.CompletedAt.Valid || !directlyDone.CreatedAt.Time.Equal(directlyDone.CompletedAt.Time) {
		t.Fatalf("creation in Done should record one instant: %+v", directlyDone)
	}
}
