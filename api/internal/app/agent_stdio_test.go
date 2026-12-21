package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAgentStdioWorkflow(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	origin := "http://" + listener.Addr().String()
	service, err := Open(t.Context(), Config{DatabaseURL: databaseURL, Origin: origin, Development: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	server := service.HTTP()
	go func() { _ = server.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true}) }()
	defer server.ShutdownWithTimeout(2 * time.Second)

	link, err := service.Bootstrap(t.Context(), "Stdio integration", newID()+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	client := &http.Client{Timeout: 5 * time.Second}
	human := func(operation, method, path string, body any, status int, dest any) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, origin+"/api/v1"+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("%s %s returned %d, want %d: %v %s", method, path, res.StatusCode, status, err, data)
		}
		for _, received := range res.Cookies() {
			if received.Name == sessionCookie {
				cookie = received
			}
		}
		if operation != "" && status != http.StatusNoContent {
			validateAgentResponse(t, operation, status, data)
		}
		if status == http.StatusNoContent && len(data) != 0 {
			t.Fatalf("%s unexpectedly returned a body", operation)
		}
		if dest != nil {
			if err := json.Unmarshal(data, dest); err != nil {
				t.Fatal(err)
			}
		}
	}

	human("", "POST", "/auth/accept-invite", map[string]string{
		"token": tokenFrom(link), "name": "Stdio test owner", "password": "temporary passphrase for integration",
	}, 200, nil)
	var workspaces []struct{ ID string }
	human("", "GET", "/workspaces", nil, 200, &workspaces)
	workspace := "/workspaces/" + workspaces[0].ID
	var agent struct{ ID string }
	human("createAgent", "POST", workspace+"/agents", map[string]any{"name": "Stdio agent", "create_projects": true}, 201, &agent)
	var credential struct{ Token string }
	tokenPath := workspace + "/agents/" + agent.ID + "/token"
	human("issueAgentToken", "POST", tokenPath, nil, 201, &credential)
	human("workspaceAgents", "GET", workspace+"/agents", nil, 200, nil)
	human("updateAgent", "PATCH", workspace+"/agents/"+agent.ID, map[string]bool{"create_projects": true}, 204, nil)

	directory := t.TempDir()
	binary := filepath.Join(directory, "planee-agent")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../../cmd/planee-agent")
	if result, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build planee-agent: %v\n%s", err, result)
	}
	command := func(args ...string) *exec.Cmd {
		run := exec.Command(binary, args...)
		run.Dir = directory
		run.Env = append(os.Environ(), "PLANEE_AGENT_CONFIG_DIR="+filepath.Join(directory, "config"))
		return run
	}
	if result, err := exec.CommandContext(t.Context(), "git", "-C", directory, "init").CombinedOutput(); err != nil {
		t.Fatalf("set up disposable checkout: %v %s", err, result)
	}
	configure := command("configure", "--profile", "integration", "--origin", origin, "--token-stdin")
	configure.Stdin = strings.NewReader(credential.Token)
	if result, err := configure.CombinedOutput(); err != nil {
		t.Fatalf("configure disposable profile: %v %s", err, result)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "planee-integration", Version: "1"}, nil).
		Connect(t.Context(), &mcp.CommandTransport{Command: command("mcp", "--profile", "integration")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(t.Context(), nil)
	if err != nil || len(listed.Tools) != 11 {
		t.Fatalf("list Planee tools: %v", err)
	}
	unchecked := make(map[string]bool)
	for _, tool := range listed.Tools {
		if tool.InputSchema == nil || tool.OutputSchema == nil || tool.Annotations == nil {
			t.Fatalf("missing contract information for %s", tool.Name)
		}
		unchecked[tool.Name] = true
	}
	call := func(name string, args map[string]any, problem string) map[string]any {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(result.Content) != 1 {
			t.Fatalf("%s should return one JSON fallback or tool error", name)
		}
		fallback, isText := result.Content[0].(*mcp.TextContent)
		if problem != "" {
			if !result.IsError || !isText || !strings.Contains(fallback.Text, problem) {
				t.Fatalf("%s did not report %q", name, problem)
			}
			return nil
		}
		raw, ok := result.StructuredContent.(map[string]any)
		if result.IsError || !ok || !isText {
			t.Fatalf("%s did not return structured JSON and a text fallback: %+v", name, result)
		}
		var decoded map[string]any
		decoder := json.NewDecoder(strings.NewReader(fallback.Text))
		decoder.UseNumber()
		if decoder.Decode(&decoded) != nil || !reflect.DeepEqual(raw, decoded) {
			t.Fatalf("%s did not return matching structured JSON and text: %+v", name, result)
		}
		delete(unchecked, name)
		return raw
	}

	if who := call("whoami", nil, ""); who["id"] != agent.ID || who["create_projects"] != true {
		t.Fatal("MCP returned an unexpected identity")
	}
	if list := call("list_projects", nil, ""); len(list["items"].([]any)) != 0 || list["next_after"] != "" {
		t.Fatalf("expected an empty project page, got %v", list)
	}
	call("current_project", map[string]any{"checkout": directory}, "no Planee project is linked")
	create := map[string]any{"name": "Stdio project", "request_key": "stdio-project"}
	project := call("create_project", create, "")
	if replay := call("create_project", create, ""); !reflect.DeepEqual(project, replay) {
		t.Fatal("create replay returned a different receipt")
	}
	projectID := project["id"].(string)
	projectPath := workspace + "/projects/" + projectID
	var contributor struct{ ID string }
	human("createAgent", "POST", workspace+"/agents", map[string]any{"name": "Stdio contributor"}, 201, &contributor)
	human("availableProjectAgents", "GET", projectPath+"/agents", nil, 200, nil)
	human("grantProjectAgent", "POST", projectPath+"/agents/"+contributor.ID, map[string]string{"role": "contributor"}, 204, nil)
	linkProject := command("link", "--profile", "integration", project["url"].(string))
	if result, err := linkProject.CombinedOutput(); err != nil {
		t.Fatalf("link the checkout: %v %s", err, result)
	}
	projectArgs := map[string]any{"project_id": projectID}
	detail := call("get_project", projectArgs, "")
	linked := call("current_project", map[string]any{"checkout": directory}, "")
	if !reflect.DeepEqual(linked, detail) || detail["role"] != "manager" {
		t.Fatal("the checkout did not resolve to the same project detail")
	}
	lead := call("claim_project", projectArgs, "")
	if lead["lead_id"] != agent.ID || !reflect.DeepEqual(lead, call("claim_project", projectArgs, "")) {
		t.Fatal("claim replay changed the lead")
	}
	human("setProjectLead", "PUT", projectPath+"/lead", map[string]any{"lead_id": nil}, 200, nil)
	if list := call("list_tasks", projectArgs, ""); len(list["items"].([]any)) != 0 || list["next_after"] != "" {
		t.Fatalf("expected an empty task page, got %v", list)
	}

	publish := map[string]any{
		"project_id": projectID, "request_key": "stdio-batch",
		"tasks":        []map[string]string{{"ref": "review", "title": "Review copy"}, {"ref": "publish", "title": "Publish copy"}},
		"dependencies": []map[string]any{{"predecessor": map[string]string{"ref": "review"}, "successor": map[string]string{"ref": "publish"}}},
	}
	receipt := call("publish_backlog", publish, "")
	if !reflect.DeepEqual(receipt, call("publish_backlog", publish, "")) {
		t.Fatal("publish replay returned a different receipt")
	}
	publish["tasks"] = []map[string]string{{"ref": "other", "title": "Different batch"}}
	call("publish_backlog", publish, "agentRequestConflict")
	page := call("list_tasks", map[string]any{"project_id": projectID, "limit": 1}, "")
	cursor := page["next_after"].(string)
	next := call("list_tasks", map[string]any{"project_id": projectID, "limit": 1, "after": cursor}, "")
	if cursor == "" || len(page["items"].([]any)) != 1 || len(next["items"].([]any)) != 1 || next["next_after"] != "" {
		t.Fatal("task pagination did not return exactly the two published tasks")
	}
	taskID := receipt["tasks"].([]any)[0].(map[string]any)["id"]
	taskArgs := map[string]any{"project_id": projectID, "task_id": taskID}
	unclaimed := call("get_task", taskArgs, "")["task"].(map[string]any)
	call("update_task_status", map[string]any{
		"project_id": projectID, "task_id": taskID, "version": unclaimed["version"], "status": "progress",
	}, "agentTaskNotAssigned")
	claim := call("claim_task", taskArgs, "")
	if claim["assignee_id"] != agent.ID || claim["status"] != "todo" || !reflect.DeepEqual(claim, call("claim_task", taskArgs, "")) {
		t.Fatal("claim should be repeatable without changing task status or version")
	}
	update := map[string]any{
		"project_id": projectID, "task_id": taskID, "version": claim["version"], "status": "progress", "note": "Started review.",
	}
	call("update_task_status", update, "")
	call("update_task_status", update, "taskConflict")
	current := call("get_task", taskArgs, "")
	notes := 0
	for _, entry := range current["entries"].([]any) {
		if entry.(map[string]any)["body"] == "Started review." {
			notes++
		}
	}
	if notes != 1 || current["task"].(map[string]any)["status"] != "progress" {
		t.Fatal("the status retry changed the task or duplicated its note")
	}
	if len(unchecked) != 0 {
		t.Fatalf("tools missed by the stdio workflow: %v", unchecked)
	}
	human("revokeAgentToken", "DELETE", tokenPath, nil, 204, nil)
	call("whoami", nil, "agentTokenRequired")
}
