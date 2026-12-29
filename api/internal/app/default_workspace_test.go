package app

import (
	"os"
	"testing"
)

func TestDefaultWorkspace(t *testing.T) {
	if os.Getenv("PLANEE_TEST_DATABASE_URL") == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	service := testService(t)
	server := service.HTTP()
	setup := func(name string) (cookie, wid, email string, user testUser) {
		t.Helper()
		email = newID() + "@example.test"
		link, err := service.Bootstrap(t.Context(), name, email)
		if err != nil {
			t.Fatal(err)
		}
		cookie, user = verifyInvitation(t, server, link, name+" owner", "")
		var items []struct{ ID string }
		invoke(t, server, cookie, "GET", "/workspaces", nil, 200, &items)
		return cookie, items[0].ID, email, user
	}
	set := func(cookie string, wid any, status int) {
		t.Helper()
		invoke(t, server, cookie, "PUT", "/default-workspace", map[string]any{"workspace_id": wid}, status, nil)
	}
	expect := func(cookie, want string) {
		t.Helper()
		var me struct {
			Default *string `json:"default_workspace_id"`
		}
		invoke(t, server, cookie, "GET", "/auth/me", nil, 200, &me)
		got := ""
		if me.Default != nil {
			got = *me.Default
		}
		if got != want {
			t.Fatalf("unexpected default workspace: got %q, want %q", got, want)
		}
	}
	// Sorts before the other workspace, like other people's workspaces can for a Platform Admin.
	other, otherID, _, _ := setup("0 Other")
	person, own, email, user := setup("Own")

	set("", own, 401)
	expect(person, "")
	set(person, own, 204)
	expect(person, own)
	expect(other, "")
	// Someone else's workspace gets the same answer as one that does not exist.
	set(person, otherID, 404)
	set(person, newID(), 404)
	set(person, 5, 400)
	expect(person, own)
	set(person, nil, 204)
	expect(person, "")

	// People who lose access keep working. The web app ignores a default that is not in their list.
	var invite struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, server, other, "POST", "/workspaces/"+otherID+"/invites", map[string]string{"email": email}, 201, &invite)
	person, _ = verifyInvitation(t, server, invite.Link, "Member", person)
	set(person, otherID, 204)
	invoke(t, server, other, "DELETE", "/workspaces/"+otherID+"/people/"+user.ID, nil, 204, nil)
	expect(person, otherID)
	type row struct {
		ID   string
		Role *string
	}
	var listed []row
	invoke(t, server, person, "GET", "/workspaces", nil, 200, &listed)
	if len(listed) != 1 || listed[0].ID != own {
		t.Fatalf("unexpected workspaces after losing access: %+v", listed)
	}
	set(person, otherID, 404)

	// Platform Admins can choose any workspace. Their own come first in the list.
	if _, err := service.SetPlatformAdmin(t.Context(), email, true); err != nil {
		t.Fatal(err)
	}
	var all []row
	invoke(t, server, person, "GET", "/workspaces", nil, 200, &all)
	if len(all) < 2 || all[0].ID != own || all[1].Role != nil {
		t.Fatalf("a Platform Admin's own workspace is not first: %+v", all)
	}
	set(person, otherID, 204)
	expect(person, otherID)

	invoke(t, server, other, "DELETE", "/workspaces/"+otherID, map[string]string{"name": "0 Other"}, 204, nil)
	expect(person, "")
}
