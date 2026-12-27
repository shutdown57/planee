package app

import (
	"os"
	"slices"
	"testing"

	"planee/api/internal/db"
)

func TestWorkspaceActivity(t *testing.T) {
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
		return "/workspaces/" + workspaces[0].ID, cookie, email, account
	}
	local, owner, _, _ := setup("Activity workspace")
	other, viewer, email, account := setup("Other activity workspace")

	project := func(workspace, cookie, name string) string {
		t.Helper()
		var p db.Project
		invoke(t, server, cookie, "POST", workspace+"/projects", map[string]string{"name": name}, 201, &p)
		return workspace + "/projects/" + p.ID
	}
	sharedProject := project(local, owner, "Shared tasks")
	privateProject := project(local, owner, "Private tasks")
	otherProject := project(other, viewer, "Other tasks")
	var invite struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, server, owner, "POST", local+"/invites", map[string]string{"email": email}, 201, &invite)
	viewer, _ = verifyInvitation(t, server, invite.Link, "", viewer)
	invoke(t, server, owner, "POST", sharedProject+"/invites", map[string]string{"email": email}, 201, &invite)
	viewer, _ = verifyInvitation(t, server, invite.Link, "", viewer)

	create := func(path, cookie, title string) db.Task {
		t.Helper()
		var task db.Task
		invoke(t, server, cookie, "POST", path+"/tasks", map[string]string{"title": title}, 201, &task)
		return task
	}
	task := create(sharedProject, viewer, "Personal task")
	taskPath := sharedProject + "/tasks/" + task.ID
	invoke(t, server, viewer, "POST", taskPath+"/comments", map[string]string{"body": "Progress"}, 204, nil)
	invoke(t, server, viewer, "POST", taskPath+"/comments", map[string]string{"body": "Review"}, 204, nil)
	invoke(t, server, owner, "POST", taskPath+"/comments", map[string]string{"body": "Another person's comment"}, 204, nil)
	privateTask := create(privateProject, owner, "Private task")
	var agent struct{ ID string }
	var credential struct{ Token string }
	invoke(t, server, owner, "POST", local+"/agents", map[string]string{"name": "Activity agent"}, 201, &agent)
	invoke(t, server, owner, "POST", local+"/agents/"+agent.ID+"/token", nil, 201, &credential)
	for _, path := range []string{sharedProject, privateProject} {
		invoke(t, server, owner, "POST", path+"/agents/"+agent.ID, map[string]string{"role": "contributor"}, 204, nil)
		invoke(t, server, owner, "PUT", path+"/agents/"+agent.ID+"/grants", map[string][]string{"grants": {"tasks"}}, 204, nil)
	}
	for _, path := range []string{taskPath, privateProject + "/tasks/" + privateTask.ID} {
		status, _, err := agentRequest(server, credential.Token, "POST", "/agent"+path+"/comments", "activity-comment", map[string]string{"body": "Agent progress"})
		if err != nil || status != 200 {
			t.Fatalf("agent comment returned status %d, error %v", status, err)
		}
	}
	invoke(t, server, viewer, "PUT", taskPath, map[string]any{
		"title": task.Title, "status": task.Status, "priority": task.Priority, "archived": true, "version": task.Version,
	}, 200, nil)
	otherTask := create(otherProject, viewer, "Different workspace")
	invoke(t, server, owner, "PATCH", sharedProject, map[string]any{"name": "Shared tasks", "archived": true}, 200, nil)

	// Los Angeles midnight is 08:00 UTC before the DST change and 07:00 UTC after it.
	_, err = service.pool.Exec(t.Context(), `
		UPDATE task_entries AS entry SET created_at = fixture.recorded_at
		FROM (
			SELECT id, (ARRAY[
				'2025-03-09 07:59:59+00'::timestamptz, '2025-03-09 08:00:00+00'::timestamptz,
				'2025-03-10 06:59:59+00'::timestamptz, '2025-03-10 07:00:00+00'::timestamptz
			])[row_number() OVER (ORDER BY id)::int] AS recorded_at
			FROM task_entries WHERE task_id = $1 AND actor_id = $2
		) AS fixture
		WHERE entry.id = fixture.id`, task.ID, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.pool.Exec(t.Context(), "UPDATE task_entries SET created_at = '2025-03-09 08:00:00+00' WHERE task_id = $1 OR (task_id = $2 AND actor_id <> $3)", otherTask.ID, task.ID, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.pool.Exec(t.Context(), "UPDATE task_entries SET created_at = '2025-03-09 08:00:00+00' WHERE task_id = $1", privateTask.ID)
	if err != nil {
		t.Fatal(err)
	}

	type day struct {
		Date  string `json:"date"`
		Count int64  `json:"count"`
	}
	check := func(cookie, path, query string, expected ...day) {
		t.Helper()
		var days []day
		invoke(t, server, cookie, "GET", path+"/my-activity?"+query, nil, 200, &days)
		if days == nil || !slices.Equal(days, expected) {
			t.Fatalf("%s activity = %v, want %v", path, days, expected)
		}
	}
	query := "from=2025-03-08&to=2025-03-10&tz=America%2FLos_Angeles"
	check(viewer, local, query, day{"2025-03-08", 1}, day{"2025-03-09", 2})
	check(viewer, other, query, day{"2025-03-09", 1})
	check(viewer, local, "from=2025-03-08&to=2025-03-10&tz=UTC", day{"2025-03-09", 2})
	check(owner, local, query, day{"2025-03-09", 2})
	type visibleDay struct {
		Date  string `json:"date"`
		Human int64  `json:"human_count"`
		Agent int64  `json:"agent_count"`
	}
	checkVisible := func(cookie, path, query string, expected ...visibleDay) {
		t.Helper()
		var days []visibleDay
		invoke(t, server, cookie, "GET", path+"/activity?"+query, nil, 200, &days)
		if days == nil || !slices.Equal(days, expected) {
			t.Fatalf("%s visible activity = %v, want %v", path, days, expected)
		}
	}
	checkVisible(viewer, local, query, visibleDay{"2025-03-08", 1, 0}, visibleDay{"2025-03-09", 3, 1})
	checkVisible(owner, local, query, visibleDay{"2025-03-08", 1, 0}, visibleDay{"2025-03-09", 4, 2})
	checkVisible(viewer, other, query, visibleDay{"2025-03-09", 1, 0})
	invoke(t, server, "", "GET", local+"/my-activity?"+query, nil, 401, nil)
	invoke(t, server, "", "GET", local+"/activity?"+query, nil, 401, nil)
	for _, invalid := range []string{
		"from=2025-02-29&to=2025-03-10&tz=UTC",
		"from=2025-03-10&to=2025-03-10&tz=UTC",
		"from=2024-01-01&to=2025-03-10&tz=UTC",
		"from=2025-03-08&to=2025-03-10&tz=unknown",
	} {
		invoke(t, server, viewer, "GET", local+"/my-activity?"+invalid, nil, 422, nil)
		invoke(t, server, viewer, "GET", local+"/activity?"+invalid, nil, 422, nil)
	}
	invoke(t, server, owner, "DELETE", sharedProject+"/people/"+account.ID, nil, 204, nil)
	check(viewer, local, query)
	checkVisible(viewer, local, query)
	invoke(t, server, owner, "DELETE", local+"/people/"+account.ID, nil, 204, nil)
	invoke(t, server, viewer, "GET", local+"/my-activity?"+query, nil, 404, nil)
	invoke(t, server, viewer, "GET", local+"/activity?"+query, nil, 404, nil)
}
