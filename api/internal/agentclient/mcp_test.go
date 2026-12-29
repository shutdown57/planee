package agentclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"planee/api/internal/agentapi"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPToolsAndGitWorktreeBinding(t *testing.T) {
	const workspace = "0123456789abcdef0123456789abcdef"
	const project = "11111111111111111111111111111111"
	const task = "22222222222222222222222222222222"
	token := "pln_agent_" + strings.Repeat("a", 43)
	var origin string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		projectPath := "/api/v1/agent/workspaces/" + workspace + "/projects"
		switch {
		case r.URL.Path == "/api/v1/agent/me":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": task, "name": "MCP test", "workspace_id": workspace, "workspace_name": "Delivery", "create_projects": true})
		case r.Method == "GET" && r.URL.Path == projectPath+"/"+project:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": project, "workspace_id": workspace, "name": "Linked project", "description": "", "archived": false, "lead_id": nil, "role": "manager",
			})
		case r.Method == "POST" && r.URL.Path == projectPath:
			var input map[string]any
			_ = json.NewDecoder(r.Body).Decode(&input)
			if input["name"] != "Roadmap" || r.Header.Get("Idempotency-Key") != "create-test" {
				t.Error("MCP project creation did not forward typed fields and request key")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": project, "workspace_id": workspace, "url": origin + "/w/" + workspace + "/projects/" + project})
		case r.Method == "POST" && r.URL.Path == projectPath+"/"+project+"/tasks/batch":
			var input map[string]any
			_ = json.NewDecoder(r.Body).Decode(&input)
			tasks, ok := input["tasks"].([]any)
			if !ok || len(tasks) != 1 || r.Header.Get("Idempotency-Key") != "import-test" {
				t.Error("MCP backlog did not forward tasks and request key")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tasks": []map[string]string{
				{"ref": "first", "id": task, "url": origin + "/w/" + workspace + "/projects/" + project + "?task=" + task},
			}})
		case r.Method == "PATCH" && r.URL.Path == projectPath+"/"+project+"/tasks/"+task+"/status":
			var input map[string]any
			_ = json.NewDecoder(r.Body).Decode(&input)
			if input["version"] != float64(2) || input["status"] != "progress" || input["note"] != "Started work" {
				t.Error("MCP status change did not forward status, version and note")
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": task, "project_id": project, "created_by": task, "title": "First", "description": "",
				"status": "progress", "priority": "none", "assignee_id": task, "labels": []string{},
				"start_date": nil, "finish_date": nil, "rank": json.Number("9007199254740993"), "version": 3, "archived": false,
				"updated_at": "2026-12-21T12:00:00Z",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	origin = server.URL

	store := Store{Dir: t.TempDir()}
	if err := store.Configure(t.Context(), "codex", origin, "\ufeff"+token+"\r\n"); err != nil {
		t.Fatal(err)
	}
	profile, err := store.LoadProfile("codex")
	if err != nil {
		t.Fatal(err)
	}
	client := New(profile)
	checkout := t.TempDir()
	worktree := filepath.Join(t.TempDir(), "worktree")
	gitCommand(t, checkout, "init")
	gitCommand(t, checkout, "-c", "user.name=Planee Test", "-c", "user.email=test@example.test", "commit", "--allow-empty", "-m", "Initial")
	gitCommand(t, checkout, "worktree", "add", "--detach", worktree)
	projectURL := origin + "/w/" + workspace + "/projects/" + project
	if err := store.Link(t.Context(), client, checkout, projectURL); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(store, client)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	srvSession, err := srv.Connect(t.Context(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srvSession.Close()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(t.Context(), nil)
	projectTools, contractErr := agentapi.ProjectTools()
	if contractErr != nil || len(projectTools) == 0 || err != nil || len(tools.Tools) != 13+len(projectTools) {
		t.Fatalf("expected legacy and project MCP tools, got %+v: %v %v", tools, err, contractErr)
	}
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("tool %s: %+v %v", name, result, err)
		}
		output, ok := result.StructuredContent.(map[string]any)
		if !ok {
			t.Fatalf("MCP tool %s did not return structured JSON: %+v", name, result.StructuredContent)
		}
		return output
	}
	if result := call("current_project", map[string]any{"checkout": worktree}); result["url"] != projectURL {
		t.Fatalf("worktree did not resolve to linked project: %+v", result)
	}
	call("create_project", map[string]any{"name": "Roadmap", "request_key": "create-test"})
	call("publish_backlog", map[string]any{
		"project_id": project, "request_key": "import-test", "tasks": []map[string]string{{"ref": "first", "title": "First"}},
	})
	status := call("update_task_status", map[string]any{
		"project_id": project, "task_id": task, "version": 2, "status": "progress", "note": "Started work",
	})
	if status["rank"] != json.Number("9007199254740993") {
		t.Fatalf("task rank lost JSON integer precision: %v", status["rank"])
	}
	if _, err := store.currentProject(t.Context(), client, t.TempDir()); err == nil {
		t.Fatal("an unlinked directory resolved to a project")
	}
}

func TestAdapterRejectsRedirects(t *testing.T) {
	var received atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { received.Store(true) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	_, err := New(Profile{Origin: redirect.URL, Token: "test-token"}).Identity(t.Context())
	if err == nil || received.Load() {
		t.Fatal("adapter followed a redirect instead of reporting an error")
	}
}

func gitCommand(t *testing.T, directory string, args ...string) {
	t.Helper()
	command := exec.CommandContext(context.Background(), "git", append([]string{"-C", directory}, args...)...)
	command.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	if result, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, result)
	}
}
