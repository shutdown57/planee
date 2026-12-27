package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

func TestAgentWorkflow(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	service, err := Open(t.Context(), Config{DatabaseURL: databaseURL, Origin: "http://planee.test", Development: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	server := service.HTTP()
	setup := func(name string) (string, string) {
		link, err := service.Bootstrap(t.Context(), name, newID()+"@example.test")
		if err != nil {
			t.Fatal(err)
		}
		cookie, _ := verifyInvitation(t, server, link, name, "")
		var workspaces []struct{ ID string }
		invoke(t, server, cookie, http.MethodGet, "/workspaces", nil, 200, &workspaces)
		return cookie, "/workspaces/" + workspaces[0].ID
	}
	owner, workspacePath := setup("Agents test")
	_, otherWorkspace := setup("Isolated workspace")
	register := func(name string, creation bool) (string, string) {
		var account struct{ ID string }
		invoke(t, server, owner, "POST", workspacePath+"/agents", map[string]any{"name": name, "create_projects": creation}, 201, &account)
		var credentials struct{ Token string }
		invoke(t, server, owner, "POST", workspacePath+"/agents/"+account.ID+"/token", nil, 201, &credentials)
		return account.ID, credentials.Token
	}
	codexID, codex := register("Codex", true)
	claudeID, claude := register("Claude", false)
	var accounts []struct {
		ID              string
		WorkspaceMember bool `json:"workspace_member"`
	}
	invoke(t, server, owner, "GET", workspacePath+"/agents", nil, 200, &accounts)
	if len(accounts) != 2 || !accounts[0].WorkspaceMember || !accounts[1].WorkspaceMember {
		t.Fatalf("expected both agents to be members: %+v", accounts)
	}
	invoke(t, server, owner, "PUT", workspacePath+"/people/"+codexID, map[string]any{"role": "admin"}, 422, nil)
	invoke(t, server, owner, "PUT", workspacePath+"/people/"+claudeID, map[string]any{"role": "member"}, 422, nil)
	invoke(t, server, owner, "POST", workspacePath+"/transfer", map[string]any{"user_id": codexID}, 422, nil)
	invoke(t, server, owner, "GET", "/agent/me", nil, 401, nil)

	agent := func(operation, token, method, path, key string, body any, code int, out any) {
		t.Helper()
		res, payload, err := agentRequest(server, token, method, "/agent"+path, key, body)
		if err != nil {
			t.Fatal(err)
		}
		if res != code {
			t.Fatalf("%s %s got %d, want %d: %s", method, path, res, code, payload)
		}
		validateAgentResponse(t, operation, code, payload)
		if out != nil {
			if err := json.Unmarshal(payload, out); err != nil {
				t.Fatalf("decode response %s: %v", payload, err)
			}
		}
	}
	agent("agentMe", claude, "GET", "/me", "", nil, 200, nil)
	agent("agentProjects", claude, "GET", otherWorkspace+"/projects", "", nil, 404, nil)
	agent("agentCreateProject", claude, "POST", workspacePath+"/projects", "claude-create", map[string]string{"name": "Forbidden"}, 403, nil)
	var private struct{ ID string }
	invoke(t, server, owner, "POST", workspacePath+"/projects", map[string]string{"name": "Private"}, 201, &private)
	agent("agentProject", codex, "GET", workspacePath+"/projects/"+private.ID, "", nil, 404, nil)

	var project, replay struct{ ID, URL string }
	proposal := map[string]string{"name": "Agent project"}
	agent("agentCreateProject", codex, "POST", workspacePath+"/projects", "project-1", proposal, 201, &project)
	agent("agentCreateProject", codex, "POST", workspacePath+"/projects", "project-1", proposal, 201, &replay)
	if project != replay || !strings.Contains(project.URL, project.ID) {
		t.Fatalf("creation replay differs: %+v / %+v", project, replay)
	}
	agent("agentCreateProject", codex, "POST", workspacePath+"/projects", "project-1", map[string]string{"name": "Different"}, 409, nil)
	projectPath := workspacePath + "/projects/" + project.ID
	invoke(t, server, owner, "GET", projectPath, nil, 200, nil)
	agent("agentProject", claude, "GET", projectPath, "", nil, 404, nil)
	var available []struct{ ID string }
	invoke(t, server, owner, "GET", projectPath+"/agents", nil, 200, &available)
	if len(available) != 1 || available[0].ID != claudeID {
		t.Fatalf("available agents: %+v", available)
	}
	invoke(t, server, owner, "POST", projectPath+"/agents/"+claudeID, map[string]string{"role": "manager"}, 204, nil)
	agent("agentClaimProject", codex, "POST", projectPath+"/claim", "", nil, 200, nil)
	agent("agentClaimProject", codex, "POST", projectPath+"/claim", "", nil, 200, nil)
	agent("agentClaimProject", claude, "POST", projectPath+"/claim", "", nil, 409, nil)

	batch := json.RawMessage(`{"tasks":[{"ref":"draft","title":"Draft database changes","description":"Acceptance criteria: migration runs from v2"},{"ref":"verify","title":"Verify integration","finish_date":"2026-12-21"}],"dependencies":[{"predecessor":{"ref":"draft"},"successor":{"ref":"verify"}}]}`)
	var receipt, duplicate backlogReceipt
	agent("agentBatchCreate", codex, "POST", projectPath+"/tasks/batch", "batch-1", batch, 201, &receipt)
	agent("agentBatchCreate", codex, "POST", projectPath+"/tasks/batch", "batch-1", batch, 201, &duplicate)
	if len(receipt.Tasks) != 2 || len(duplicate.Tasks) != 2 || duplicate.Tasks[0] != receipt.Tasks[0] {
		t.Fatalf("batch replay differs: %+v / %+v", receipt, duplicate)
	}
	badBatch := json.RawMessage(`{"tasks":[{"ref":"one","title":"Must roll back"},{"ref":"two","title":"Also rolled back"}],"dependencies":[{"predecessor":{"ref":"one"},"successor":{"ref":"two"}},{"predecessor":{"ref":"two"},"successor":{"ref":"one"}}]}`)
	agent("agentBatchCreate", codex, "POST", projectPath+"/tasks/batch", "bad-batch", badBatch, 422, nil)
	var page struct {
		Items []db.ListAgentTasksRow
		Next  string `json:"next_after"`
	}
	agent("agentTasks", claude, "GET", projectPath+"/tasks?limit=1", "", nil, 200, &page)
	if len(page.Items) != 1 || page.Next != page.Items[0].ID || !page.Items[0].CreatedAt.Valid || page.Items[0].CompletedAt.Valid {
		t.Fatalf("first page: %+v", page)
	}
	agent("agentTasks", claude, "GET", projectPath+"/tasks?limit=1&after="+page.Next, "", nil, 200, &page)
	if len(page.Items) != 1 || page.Next != "" {
		t.Fatalf("final page should contain the second task only: %+v", page)
	}
	task := projectPath + "/tasks/" + receipt.Tasks[0].ID
	codes := make(chan int, 2)
	for _, token := range []string{codex, claude} {
		go func() {
			code, _, _ := agentRequest(server, token, "POST", "/agent"+task+"/claim", "", nil)
			codes <- code
		}()
	}
	first, second := <-codes, <-codes
	if !(first == 200 && second == 409 || first == 409 && second == 200) {
		t.Fatalf("competing claims = %d, %d", first, second)
	}
	var record struct {
		Task struct {
			Assignee string `json:"assignee_id"`
			Version  int32
		}
		Entries []struct {
			Actor string `json:"actor_name"`
			Body  string
		}
	}
	agent("agentTask", codex, "GET", task, "", nil, 200, &record)
	winner, loser, winnerName := codex, claude, "Codex"
	if record.Task.Assignee == claudeID {
		winner, loser, winnerName = claude, codex, "Claude"
	}
	agent("agentClaimTask", winner, "POST", task+"/claim", "", nil, 200, nil)
	update := map[string]any{"version": record.Task.Version, "status": "progress", "note": "Started integration work."}
	agent("agentTaskStatus", loser, "PATCH", task+"/status", "", update, 403, nil)
	agent("agentTaskStatus", winner, "PATCH", task+"/status", "", update, 200, nil)
	agent("agentTaskStatus", winner, "PATCH", task+"/status", "", update, 409, nil)
	agent("agentTask", winner, "GET", task, "", nil, 200, &record)
	if record.Entries[0].Actor != winnerName || record.Entries[0].Body != update["note"] || len(record.Entries) != 4 {
		t.Fatalf("expected attributed note and one entry per change: %+v", record.Entries)
	}
	var aging agingWorkResponse
	invoke(t, server, owner, "GET", projectPath+"/aging-work", nil, 200, &aging)
	if len(aging.Tasks) != 1 || aging.Tasks[0].ID != receipt.Tasks[0].ID || !aging.Tasks[0].StartedAt.Valid {
		t.Fatalf("expected agent work to appear in aging view: %+v", aging.Tasks)
	}
	var created, changed, attributed int
	err = service.pool.QueryRow(t.Context(), `
		SELECT count(*) FILTER (WHERE kind = 'created'),
			count(*) FILTER (WHERE kind = 'changed'),
			count(*) FILTER (WHERE kind = 'changed' AND actor_id = $2 AND previous_status = 'todo' AND status = 'progress')
		FROM task_status_history WHERE project_id = $1`, project.ID, record.Task.Assignee).
		Scan(&created, &changed, &attributed)
	if err != nil || created != 2 || changed != 1 || attributed != 1 {
		t.Fatalf("unexpected history after batch retries, claims, and status changes: %d created, %d changed, %d attributed, %v",
			created, changed, attributed, err)
	}
	_, err = service.pool.Exec(t.Context(), `
		INSERT INTO task_entries (task_id, actor_id, kind, body)
		SELECT $1, $2, 'comment', 'Older activity fixture' FROM generate_series(1, 101)
	`, receipt.Tasks[0].ID, record.Task.Assignee)
	if err != nil {
		t.Fatal(err)
	}
	agent("agentTask", winner, "GET", task, "", nil, 200, &record)
	if len(record.Entries) != 100 {
		t.Fatalf("task detail should return the latest 100 entries, got %d", len(record.Entries))
	}
	var completed, reopened db.Task
	agent("agentTaskStatus", winner, "PATCH", task+"/status", "", map[string]any{
		"version": record.Task.Version, "status": "done",
	}, 200, &completed)
	agent("agentTaskStatus", winner, "PATCH", task+"/status", "", map[string]any{
		"version": completed.Version, "status": "progress",
	}, 200, &reopened)
	if !completed.CreatedAt.Valid || !completed.CompletedAt.Valid ||
		!reopened.CreatedAt.Time.Equal(completed.CreatedAt.Time) || reopened.CompletedAt.Valid {
		t.Fatalf("incorrect agent task timestamps after completion and reopening: %+v / %+v", completed, reopened)
	}
	var rotated struct{ Token string }
	invoke(t, server, owner, "POST", workspacePath+"/agents/"+codexID+"/token", nil, 201, &rotated)
	agent("agentMe", codex, "GET", "/me", "", nil, 401, nil)
	agent("agentMe", rotated.Token, "GET", "/me", "", nil, 200, nil)
	invoke(t, server, owner, "DELETE", projectPath+"/people/"+codexID, nil, 204, nil)
	var fresh struct {
		LeadID *string `json:"lead_id"`
	}
	invoke(t, server, owner, "GET", projectPath, nil, 200, &fresh)
	if fresh.LeadID != nil {
		t.Fatal("removed project member retained the project lead")
	}
	agent("agentProject", rotated.Token, "GET", projectPath, "", nil, 404, nil)
	invoke(t, server, owner, "DELETE", workspacePath+"/agents/"+codexID+"/token", nil, 204, nil)
	agent("agentMe", rotated.Token, "GET", "/me", "", nil, 401, nil)

	got, _, err := agentRequest(server, claude, "GET", "/auth/me", "", nil)
	if err != nil || got != 401 {
		t.Fatalf("agent token accessible to human route: %d %v", got, err)
	}
	if _, err := service.pool.Exec(t.Context(), "UPDATE agents SET expires_at = now() - interval '1 hour' WHERE user_id = $1", claudeID); err != nil {
		t.Fatal(err)
	}
	agent("agentMe", claude, "GET", "/me", "", nil, 401, nil)
}

func agentRequest(server *fiber.App, token, method, path, key string, body any) (int, []byte, error) {
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
	}
	req := httptest.NewRequest(method, "http://planee.test/api/v1"+path, bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := server.Test(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	return res.StatusCode, data, err
}
