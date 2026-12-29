package app

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

// Counts rows by workspace or by the projects and agents it had, which are captured before the deletion.
const workspaceRows = `SELECT
(SELECT count(*) FROM workspaces WHERE id = $1), (SELECT count(*) FROM workspace_members WHERE workspace_id = $1),
(SELECT count(*) FROM projects WHERE workspace_id = $1), (SELECT count(*) FROM project_members WHERE workspace_id = $1),
(SELECT count(*) FROM invitations WHERE workspace_id = $1), (SELECT count(*) FROM audit_events WHERE workspace_id = $1),
(SELECT count(*) FROM notifications WHERE workspace_id = $1), (SELECT count(*) FROM conversations WHERE workspace_id = $1),
(SELECT count(*) FROM agents WHERE workspace_id = $1), (SELECT count(*) FROM tasks WHERE project_id = $2),
(SELECT count(*) FROM milestones WHERE project_id = $2), (SELECT count(*) FROM dependencies WHERE project_id = $2),
(SELECT count(*) FROM task_status_history WHERE project_id = $2), (SELECT count(*) FROM task_entries WHERE task_id = $3),
(SELECT count(*) FROM messages WHERE conversation_id = $4), (SELECT count(*) FROM conversation_reads WHERE conversation_id = $4),
(SELECT count(*) FROM task_attachments WHERE task_id = $3), (SELECT count(*) FROM agent_receipts WHERE agent_id = $5), (SELECT count(*) FROM users WHERE id = $5)`

