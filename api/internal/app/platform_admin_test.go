package app

import (
	"net/http"
	"os"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestPlatformAdminWorkspaceBoundary(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	service, err := Open(t.Context(), Config{
		DatabaseURL: databaseURL, Origin: "http://planee.test", Development: true,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	server := service.HTTP()
	setup := func(name string) (string, string, string, testUser) {
		t.Helper()
		email := newID() + "@example.test"
		link, err := service.Bootstrap(t.Context(), name, email)
		if err != nil {
			t.Fatal(err)
		}
		cookie, user := verifyInvitation(t, server, link, name+" owner", "")
		var workspaces []struct{ ID string }
		invoke(t, server, cookie, "GET", "/workspaces", nil, 200, &workspaces)
		if len(workspaces) != 1 {
			t.Fatalf("expected a sole local workspace, got %v", workspaces)
		}
		return "/workspaces/" + workspaces[0].ID, email, cookie, user
	}
	local, adminEmail, admin, adminUser := setup("Platform operator")
	first, _, firstOwner, firstOwnerUser := setup("Unrelated workspace")
	invoke(t, server, admin, "GET", first+"/people", nil, 404, nil)
	assertGrant := func(grant, wantChange bool) {
		t.Helper()
		changed, err := service.SetPlatformAdmin(t.Context(), adminEmail, grant)
		if err != nil || changed != wantChange {
			t.Fatalf("grant=%t: changed=%t, err=%v", grant, changed, err)
		}
	}
	assertGrant(true, true)
	assertGrant(true, false)
	future, _, futureOwner, _ := setup("Workspace added after the grant")
	assertSessionAdmin(t, server, admin, true)
	var workspaces []struct {
		ID   string
		Role *string
	}
	invoke(t, server, admin, "GET", "/workspaces", nil, 200, &workspaces)
	for _, path := range []string{first, future} {
		found := false
		for _, item := range workspaces {
			if "/workspaces/"+item.ID == path {
				if item.Role != nil {
					t.Fatalf("global access created a local role: %q", *item.Role)
				}
				found = true
			}
		}
		if !found {
			t.Fatalf("missing workspace %q", path)
		}
		invoke(t, server, admin, "GET", path+"/people", nil, 200, nil)
	}
	invoke(t, server, futureOwner, "GET", first+"/people", nil, 404, nil)
	invoke(t, server, futureOwner, "PATCH", future, map[string]string{"name": "Renamed"}, 200, nil)

	var project struct{ ID string }
	invoke(t, server, firstOwner, "POST", first+"/projects", map[string]string{"name": "Private launch"}, 201, &project)
	projectPath := first + "/projects/" + project.ID
	invoke(t, server, firstOwner, "POST", projectPath+"/tasks", map[string]string{"title": "Privately assigned work"}, 201, nil)
	var chats []struct {
		ID        string
		ProjectID string `json:"project_id"`
	}
	invoke(t, server, firstOwner, "GET", first+"/chats", nil, 200, &chats)
	if len(chats) != 1 || chats[0].ProjectID != project.ID {
		t.Fatalf("expected private project chat, got %v", chats)
	}
	for _, path := range []string{first + "/projects", first + "/search?q=Privately"} {
		var visible []struct{ ID string }
		invoke(t, server, admin, "GET", path, nil, 200, &visible)
		if len(visible) != 0 {
			t.Fatalf("private work visible through %s: %v", path, visible)
		}
	}
	invoke(t, server, admin, "GET", projectPath+"/tasks", nil, 404, nil)
	invoke(t, server, admin, "POST", first+"/projects", map[string]string{"name": "Local membership required"}, 403, nil)
	invoke(t, server, admin, "GET", first+"/chats/"+chats[0].ID+"/messages", nil, 404, nil)
	invoke(t, server, admin, "PATCH", first, map[string]string{"name": "Managed globally"}, 200, nil)
	invoke(t, server, admin, "POST", first+"/invites", map[string]string{"email": adminEmail}, 422, nil)

	type invitation struct {
		Link string `json:"development_link"`
	}
	var invite invitation
	successorEmail := newID() + "@example.test"
	invoke(t, server, admin, "POST", first+"/invites", map[string]string{"email": successorEmail}, 201, &invite)
	successor, successorUser := verifyInvitation(t, server, invite.Link, "New workspace owner", "")
	invoke(t, server, admin, "PUT", first+"/people/"+successorUser.ID, map[string]string{"role": "admin"}, 204, nil)
	invoke(t, server, admin, "POST", first+"/transfer", map[string]string{"user_id": successorUser.ID}, 204, nil)
	var people []struct{ ID, Role string }
	invoke(t, server, successor, "GET", first+"/people", nil, 200, &people)
	expected := map[string]string{firstOwnerUser.ID: "admin", successorUser.ID: "owner"}
	if len(people) != len(expected) {
		t.Fatalf("unexpected workspace roster: %v", people)
	}
	for _, person := range people {
		if expected[person.ID] != person.Role {
			t.Fatalf("unexpected role after transfer: %v", person)
		}
	}
	var audit []struct{ Action string }
	invoke(t, server, admin, "GET", first+"/audit", nil, 200, &audit)
	audited := make(map[string]bool)
	for _, item := range audit {
		audited[item.Action] = true
	}
	for _, action := range []string{"workspace.renamed", "invitation.sent", "workspace.role.admin", "workspace.owner.transferred"} {
		if !audited[action] {
			t.Fatalf("missing audit entry %s", action)
		}
	}

	invoke(t, server, successor, "POST", first+"/invites", map[string]string{"email": adminEmail}, 201, &invite)
	admin, _ = verifyInvitation(t, server, invite.Link, "", admin)
	invoke(t, server, admin, "PUT", first+"/people/"+adminUser.ID, map[string]string{"role": "admin"}, 403, nil)
	invoke(t, server, admin, "GET", projectPath, nil, 404, nil)
	var direct struct{ ID string }
	invoke(t, server, firstOwner, "POST", first+"/chats/direct", map[string]string{"user_id": successorUser.ID}, 200, &direct)
	invoke(t, server, admin, "GET", first+"/chats/"+direct.ID+"/messages", nil, 404, nil)
	invoke(t, server, firstOwner, "POST", projectPath+"/invites", map[string]string{"email": adminEmail}, 201, &invite)
	admin, _ = verifyInvitation(t, server, invite.Link, "", admin)
	invoke(t, server, admin, "GET", projectPath+"/tasks", nil, 200, nil)
	invoke(t, server, admin, "GET", first+"/chats/"+chats[0].ID+"/messages", nil, 200, nil)

	assertGrant(false, true)
	assertGrant(false, false)
	assertSessionAdmin(t, server, admin, false)
	invoke(t, server, admin, "GET", future+"/people", nil, 404, nil)
	invoke(t, server, admin, "PATCH", first, map[string]string{"name": "No longer allowed"}, 403, nil)
	invoke(t, server, admin, "GET", projectPath+"/tasks", nil, 200, nil)
	invoke(t, server, admin, "PATCH", local, map[string]string{"name": "Local ownership kept"}, 200, nil)
	var grantCount, revokeCount int
	err = service.pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE action = 'grant'),
count(*) FILTER (WHERE action = 'revoke') FROM platform_admin_events WHERE user_id = $1`, adminUser.ID).Scan(&grantCount, &revokeCount)
	if err != nil || grantCount != 1 || revokeCount != 1 {
		t.Fatalf("expected one audit row per state change, got grant=%d revoke=%d err=%v", grantCount, revokeCount, err)
	}
}

func assertSessionAdmin(t *testing.T, server *fiber.App, cookie string, want bool) {
	t.Helper()
	var user struct {
		PlatformAdmin bool `json:"platform_admin"`
	}
	invoke(t, server, cookie, "GET", "/auth/me", nil, http.StatusOK, &user)
	if user.PlatformAdmin != want {
		t.Fatalf("platform admin = %t, want %t", user.PlatformAdmin, want)
	}
}
