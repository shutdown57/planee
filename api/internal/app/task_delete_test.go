package app

import (
	"os"
	"testing"

	"planee/api/internal/db"
)

func TestDeleteTask(t *testing.T) {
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
	link, err := service.Bootstrap(t.Context(), "Task deletion", newID()+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	manager, _ := verifyInvitation(t, server, link, "Manager", "")
	var workspaces []struct{ ID string }
	invoke(t, server, manager, "GET", "/workspaces", nil, 200, &workspaces)
	base := "/workspaces/" + workspaces[0].ID
	var project struct{ ID string }
	invoke(t, server, manager, "POST", base+"/projects", map[string]string{"name": "Deletion"}, 201, &project)
	path := base + "/projects/" + project.ID

	email := newID() + "@example.test"
	var invitation struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, server, manager, "POST", base+"/invites", map[string]string{"email": email, "role": "member"}, 201, &invitation)
	helper, person := verifyInvitation(t, server, invitation.Link, "Helper", "")
	invoke(t, server, helper, "GET", path, nil, 404, nil)
	invoke(t, server, manager, "POST", path+"/invites", map[string]string{"email": email, "role": "contributor"}, 201, &invitation)
	session := invoke(t, server, helper, "POST", "/auth/accept-invite", map[string]string{"token": tokenFrom(invitation.Link)}, 200, nil).Cookies()[0]
	helper = session.Name + "=" + session.Value

	create := func(title string) db.Task {
		t.Helper()
		var task db.Task
		invoke(t, server, manager, "POST", path+"/tasks", map[string]any{"title": title, "status": "todo", "priority": "none", "labels": []string{}, "assignee_id": person.ID}, 201, &task)
		return task
	}
	first, second, third := create("کار نخست"), create("Second"), create("Third")
	for _, pair := range [][2]string{{first.ID, second.ID}, {third.ID, first.ID}, {third.ID, second.ID}} {
		invoke(t, server, manager, "POST", path+"/dependencies", map[string]string{"predecessor_id": pair[0], "successor_id": pair[1]}, 204, nil)
	}
	invoke(t, server, manager, "POST", path+"/tasks/"+first.ID+"/comments", map[string]any{"body": "Note", "mentions": []string{person.ID}}, 204, nil)
	attach(t, server, manager, path+"/tasks/"+first.ID, "notes.md", []byte("# Notes"), 201)
	about := func(id string) (total int) {
		t.Helper()
		if err := service.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM tasks WHERE id = $1) + (SELECT count(*) FROM task_entries WHERE task_id = $1)
			+ (SELECT count(*) FROM task_status_history WHERE task_id = $1) + (SELECT count(*) FROM dependencies WHERE $1 IN (predecessor_id, successor_id))
			+ (SELECT count(*) FROM task_attachments WHERE task_id = $1)
			+ (SELECT count(*) FROM notifications WHERE link LIKE '%?task=' || $1)`, id).Scan(&total); err != nil {
			t.Fatal(err)
		}
		return total
	}
	if about(first.ID) < 8 {
		t.Fatalf("the test task has too little attached: %d", about(first.ID))
	}
	kept := about(second.ID)

	// Contributors, outsiders and old copies of the task cannot delete it.
	body := func(version int32) map[string]any { return map[string]any{"version": version} }
	target := path + "/tasks/" + first.ID
	invoke(t, server, helper, "DELETE", target, body(first.Version), 403, nil)
	invoke(t, server, "", "DELETE", target, body(first.Version), 401, nil)
	invoke(t, server, manager, "DELETE", target, body(first.Version+1), 409, nil)
	invoke(t, server, manager, "DELETE", target, nil, 400, nil)
	invoke(t, server, manager, "DELETE", path+"/tasks/"+newID(), body(1), 404, nil)
	if _, err := service.pool.Exec(t.Context(), "UPDATE projects SET archived = true WHERE id = $1", project.ID); err != nil {
		t.Fatal(err)
	}
	invoke(t, server, manager, "DELETE", target, body(first.Version), 409, nil)
	if _, err := service.pool.Exec(t.Context(), "UPDATE projects SET archived = false WHERE id = $1", project.ID); err != nil {
		t.Fatal(err)
	}

	invoke(t, server, manager, "DELETE", target, body(first.Version), 204, nil)
	if about(first.ID) != 0 {
		t.Fatal("something about the task is left")
	}
	if about(second.ID) != kept-1 { // Only the dependency on the deleted task is gone.
		t.Fatalf("another task changed: %d, want %d", about(second.ID), kept-1)
	}
	invoke(t, server, manager, "GET", target, nil, 404, nil)
	invoke(t, server, manager, "DELETE", target, body(first.Version), 404, nil)
	invoke(t, server, manager, "GET", path+"/tasks/"+second.ID, nil, 200, nil)
	var events []db.AuditListRow
	invoke(t, server, manager, "GET", path+"/audit", nil, 200, &events)
	if len(events) == 0 || events[0].Action != "task.deleted" || events[0].Subject != "کار نخست" || events[0].ActorName == nil {
		t.Fatalf("the deletion is not in the audit: %+v", events)
	}
}