func testService(t *testing.T) *App {
	t.Helper()
	service, err := Open(t.Context(), Config{DatabaseURL: os.Getenv("PLANEE_TEST_DATABASE_URL"), Origin: "http://planee.test", Development: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	return service
}

func TestDeleteWorkspace(t *testing.T) {
	server, owner, path := openTestWorkspace(t, "Doomed")
	service := testService(t)
	type filled struct{ path, project, task, chat, agent, token, invite, member string }
	fill := func(owner, path string) filled {
		t.Helper()
		f := filled{path: path}
		var made struct {
			ID    string
			Token string
			Link  string `json:"invitation_link"`
		}
		post := func(path string, body any, status int) string {
			t.Helper()
			made.ID, made.Token, made.Link = "", "", ""
			invoke(t, server, owner, "POST", path, body, status, &made)
			return made.ID
		}
		email := newID() + "@example.test"
		post(path+"/invites", map[string]string{"email": email}, 201)
		cookie, person := verifyInvitation(t, server, made.Link, "Member", "")
		f.project = post(path+"/projects", map[string]string{"name": "Work"}, 201)
		project := path + "/projects/" + f.project
		post(project+"/invites", map[string]string{"email": email}, 201)
		f.member, _ = verifyInvitation(t, server, made.Link, "", cookie)
		f.task = post(project+"/tasks", map[string]any{"title": "First", "assignee_id": person.ID}, 201)
		second := post(project+"/tasks", map[string]any{"title": "Second"}, 201)
		invoke(t, server, owner, "POST", project+"/milestones", map[string]string{"title": "Launch", "date": "2027-01-10"}, 201, nil)
		invoke(t, server, owner, "POST", project+"/tasks/"+f.task+"/comments", map[string]any{"body": "A comment"}, 204, nil)
		attach(t, server, owner, project+"/tasks/"+f.task, "notes.md", []byte("# Notes"), 201)
		f.chat = post(path+"/chats/direct", map[string]string{"user_id": person.ID}, 200)
		f.agent = post(path+"/agents", map[string]any{"name": "Helper", "create_projects": true}, 201)
		post(path+"/agents/"+f.agent+"/token", nil, 201)
		f.token = made.Token
		if status, body, err := agentRequest(server, f.token, "POST", "/agent"+path+"/projects", "create-1", map[string]string{"name": "By agent"}); err != nil || status != 201 {
			t.Fatalf("agent project: %d %s %v", status, body, err)
		}
		post(path+"/invites", map[string]string{"email": newID() + "@example.test"}, 201)
		f.invite = tokenFrom(made.Link)
		for _, statement := range []string{
			"INSERT INTO dependencies (project_id, predecessor_id, successor_id) VALUES ('" + f.project + "', '" + f.task + "', '" + second + "')",
			"INSERT INTO messages (conversation_id, sequence, sender_id, client_id, body) VALUES ('" + f.chat + "', 1, '" + person.ID + "', 'client', 'Hello')",
			"INSERT INTO conversation_reads (conversation_id, user_id, sequence) VALUES ('" + f.chat + "', '" + person.ID + "', 1)",
		} {
			if _, err := service.pool.Exec(t.Context(), statement); err != nil {
				t.Fatal(err)
			}
		}
		return f
	}
	count := func(f filled) []int64 {
		t.Helper()
		rows, err := service.pool.Query(t.Context(), workspaceRows, strings.TrimPrefix(f.path, "/workspaces/"), f.project, f.task, f.chat, f.agent)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		if !rows.Next() {
			t.Fatal(rows.Err())
		}
		values, err := rows.Values()
		if err != nil {
			t.Fatal(err)
		}
		counts := []int64{}
		for _, value := range values {
			counts = append(counts, value.(int64))
		}
		return counts
	}

	doomed := fill(owner, path)
	keptLink, err := service.Bootstrap(t.Context(), "Kept", newID()+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	keeper, _ := verifyInvitation(t, server, keptLink, "Keeper", "")
	var listed []struct{ ID string }
	invoke(t, server, keeper, "GET", "/workspaces", nil, 200, &listed)
	kept := fill(keeper, "/workspaces/"+listed[0].ID)
	for i, rows := range count(doomed) {
		if rows == 0 {
			t.Fatalf("the test workspace has no rows for column %d", i)
		}
	}
	before := count(kept)

	name := map[string]string{"name": "Doomed"}
	invoke(t, server, "", "DELETE", path, name, 401, nil)
	invoke(t, server, keeper, "DELETE", path, name, 404, nil)
	invoke(t, server, doomed.member, "DELETE", path, name, 403, nil)
	var member testUser
	invoke(t, server, doomed.member, "GET", "/auth/me", nil, 200, &member)
	invoke(t, server, owner, "PUT", path+"/people/"+member.ID, map[string]string{"role": "admin"}, 204, nil)
	invoke(t, server, doomed.member, "DELETE", path, name, 403, nil)
	invoke(t, server, owner, "DELETE", path, map[string]string{"name": "doomed"}, 422, nil)
	invoke(t, server, owner, "DELETE", path, nil, 400, nil)
	invoke(t, server, owner, "DELETE", path, map[string]string{"name": " Doomed "}, 204, nil)

	for i, rows := range count(doomed) {
		if rows != 0 {
			t.Errorf("column %d still has %d rows", i, rows)
		}
	}
	for i, rows := range count(kept) {
		if rows != before[i] {
			t.Errorf("another workspace changed: column %d has %d rows, want %d", i, rows, before[i])
		}
	}
	invoke(t, server, owner, "DELETE", path, name, 404, nil)
	invoke(t, server, owner, "GET", path+"/people", nil, 404, nil)
	invoke(t, server, doomed.member, "GET", "/notifications", nil, 200, nil)
	invoke(t, server, doomed.member, "GET", "/my-tasks", nil, 200, nil)
	invoke(t, server, "", "POST", "/auth/invite", map[string]string{"token": doomed.invite}, 410, nil)
	if status, _, err := agentRequest(server, doomed.token, "GET", "/agent/me", "", nil); err != nil || status != 401 {
		t.Fatalf("the agent token still works: %d %v", status, err)
	}
	if status, _, err := agentRequest(server, kept.token, "GET", "/agent/me", "", nil); err != nil || status != 200 {
		t.Fatalf("another workspace's agent stopped working: %d %v", status, err)
	}
	invoke(t, server, owner, "POST", "/workspaces", map[string]string{"name": "Starting again"}, 201, nil)

	// A Platform Admin can delete a workspace whose owner never accepted.
	adminEmail := newID() + "@example.test"
	adminLink, err := service.Bootstrap(t.Context(), "Admin", adminEmail)
	if err != nil {
		t.Fatal(err)
	}
	admin, _ := verifyInvitation(t, server, adminLink, "Deleting admin", "")
	if _, err := service.SetPlatformAdmin(t.Context(), adminEmail, true); err != nil {
		t.Fatal(err)
	}
	mistake := "Mistake " + newID()
	var invite struct {
		ID   string
		Link string `json:"invitation_link"`
	}
	invoke(t, server, admin, "POST", "/admin/workspaces", map[string]string{"name": mistake, "email": newID() + "@example.test"}, 201, &invite)
	var wid string
	if err := service.pool.QueryRow(t.Context(), "SELECT workspace_id FROM invitations WHERE id = $1", invite.ID).Scan(&wid); err != nil {
		t.Fatal(err)
	}
	invoke(t, server, admin, "DELETE", "/workspaces/"+wid, map[string]string{"name": mistake}, 204, nil)
	invoke(t, server, "", "POST", "/auth/invite", map[string]string{"token": tokenFrom(invite.Link)}, 410, nil)
	var events []db.PlatformAdminEventsRow
	invoke(t, server, admin, "GET", "/admin/audit", nil, 200, &events)
	for _, event := range events {
		if event.Action == "delete_workspace" && event.Subject == mistake && event.ActorName != nil && *event.ActorName == "Deleting admin" {
			return
		}
	}
	t.Fatalf("the deletion is missing from the access history: %+v", events)
}

func TestDeleteLargeWorkspace(t *testing.T) {
	server, owner, path := openTestWorkspace(t, "Large")
	service := testService(t)
	var project struct{ ID string }
	invoke(t, server, owner, "POST", path+"/projects", map[string]string{"name": "Large"}, 201, &project)
	for _, statement := range []string{
		`INSERT INTO tasks (id, project_id, created_by, title) SELECT md5($1 || i), $1, (SELECT user_id FROM project_members WHERE project_id = $1), 'Task' FROM generate_series(1, 5000) i`,
		`INSERT INTO dependencies (project_id, predecessor_id, successor_id) SELECT $1, md5($1 || i), md5($1 || (i + 1)) FROM generate_series(1, 4999) i`,
		`INSERT INTO task_status_history (project_id, task_id, kind, status, archived) SELECT project_id, id, 'snapshot', status, archived FROM tasks WHERE project_id = $1`,
		`INSERT INTO task_entries (task_id, actor_id, kind, body) SELECT id, created_by, 'comment', 'Text' FROM tasks, generate_series(1, 4) WHERE project_id = $1`,
	} {
		if _, err := service.pool.Exec(t.Context(), statement, project.ID); err != nil {
			t.Fatal(err)
		}
	}
	started := time.Now()
	request := httptest.NewRequest("DELETE", "http://planee.test/api/v1"+path, strings.NewReader(`{"name":"Large"}`))
	request.Header.Set("Origin", "http://planee.test")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Cookie", owner)
	response, err := server.Test(request, fiber.TestConfig{Timeout: 30 * time.Second})
	if err != nil || response.StatusCode != 204 {
		t.Fatalf("deletion failed: %+v, %v", response, err)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Fatalf("deleting 5,000 linked tasks took %s", took)
	} else {
		t.Logf("deleted 5,000 linked tasks in %s", took)
	}
}

func TestTextLimitsCountCharacters(t *testing.T) {
	server, owner, path := openTestWorkspace(t, "Limits")
	long := func(n int) string { return strings.Repeat("ک", n) }
	var project, task struct{ ID string }
	invoke(t, server, owner, "POST", path+"/projects", map[string]string{"name": long(120), "description": long(4000)}, 201, &project)
	work := path + "/projects/" + project.ID
	invoke(t, server, owner, "POST", work+"/tasks", map[string]any{"title": long(200), "description": long(12000), "labels": []string{long(40)}}, 201, &task)
	comments := work + "/tasks/" + task.ID + "/comments"
	invoke(t, server, owner, "POST", comments, map[string]string{"body": long(4000)}, 204, nil)
	invoke(t, server, owner, "POST", work+"/milestones", map[string]string{"title": long(200), "date": "2027-01-10"}, 201, nil)
	invoke(t, server, owner, "POST", path+"/agents", map[string]string{"name": long(120)}, 201, nil)
	invoke(t, server, owner, "GET", path+"/search?q="+strings.Repeat("%DA%A9", 120), nil, 200, nil)
	for _, refused := range []struct {
		path string
		body map[string]any
	}{
		{path + "/projects", map[string]any{"name": long(121)}},
		{path + "/projects", map[string]any{"name": "a", "description": long(4001)}},
		{work + "/tasks", map[string]any{"title": long(201)}},
		{work + "/tasks", map[string]any{"title": "a", "description": long(12001)}},
		{work + "/tasks", map[string]any{"title": "a", "labels": []string{long(41)}}},
		{comments, map[string]any{"body": long(4001)}},
		{work + "/milestones", map[string]any{"title": long(201), "date": "2027-01-10"}},
		{path + "/agents", map[string]any{"name": long(121)}},
	} {
		invoke(t, server, owner, "POST", refused.path, refused.body, 422, nil)
	}
	invoke(t, server, owner, "GET", path+"/search?q="+strings.Repeat("%DA%A9", 121), nil, 422, nil)
}
