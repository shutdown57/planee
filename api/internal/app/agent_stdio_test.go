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
	if err != nil || len(listed.Tools) <= 11 {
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
	write := func(name, key string, args map[string]any, wantProblem string) map[string]any {
		t.Helper()
		if args == nil {
			args = map[string]any{}
		}
		args["project_id"], args["request_key"] = projectID, key
		return call(name, args, wantProblem)
	}
	revision := func() any { return call("get_project", projectArgs, "")["revision"] }
	write("create_task", "create-card", map[string]any{"title": "Scheduled card"}, "agentProjectGrantRequired")
	human("", "PUT", projectPath+"/agents/"+agent.ID+"/grants", map[string]any{"grants": agentGrants}, 204, nil)
	human("", "PUT", projectPath+"/agents/"+contributor.ID+"/grants", map[string]any{"grants": []string{"invitations"}}, 422, nil)
	createdArgs := map[string]any{"title": "Scheduled card", "description": "Keep this description", "status": "blocked", "start_date": "2026-12-22", "finish_date": "2026-12-24"}
	card := write("create_task", "create-card", createdArgs, "")
	if replay := write("create_task", "create-card", createdArgs, ""); !reflect.DeepEqual(replay, card) {
		t.Fatal("same request must return the same card and version")
	}
	write("create_task", "create-card", map[string]any{"title": "Different card"}, "agentRequestConflict")
	cardID := card["id"]
	edited := write("update_task", "edit-card", map[string]any{"task": cardID, "version": card["version"], "start_date": nil, "finish_date": nil}, "")
	if edited["start_date"] != nil || edited["finish_date"] != nil || edited["description"] != "Keep this description" {
		t.Fatalf("task patch lost omitted fields or failed to clear dates: %+v", edited)
	}
	write("update_task", "stale-card", map[string]any{"task": cardID, "version": card["version"], "title": "Stale"}, "taskConflict")
	moved := write("move_task", "move-card", map[string]any{"task": cardID, "version": edited["version"], "status": "progress", "before_id": taskID}, "")
	board := call("list_board_cards", map[string]any{"project_id": projectID, "status": "progress"}, "")
	if first := board["items"].([]any)[0].(map[string]any)["id"]; first != cardID {
		t.Fatal("the agent did not move the card ahead of its anchor")
	}
	archived := write("update_task", "archive-card", map[string]any{"task": cardID, "version": moved["version"], "archived": true}, "")
	write("update_task", "restore-card", map[string]any{"task": cardID, "version": archived["version"], "archived": false}, "")
	write("add_task_comment", "add-comment", map[string]any{"task": cardID, "body": "Agent comment"}, "")
	write("add_task_comment", "add-comment", map[string]any{"task": cardID, "body": "Agent comment"}, "")
	activity := call("list_task_activity", map[string]any{"project_id": projectID, "task": cardID}, "")
	comments := 0
	for _, item := range activity["items"].([]any) {
		if row := item.(map[string]any); row["body"] == "Agent comment" && row["actor_id"] == agent.ID {
			comments++
		}
	}
	if comments != 1 {
		t.Fatalf("expected one attributed comment, got %d", comments)
	}
	files := t.TempDir()
	savedFile := func(name string, content []byte) string {
		t.Helper()
		path := filepath.Join(files, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	report, secretFile := savedFile("report.pdf", []byte("%PDF-1.7\nreport")), savedFile("credentials.env", []byte("KEY=value"))
	disguised := filepath.Join(files, "disguised.md")
	if err := os.Symlink(secretFile, disguised); err != nil {
		t.Fatal(err)
	}
	attachArgs := func(path string) map[string]any { return map[string]any{"task_id": cardID, "path": path} }
	pdf := write("attach_file", "attach-report", attachArgs(report), "")
	if replay := write("attach_file", "attach-report", attachArgs(report), ""); !reflect.DeepEqual(pdf, replay) {
		t.Fatal("attachment replay returned a different receipt")
	}
	write("attach_file", "attach-link", attachArgs(disguised), "attach a PNG")
	write("attach_file", "attach-relative", attachArgs("report.pdf"), "absolute file path")
	write("attach_file", "attach-directory", attachArgs(files), "attach a PNG")
	write("attach_file", "attach-fake", attachArgs(savedFile("fake.png", []byte("not a picture"))), "attachmentContent")
	notesFile := write("attach_file", "attach-notes", attachArgs(savedFile("notes.md", []byte("# Notes"))), "")
	picture := write("attach_file", "attach-picture", attachArgs(savedFile("picture.png", testPNG(t))), "")
	if listed := call("get_task", map[string]any{"project_id": projectID, "task_id": cardID}, "")["attachments"].([]any); len(listed) != 3 {
		t.Fatalf("expected three attachments, got %v", listed)
	}
	attachmentArgs := func(id any) map[string]any {
		return map[string]any{"project_id": projectID, "task_id": cardID, "attachment_id": id}
	}
	if text := call("get_attachment", attachmentArgs(notesFile["id"]), ""); text["text"] != "# Notes" || text["content"] != nil {
		t.Fatalf("a small text file should come back as text: %v", text)
	}
	saved := call("get_attachment", attachmentArgs(pdf["id"]), "")["path"].(string)
	defer os.RemoveAll(filepath.Dir(saved))
	if content, err := os.ReadFile(saved); err != nil || string(content) != "%PDF-1.7\nreport" || filepath.Ext(saved) != ".pdf" {
		t.Fatalf("the saved PDF differs: %s %v", content, err)
	}
	shown, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "get_attachment", Arguments: attachmentArgs(picture["id"])})
	if err != nil || shown.IsError || len(shown.Content) != 2 {
		t.Fatalf("read a picture: %+v %v", shown, err)
	}
	if image, ok := shown.Content[1].(*mcp.ImageContent); !ok || image.MIMEType != "image/png" || !bytes.Equal(image.Data, testPNG(t)) {
		t.Fatalf("the picture is not an image: %+v", shown.Content[1])
	}
	write("add_dependency", "dependency", map[string]any{"predecessor_id": taskID, "successor_id": cardID}, "")
	write("add_dependency", "cycle", map[string]any{"predecessor_id": cardID, "successor_id": taskID}, "dependencyCycle")
	call("list_dependencies", projectArgs, "")
	write("remove_dependency", "remove-dependency", map[string]any{"predecessor": taskID, "successor": cardID}, "")
	var private struct{ ID string }
	human("", "POST", workspace+"/projects", map[string]string{"name": "Private project"}, 201, &private)
	var foreignTask struct{ ID string }
	human("", "POST", workspace+"/projects/"+private.ID+"/tasks", map[string]string{"title": "Cross-project task"}, 201, &foreignTask)
	write("move_task", "foreign-card", map[string]any{"task": foreignTask.ID, "status": "done", "version": 1}, "notFound")
	write("add_dependency", "foreign-dependency", map[string]any{"predecessor_id": cardID, "successor_id": foreignTask.ID}, "notFound")
	call("list_project_messages", map[string]any{"project_id": private.ID}, "notFound")
	oldRevision := revision()
	milestone := write("create_milestone", "new-milestone", map[string]any{"title": "Launch", "date": "2026-12-25"}, "")
	write("update_milestone", "stale-milestone", map[string]any{"milestone": milestone["id"], "title": "New", "date": "2026-12-25", "revision": oldRevision}, "projectConflict")
	write("update_milestone", "edit-milestone", map[string]any{"milestone": milestone["id"], "title": "New", "date": "2026-12-26", "revision": revision()}, "")
	call("list_milestones", projectArgs, "")
	write("remove_milestone", "remove-milestone", map[string]any{"milestone": milestone["id"], "revision": revision()}, "")
	write("set_project_lead", "change-lead", map[string]any{"revision": revision(), "lead_id": agent.ID}, "")
	write("update_project", "archive-project", map[string]any{"revision": revision(), "archived": true}, "")
	write("create_task", "blocked-by-archive", map[string]any{"title": "Blocked"}, "restoreToEdit")
	write("update_project", "restore-project", map[string]any{"revision": revision(), "archived": false, "name": "Project updated from MCP"}, "")
	call("list_aging_work", projectArgs, "")
	call("list_project_people", projectArgs, "")
	call("list_project_audit", projectArgs, "")

	message := write("send_project_message", "chat-message", map[string]any{"body": "Project message"}, "")
	if replay := write("send_project_message", "chat-message", map[string]any{"body": "Project message"}, ""); !reflect.DeepEqual(message, replay) {
		t.Fatal("chat replay returned a different receipt")
	}
	history := call("list_project_messages", projectArgs, "")
	if len(history["items"].([]any)) != 1 || message["sequence"] != history["latest_sequence"] {
		t.Fatal("chat history does not contain the attributed message")
	}
	write("mark_project_chat_read", "read-message", map[string]any{"sequence": message["sequence"]}, "")

	ownerCookie := cookie
	email := newID() + "@example.test"
	var workspaceInvite struct {
		Link string `json:"invitation_link"`
	}
	human("", "POST", workspace+"/invites", map[string]string{"email": email, "role": "member"}, 201, &workspaceInvite)
	cookie = nil
	human("", "POST", "/auth/accept-invite", map[string]string{
		"token": tokenFrom(workspaceInvite.Link), "name": "New project Contributor", "password": "temporary passphrase for contributor",
	}, 200, nil)
	memberCookie := cookie
	cookie = ownerCookie
	write("invite_project_contributor", "invite-outsider", map[string]any{"email": "outsider@example.test"}, "inviteToWorkspaceFirst")
	invitation := write("invite_project_contributor", "invite-contributor", map[string]any{"email": email}, "")
	if invitation["delivery"] != "development" || invitation["invitation_link"] != nil {
		t.Fatal("agent invitation must return delivery state without an acceptance URL")
	}
	call("list_project_invitations", projectArgs, "")
	resent := write("resend_project_invitation", "resend", map[string]any{"invite": invitation["id"]}, "")
	if replay := write("resend_project_invitation", "resend", map[string]any{"invite": invitation["id"]}, ""); !reflect.DeepEqual(resent, replay) {
		t.Fatal("invite replay did not return the original result")
	}
	write("revoke_project_invitation", "revoke", map[string]any{"invite": invitation["id"]}, "")
	var projectInvite struct {
		Link string `json:"invitation_link"`
	}
	human("", "POST", projectPath+"/invites", map[string]string{"email": email, "role": "contributor"}, 201, &projectInvite)
	cookie = memberCookie
	human("", "POST", "/auth/accept-invite", map[string]string{"token": tokenFrom(projectInvite.Link)}, 200, nil)
	var accepted struct{ ID string }
	human("", "GET", "/auth/me", nil, 200, &accepted)
	cookie = ownerCookie
	write("remove_project_contributor", "deny-remove-agent", map[string]any{"person": contributor.ID}, "humanContributorRequired")
	write("remove_project_contributor", "remove-person", map[string]any{"person": accepted.ID}, "")
	pending := write("invite_project_contributor", "pending-then-revoked", map[string]any{"email": email}, "")
	human("", "PUT", projectPath+"/agents/"+agent.ID+"/grants", map[string]any{"grants": []string{}}, 204, nil)
	var revoked bool
	if err := service.pool.QueryRow(t.Context(), "SELECT revoked_at IS NOT NULL FROM invitations WHERE id = $1", pending["id"]).Scan(&revoked); err != nil || !revoked {
		t.Fatal("removing the invitation grant must revoke outstanding invitations", err)
	}
	write("create_task", "create-card", createdArgs, "agentProjectGrantRequired")
	call("list_project_messages", projectArgs, "agentProjectGrantRequired")
	if len(unchecked) != 0 {
		t.Fatalf("tools missed by the stdio workflow: %v", unchecked)
	}
	human("revokeAgentToken", "DELETE", tokenPath, nil, 204, nil)
	call("whoami", nil, "agentTokenRequired")
}
