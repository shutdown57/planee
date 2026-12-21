package app

import (
	"os"
	"slices"
	"testing"

	"planee/api/internal/db"
)

func TestMyTasksWorkspaceScopes(t *testing.T) {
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
	setup := func(name string) (string, string, string, testUser) {
		t.Helper()
		email := newID() + "@example.test"
		link, err := service.Bootstrap(t.Context(), name, email)
		if err != nil {
			t.Fatal(err)
		}
		cookie, account := verifyInvitation(t, server, link, name+" owner", "")
		var workspaces []struct{ ID string }
		invoke(t, server, cookie, "GET", "/workspaces", nil, 200, &workspaces)
		return "/workspaces/" + workspaces[0].ID, email, cookie, account
	}
	local, email, user, account := setup("My workspace")
	other, _, owner, otherAccount := setup("Hallmark visual baseline")
	var invite struct {
		Link string `json:"development_link"`
	}
	invoke(t, server, owner, "POST", other+"/invites", map[string]string{"email": email}, 201, &invite)
	user, _ = verifyInvitation(t, server, invite.Link, "", user)
	project := func(workspace, cookie, name string) string {
		t.Helper()
		var p db.Project
		invoke(t, server, cookie, "POST", workspace+"/projects", map[string]string{"name": name}, 201, &p)
		return workspace + "/projects/" + p.ID
	}
	localProject := project(local, user, "My delivery")
	otherProject := project(other, owner, "Hallmark delivery")
	archivedProject := project(local, user, "Archived project")
	privateProject := project(other, owner, "Private project")
	invoke(t, server, owner, "POST", otherProject+"/invites", map[string]string{"email": email}, 201, &invite)
	user, _ = verifyInvitation(t, server, invite.Link, "", user)

	create := func(project, cookie, title, assignee, status string) db.Task {
		t.Helper()
		var task db.Task
		invoke(t, server, cookie, "POST", project+"/tasks", map[string]string{
			"title": title, "assignee_id": assignee, "status": status,
		}, 201, &task)
		return task
	}
	one := create(localProject, user, "Local assignment", account.ID, "todo")
	two := create(otherProject, owner, "Other completed assignment", account.ID, "done")
	archived := create(localProject, user, "Archived assignment", account.ID, "todo")
	create(archivedProject, user, "Assignment in archived project", account.ID, "todo")
	create(otherProject, owner, "Different assignee", otherAccount.ID, "todo")
	create(privateProject, owner, "Private assignment", otherAccount.ID, "todo")
	invoke(t, server, user, "PUT", localProject+"/tasks/"+archived.ID, map[string]any{
		"title": archived.Title, "status": archived.Status, "priority": archived.Priority, "assignee_id": account.ID,
		"archived": true, "version": archived.Version,
	}, 200, nil)
	invoke(t, server, user, "PATCH", archivedProject, map[string]any{"name": "Archived project", "archived": true}, 200, nil)

	check := func(path string, expected ...string) []db.MyTasksRow {
		t.Helper()
		var rows []db.MyTasksRow
		invoke(t, server, user, "GET", path, nil, 200, &rows)
		got := make([]string, 0, len(rows))
		for _, row := range rows {
			got = append(got, row.ID)
		}
		slices.Sort(got)
		slices.Sort(expected)
		if rows == nil || !slices.Equal(got, expected) {
			t.Fatalf("%s assignments = %v, want %v", path, got, expected)
		}
		return rows
	}
	check(local+"/my-tasks", one.ID)
	rows := check(other+"/my-tasks", two.ID)
	if rows[0].WorkspaceName != "Hallmark visual baseline" || rows[0].ProjectName != "Hallmark delivery" || rows[0].Status != "done" {
		t.Fatalf("missing assignment context: %+v", rows[0])
	}
	check("/my-tasks", one.ID, two.ID)
	invoke(t, server, user, "GET", "/workspaces/"+newID()+"/my-tasks", nil, 404, nil)
	invoke(t, server, "", "GET", "/my-tasks", nil, 401, nil)

	invoke(t, server, owner, "DELETE", other+"/people/"+account.ID, nil, 204, nil)
	invoke(t, server, user, "GET", other+"/my-tasks", nil, 404, nil)
	check("/my-tasks", one.ID)
	if _, err := service.SetPlatformAdmin(t.Context(), email, true); err != nil {
		t.Fatal(err)
	}
	check(other + "/my-tasks")
	check("/my-tasks", one.ID)
	invoke(t, server, user, "GET", privateProject, nil, 404, nil)
}
