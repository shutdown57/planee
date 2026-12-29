package app

import (
	"os"
	"strings"
	"testing"
)

func TestCreateWorkspaces(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	service, err := Open(t.Context(), Config{DatabaseURL: databaseURL, Origin: "http://planee.test", Development: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	server := service.HTTP()
	adminEmail, email := newID()+"@example.test", newID()+"@example.test"
	link, err := service.Bootstrap(t.Context(), "Admin workspace", adminEmail)
	if err != nil {
		t.Fatal(err)
	}
	admin, _ := verifyInvitation(t, server, link, "Workspace admin", "")
	form := map[string]string{"name": "Their workspace", "email": email}
	invoke(t, server, "", "POST", "/admin/workspaces", form, 401, nil)
	invoke(t, server, admin, "POST", "/admin/workspaces", form, 403, nil)
	if _, err := service.SetPlatformAdmin(t.Context(), adminEmail, true); err != nil {
		t.Fatal(err)
	}
	invoke(t, server, admin, "POST", "/admin/workspaces", map[string]string{"name": " ", "email": email}, 422, nil)
	invoke(t, server, admin, "POST", "/admin/workspaces", map[string]string{"name": "Their workspace", "email": "no"}, 422, nil)

	type workspaceRow struct {
		ID, Name string
		Role     *string
	}
	var invite struct {
		ID   string
		Link string `json:"invitation_link"`
	}
	invoke(t, server, admin, "POST", "/admin/workspaces", form, 201, &invite)
	var listed []workspaceRow
	invoke(t, server, admin, "GET", "/workspaces", nil, 200, &listed)
	path := ""
	for _, item := range listed {
		var pending []struct{ ID string }
		invoke(t, server, admin, "GET", "/workspaces/"+item.ID+"/invites", nil, 200, &pending)
		if len(pending) == 1 && pending[0].ID == invite.ID {
			path = "/workspaces/" + item.ID
		}
	}
	if path == "" {
		t.Fatal("the new workspace has no pending owner invitation")
	}
	first := tokenFrom(invite.Link)
	invoke(t, server, admin, "POST", path+"/invites/"+invite.ID+"/resend", nil, 200, &invite)
	invoke(t, server, "", "POST", "/auth/invite", map[string]string{"token": first}, 410, nil)

	person, _ := verifyInvitation(t, server, invite.Link, "New owner", "")
	var own []workspaceRow
	invoke(t, server, person, "GET", "/workspaces", nil, 200, &own)
	if len(own) != 1 || "/workspaces/"+own[0].ID != path || own[0].Role == nil || *own[0].Role != "owner" {
		t.Fatalf("unexpected workspaces: %+v", own)
	}
	invoke(t, server, person, "POST", path+"/projects", map[string]string{"name": "First project"}, 201, nil)

	invoke(t, server, "", "POST", "/workspaces", map[string]string{"name": "Second"}, 401, nil)
	invoke(t, server, person, "POST", "/workspaces", map[string]string{"name": ""}, 422, nil)
	// The limit counts characters, so long Persian names fit.
	invoke(t, server, person, "POST", "/workspaces", map[string]string{"name": strings.Repeat("ک", 121)}, 422, nil)
	invoke(t, server, person, "POST", "/workspaces", map[string]string{"name": strings.Repeat("ک", 120)}, 201, nil)
	var second workspaceRow
	invoke(t, server, person, "POST", "/workspaces", map[string]string{"name": " Second "}, 201, &second)
	if second.Name != "Second" || second.Role == nil || *second.Role != "owner" {
		t.Fatalf("unexpected workspace: %+v", second)
	}
	invoke(t, server, person, "POST", "/workspaces/"+second.ID+"/projects", map[string]string{"name": "Second project"}, 201, nil)

	// Only Platform Admins can change an owner invitation, even for people who can invite to the workspace.
	form["email"] = newID() + "@example.test"
	invoke(t, server, admin, "POST", "/admin/workspaces", form, 201, &invite)
	var wid string
	if err := service.pool.QueryRow(t.Context(), "SELECT workspace_id FROM invitations WHERE id = $1", invite.ID).Scan(&wid); err != nil {
		t.Fatal(err)
	}
	if _, err := service.pool.Exec(t.Context(), "INSERT INTO workspace_members (workspace_id, user_id, role) SELECT $1, id, 'admin' FROM users WHERE email = $2", wid, email); err != nil {
		t.Fatal(err)
	}
	pending := "/workspaces/" + wid + "/invites/" + invite.ID
	invoke(t, server, person, "POST", pending+"/resend", nil, 403, nil)
	invoke(t, server, person, "DELETE", pending, nil, 403, nil)
	invoke(t, server, admin, "DELETE", pending, nil, 204, nil)
}
