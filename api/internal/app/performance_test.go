package app

import (
	"os"
	"slices"
	"testing"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

func openTestWorkspace(t *testing.T, name string) (*fiber.App, string, string) {
	t.Helper()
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
	link, err := service.Bootstrap(t.Context(), name, newID()+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := verifyInvitation(t, server, link, "Owner", "")
	var workspaces []struct{ ID string }
	invoke(t, server, owner, "GET", "/workspaces", nil, 200, &workspaces)
	return server, owner, "/workspaces/" + workspaces[0].ID
}

func TestMoveTaskKeepsColumnOrder(t *testing.T) {
	server, owner, workspace := openTestWorkspace(t, "Board order")
	var project struct{ ID string }
	invoke(t, server, owner, "POST", workspace+"/projects", map[string]string{"name": "Board"}, 201, &project)
	path := workspace + "/projects/" + project.ID
	ids := map[string]string{}
	create := func(title, status string) {
		var task db.Task
		invoke(t, server, owner, "POST", path+"/tasks", map[string]string{"title": title, "status": status}, 201, &task)
		ids[title] = task.ID
	}
	for _, title := range []string{"a", "b", "c", "d"} {
		create(title, "todo")
	}
	create("x", "progress")
	create("y", "progress")

	board := func() map[string]db.Task {
		var work struct{ Tasks []db.Task }
		invoke(t, server, owner, "GET", path+"/tasks", nil, 200, &work)
		tasks := map[string]db.Task{}
		for _, task := range work.Tasks {
			tasks[task.Title] = task
		}
		return tasks
	}
	column := func(status string) []string {
		tasks := board()
		order := []string{}
		for title, task := range tasks {
			if task.Status == status && !task.Archived {
				order = append(order, title)
			}
		}
		slices.SortFunc(order, func(a, b string) int { return int(tasks[a].Rank - tasks[b].Rank) })
		return order
	}
	for _, tc := range []struct {
		name, task, status, before string
		todo, progress             []string
	}{
		{"to the front", "d", "todo", "a", []string{"d", "a", "b", "c"}, []string{"x", "y"}},
		{"to the middle", "d", "todo", "c", []string{"a", "b", "d", "c"}, []string{"x", "y"}},
		{"to the end", "a", "todo", "", []string{"b", "d", "c", "a"}, []string{"x", "y"}},
		{"across columns", "d", "progress", "y", []string{"b", "c", "a"}, []string{"x", "d", "y"}},
		{"across to the end", "b", "progress", "", []string{"c", "a"}, []string{"x", "d", "y", "b"}},
	} {
		before := board()
		body := map[string]any{"status": tc.status, "version": before[tc.task].Version}
		if tc.before != "" {
			body["before_id"] = ids[tc.before]
		}
		invoke(t, server, owner, "POST", path+"/tasks/"+ids[tc.task]+"/move", body, 200, nil)
		if todo, progress := column("todo"), column("progress"); !slices.Equal(todo, tc.todo) || !slices.Equal(progress, tc.progress) {
			t.Fatalf("%s: todo=%v progress=%v", tc.name, todo, progress)
		}
		for title, task := range board() {
			want := before[title].Version
			if title == tc.task {
				want++
			}
			if task.Version != want {
				t.Fatalf("%s: %s version = %d, want %d", tc.name, title, task.Version, want)
			}
		}
	}
	version := board()["a"].Version
	invoke(t, server, owner, "POST", path+"/tasks/"+ids["a"]+"/move", map[string]any{"status": "todo", "version": version - 1}, 409, nil)
	invoke(t, server, owner, "POST", path+"/tasks/"+ids["a"]+"/move", map[string]any{"status": "todo", "version": version, "before_id": ids["x"]}, 409, nil)
	if todo := column("todo"); !slices.Equal(todo, []string{"c", "a"}) {
		t.Fatalf("rejected moves changed the board: %v", todo)
	}
}

func TestNotificationAccessIsCheckedForEveryBatch(t *testing.T) {
	server, owner, workspace := openTestWorkspace(t, "Notice access")
	var invitation struct {
		Link string `json:"development_link"`
	}
	email := newID() + "@example.test"
	invoke(t, server, owner, "POST", workspace+"/invites", map[string]string{"email": email}, 201, &invitation)
	member, person := verifyInvitation(t, server, invitation.Link, "Member", "")
	paths := []string{}
	for _, name := range []string{"Kept", "Removed"} {
		var project struct{ ID string }
		invoke(t, server, owner, "POST", workspace+"/projects", map[string]string{"name": name}, 201, &project)
		path := workspace + "/projects/" + project.ID
		invoke(t, server, owner, "POST", path+"/invites", map[string]string{"email": email}, 201, &invitation)
		member, _ = verifyInvitation(t, server, invitation.Link, "", member)
		for range 3 {
			invoke(t, server, owner, "POST", path+"/tasks", map[string]any{"title": name, "assignee_id": person.ID}, 201, nil)
		}
		paths = append(paths, path)
	}
	assigned := func() map[string]int {
		var page struct{ Items []db.Notification }
		invoke(t, server, member, "GET", "/notifications", nil, 200, &page)
		counts := map[string]int{}
		for _, item := range page.Items {
			if item.Kind == "assignment" {
				counts[item.Body]++
			}
		}
		return counts
	}
	if got := assigned(); got["You were assigned to Kept"] != 3 || got["You were assigned to Removed"] != 3 {
		t.Fatalf("before removal: %v", got)
	}
	invoke(t, server, owner, "DELETE", paths[1]+"/people/"+person.ID, nil, 204, nil)
	if got := assigned(); got["You were assigned to Kept"] != 3 || got["You were assigned to Removed"] != 0 {
		t.Fatalf("after removal: %v", got)
	}
}
