package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
)

// Calls every registered workspace and admin route as people without access. Routes added later are covered too.
func TestWorkspacesAreHiddenFromOutsiders(t *testing.T) {
	service := testService(t)
	server := service.HTTP()
	setup := func(name string) (string, string, testUser) {
		t.Helper()
		link, err := service.Bootstrap(t.Context(), name, newID()+"@example.test")
		if err != nil {
			t.Fatal(err)
		}
		cookie, user := verifyInvitation(t, server, link, name+" owner", "")
		var items []struct{ ID string }
		invoke(t, server, cookie, "GET", "/workspaces", nil, 200, &items)
		if len(items) != 1 {
			t.Fatalf("a normal user sees %d workspaces, want only their own", len(items))
		}
		return items[0].ID, cookie, user
	}
	wid, owner, ownerUser := setup("Private")
	base := "/workspaces/" + wid
	invited := func(cookie string) string {
		t.Helper()
		var invite struct {
			Link string `json:"invitation_link"`
		}
		var me testUser
		email := newID() + "@example.test"
		if cookie != "" {
			invoke(t, server, cookie, "GET", "/auth/me", nil, 200, &me)
			if err := service.pool.QueryRow(t.Context(), "SELECT email FROM users WHERE id = $1", me.ID).Scan(&email); err != nil {
				t.Fatal(err)
			}
		}
		invoke(t, server, owner, "POST", base+"/invites", map[string]string{"email": email}, 201, &invite)
		cookie, _ = verifyInvitation(t, server, invite.Link, "Invited person", cookie)
		return cookie
	}
	_, stranger, _ := setup("Elsewhere")
	_, removed, removedUser := setup("Former member's own")
	removed = invited(removed)
	member := invited("")

	var project, task, milestone, agent, invite, successor struct{ ID string }
	invoke(t, server, owner, "POST", base+"/projects", map[string]string{"name": "Secret"}, 201, &project)
	inProject := base + "/projects/" + project.ID
	invoke(t, server, owner, "POST", inProject+"/tasks", map[string]string{"title": "Secret task"}, 201, &task)
	invoke(t, server, owner, "POST", inProject+"/tasks", map[string]string{"title": "Next task"}, 201, &successor)
	invoke(t, server, owner, "POST", inProject+"/milestones", map[string]string{"title": "Secret date", "date": "2030-01-01"}, 201, &milestone)
	invoke(t, server, owner, "POST", base+"/agents", map[string]string{"name": "Secret agent"}, 201, &agent)
	invoke(t, server, owner, "POST", base+"/invites", map[string]string{"email": newID() + "@example.test"}, 201, &invite)
	var chats []struct{ ID string }
	invoke(t, server, owner, "GET", base+"/chats", nil, 200, &chats)
	if len(chats) != 1 {
		t.Fatalf("expected the project chat, got %v", chats)
	}
	invoke(t, server, owner, "DELETE", base+"/people/"+removedUser.ID, nil, 204, nil)

	attachment := attach(t, server, owner, inProject+"/tasks/"+task.ID, "secret.md", []byte("# Secret"), 201)
	ids := map[string]string{
		"attachment": attachment.ID,
		"project":    project.ID, "task": task.ID, "milestone": milestone.ID, "agent": agent.ID, "invite": invite.ID,
		"chat": chats[0].ID, "person": ownerUser.ID, "predecessor": task.ID, "successor": successor.ID,
	}
	// Valid input, so that each request gets as far as the access check.
	bodies := map[string]any{
		"PUT /people/:person":                         map[string]any{"role": "admin"},
		"PUT /projects/:project/people/:person":       map[string]any{"role": "contributor"},
		"PUT /projects/:project/lead":                 map[string]any{"lead_id": nil},
		"POST /projects/:project/agents/:agent":       map[string]any{"role": "contributor"},
		"PUT /projects/:project/agents/:agent/grants": map[string]any{"grants": []string{}},
	}
	general := map[string]any{
		"name": "Private", "email": "someone@example.test", "user_id": ownerUser.ID, "title": "Title", "date": "2030-01-01",
		"status": "todo", "priority": "none", "version": 1, "body": "Text", "sequence": 0, "create_projects": true,
		"predecessor_id": task.ID, "successor_id": successor.ID,
	}
	call := func(cookie, method, path string, body any) (int, string) {
		t.Helper()
		response, err := request(server, cookie, method, path, body)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var problem json.RawMessage
		if response.StatusCode != http.StatusNoContent {
			if err := json.NewDecoder(response.Body).Decode(&problem); err != nil {
				t.Fatalf("%s %s: %v", method, path, err)
			}
		}
		return response.StatusCode, string(problem)
	}
	const prefix = "/api/v1/workspaces/:workspace"
	routes, adminRoutes := 0, 0
	for _, route := range server.GetRoutes(true) {
		if route.Method == fiber.MethodHead {
			continue
		}
		if path, ok := strings.CutPrefix(route.Path, "/api/v1/admin/"); ok {
			adminRoutes++
			if status, _ := call(owner, route.Method, "/admin/"+strings.ReplaceAll(path, ":user", ownerUser.ID), general); status != 403 {
				t.Errorf("%s %s: a workspace owner got %d, want 403", route.Method, route.Path, status)
			}
			continue
		}
		pattern, ok := strings.CutPrefix(route.Path, prefix)
		if !ok {
			continue
		}
		routes++
		parts := strings.Split(pattern, "/")
		for i, part := range parts {
			if name, ok := strings.CutPrefix(part, ":"); ok {
				if ids[name] == "" {
					t.Fatalf("%s %s: add an ID for %s to this test", route.Method, route.Path, part)
				}
				parts[i] = ids[name]
			}
		}
		target := strings.Join(parts, "/")
		if route.Method == fiber.MethodGet {
			target += "?q=Secret&from=2030-01-01&to=2030-01-02&tz=UTC"
		}
		body := bodies[route.Method+" "+pattern]
		if body == nil {
			body = general
		}
		_, missing := call(stranger, route.Method, "/workspaces/"+newID()+target, body)
		for who, cookie := range map[string]string{"another workspace's owner": stranger, "a removed member": removed} {
			// The same answer as for a workspace that does not exist, so the response does not confirm that this one does.
			if status, problem := call(cookie, route.Method, base+target, body); status != 404 || problem != missing {
				t.Errorf("%s %s: %s got %d %s, want %s", route.Method, route.Path, who, status, problem, missing)
			}
		}
		// Project work is private to its members, also inside the workspace.
		if strings.HasPrefix(pattern, "/projects/:project") || strings.Contains(pattern, ":chat") {
			if status, problem := call(member, route.Method, base+target, body); status != 404 {
				t.Errorf("%s %s: a member outside the project got %d %s, want 404", route.Method, route.Path, status, problem)
			}
		}
	}
	if routes < 50 || adminRoutes < 10 {
		t.Fatalf("checked %d workspace routes and %d admin routes; the route prefixes have changed", routes, adminRoutes)
	}

	for who, cookie := range map[string]string{"stranger": stranger, "removed member": removed} {
		for _, path := range []string{"/workspaces", "/my-tasks", "/notifications"} {
			if status, payload := call(cookie, "GET", path, nil); status != 200 || strings.Contains(payload, `"name":"Private"`) || strings.Contains(payload, project.ID) {
				t.Errorf("%s: GET %s shows the private workspace: %d %s", who, path, status, payload)
			}
		}
	}
	// The requests above changed nothing.
	var people []struct{ ID string }
	invoke(t, server, owner, "GET", base+"/people", nil, 200, &people)
	if len(people) != 3 {
		t.Errorf("the workspace has %d people, want the owner, the member and the agent", len(people))
	}
	invoke(t, server, owner, "GET", inProject+"/tasks/"+task.ID, nil, 200, nil)
	invoke(t, server, owner, "GET", inProject+"/tasks/"+task.ID+"/attachments/"+attachment.ID, nil, 200, nil)
}
