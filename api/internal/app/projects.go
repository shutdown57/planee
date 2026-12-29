package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (a *App) projects(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	items, err := a.q.ListProjects(c.Context(), db.ListProjectsParams{WorkspaceID: workspace(c), UserID: actor(c).ID})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

type projectForm struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Archived    bool   `json:"archived"`
}

func (f *projectForm) validate() error {
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" || utf8.RuneCountInString(f.Name) > 120 || utf8.RuneCountInString(f.Description) > 4000 {
		return problem(422, "projectName", "Enter a project name up to 120 characters and a description up to 4,000 characters")
	}
	return nil
}

func (a *App) createProject(c fiber.Ctx) error {
	var form projectForm
	if err := input(c, &form); err != nil {
		return err
	}
	if err := form.validate(); err != nil {
		return err
	}
	var created db.Project
	err := a.scoped(c, "create-project", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		var err error
		created, err = insertProject(ctx, q, workspace(c), form, actor(c).ID)
		return err
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(created)
}

func insertProject(ctx context.Context, q *db.Queries, wid string, form projectForm, managers ...string) (db.Project, error) {
	pid := newID()
	project, err := q.CreateProject(ctx, db.CreateProjectParams{ID: pid, WorkspaceID: wid, Name: form.Name, Description: form.Description})
	if err != nil {
		return project, err
	}
	for _, uid := range managers {
		if err := q.AddProjectMember(ctx, db.AddProjectMemberParams{ProjectID: pid, WorkspaceID: wid, UserID: uid, Role: "manager"}); err != nil {
			return project, err
		}
	}
	return project, q.CreateProjectChat(ctx, db.CreateProjectChatParams{ID: newID(), WorkspaceID: wid, ProjectID: ptr(pid)})
}

func (a *App) project(c fiber.Ctx) error {
	p, role, err := a.projectAccess(c.Context(), a.q, actor(c).ID, workspace(c), projectID(c), "read")
	if err != nil {
		return err
	}
	return c.JSON(struct {
		db.Project
		Role string `json:"role"`
	}{p, role})
}

func (a *App) updateProject(c fiber.Ctx) error {
	var form projectForm
	if err := input(c, &form); err != nil {
		return err
	}
	if err := form.validate(); err != nil {
		return err
	}
	var result db.Project
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if c.Get("If-Match") != "" {
			if err := requireProjectRevision(c, p); err != nil {
				return err
			}
		}
		var err error
		result, err = q.UpdateProject(ctx, db.UpdateProjectParams{ID: p.ID, WorkspaceID: p.WorkspaceID, Name: form.Name, Description: form.Description, Archived: form.Archived})
		if err != nil {
			return err
		}
		return a.audit(c, q, "project.updated", p.ID)
	})
	if err != nil {
		return err
	}
	result.Revision++
	return c.JSON(result)
}

func (a *App) myTasks(c fiber.Ctx) error {
	return a.assignedTasks(c, nil)
}

func (a *App) workspaceMyTasks(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	return a.assignedTasks(c, ptr(workspace(c)))
}

func (a *App) assignedTasks(c fiber.Ctx, wid *string) error {
	items, err := a.q.MyTasks(c.Context(), db.MyTasksParams{AssigneeID: ptr(actor(c).ID), WorkspaceID: wid})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) search(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	term := strings.TrimSpace(c.Query("q"))
	if term == "" {
		return c.JSON([]db.SearchTasksRow{})
	}
	if utf8.RuneCountInString(term) > 120 {
		return problem(422, "searchLength", "Search text is too long")
	}
	items, err := a.q.SearchTasks(c.Context(), db.SearchTasksParams{WorkspaceID: workspace(c), UserID: actor(c).ID, Term: term})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) tasks(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	ctx, pid := c.Context(), projectID(c)
	items, err := a.q.ListTasks(ctx, pid)
	if err != nil {
		return err
	}
	dependencies, err := a.q.ListDependencies(ctx, pid)
	if err != nil {
		return err
	}
	milestones, err := a.q.ListMilestones(ctx, pid)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"tasks": items, "dependencies": dependencies, "milestones": milestones})
}

func (a *App) task(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	ctx, id := c.Context(), c.Params("task")
	record, err := a.q.GetTask(ctx, db.GetTaskParams{ID: id, ProjectID: projectID(c)})
	if err != nil {
		return err
	}
	entries, err := a.q.ListEntries(ctx, id)
	if err != nil {
		return err
	}
	attachments, err := a.q.ListAttachments(ctx, id)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"task": record, "entries": entries, "attachments": attachments})
}

var statuses = []string{"todo", "progress", "blocked", "done"}
var priorities = []string{"none", "low", "medium", "high"}

type taskForm struct {
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	Priority    string      `json:"priority"`
	Assignee    *string     `json:"assignee_id"`
	Labels      []string    `json:"labels"`
	Start       pgtype.Date `json:"start_date"`
	Finish      pgtype.Date `json:"finish_date"`
	Version     int32       `json:"version"`
	Archived    bool        `json:"archived"`
}

func (f *taskForm) validate(ctx context.Context, q *db.Queries, pid string) error {
	f.Title = strings.TrimSpace(f.Title)
	if f.Title == "" || utf8.RuneCountInString(f.Title) > 200 || utf8.RuneCountInString(f.Description) > 12000 {
		return problem(422, "taskLength", "Provide a title up to 200 characters and a description up to 12,000 characters")
	}
	if !slices.Contains(statuses, f.Status) || !slices.Contains(priorities, f.Priority) {
		return problem(422, "statusPriority", "Choose a valid status and priority")
	}
	if (f.Start.Valid && !validDate(f.Start)) || (f.Finish.Valid && !validDate(f.Finish)) ||
		(f.Start.Valid && (!f.Finish.Valid || f.Start.Time.After(f.Finish.Time))) {
		return problem(422, "dateOrder", "The finish date must be the same as or after the start date")
	}
	if len(f.Labels) > 12 {
		return problem(422, "labelCount", "Use up to 12 labels")
	}
	labels := []string{}
	for _, label := range f.Labels {
		label = strings.TrimSpace(label)
		if utf8.RuneCountInString(label) > 40 {
			return problem(422, "labelLength", "Labels can contain up to 40 characters")
		}
		if label != "" && !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}
	f.Labels = labels
	if f.Assignee != nil {
		if _, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: pid, UserID: *f.Assignee}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return problem(422, "acceptedMember", "Choose an accepted project member")
			}
			return err
		}
	}
	return nil
}

func validDate(d pgtype.Date) bool {
	return d.Valid && d.InfinityModifier == pgtype.Finite && d.Time.Year() >= 1900 && d.Time.Year() <= 2200
}

func (a *App) createTask(c fiber.Ctx) error {
	form := taskForm{Status: "todo", Priority: "none"}
	if err := input(c, &form); err != nil {
		return err
	}
	var task db.Task
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		var err error
		task, err = a.insertTask(ctx, q, c, p, form)
		return err
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.Status(201).JSON(task)
}

func (a *App) insertTask(ctx context.Context, q *db.Queries, c fiber.Ctx, p db.Project, form taskForm) (db.Task, error) {
	if err := form.validate(ctx, q, p.ID); err != nil {
		return db.Task{}, err
	}
	task, err := q.CreateTask(ctx, db.CreateTaskParams{
		ID: newID(), ProjectID: p.ID, CreatedBy: actor(c).ID, Title: form.Title, Description: form.Description,
		Status: form.Status, Priority: form.Priority, AssigneeID: form.Assignee, Labels: form.Labels,
		StartDate: form.Start, FinishDate: form.Finish,
	})
	if err != nil {
		return task, err
	}
	if err := q.RecordTaskStatus(ctx, db.RecordTaskStatusParams{
		ProjectID: p.ID, TaskID: task.ID, ActorID: ptr(actor(c).ID),
		Kind: "created", Status: task.Status, Archived: task.Archived,
	}); err != nil {
		return task, err
	}
	if err := a.entry(ctx, q, c, task.ID, "activity", "Created the task"); err != nil {
		return task, err
	}
	if task.AssigneeID != nil && *task.AssigneeID != actor(c).ID {
		return task, a.taskNotice(ctx, q, p, task, []string{*task.AssigneeID}, "assignment", "You were assigned to "+task.Title)
	}
	return task, nil
}

func (a *App) updateTask(c fiber.Ctx) error {
	var form taskForm
	if err := input(c, &form); err != nil {
		return err
	}
	var task db.Task
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		old, err := q.GetTask(ctx, db.GetTaskParams{ID: c.Params("task"), ProjectID: p.ID})
		if err != nil {
			return err
		}
		task, err = a.storeTaskUpdate(ctx, q, c, p, old, form)
		return err
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.JSON(task)
}

func (a *App) storeTaskUpdate(ctx context.Context, q *db.Queries, c fiber.Ctx, p db.Project, old db.Task, form taskForm) (db.Task, error) {
	if err := form.validate(ctx, q, p.ID); err != nil {
		return db.Task{}, err
	}
	task, err := q.UpdateTask(ctx, db.UpdateTaskParams{
		ID: old.ID, ProjectID: p.ID, Title: form.Title, Description: form.Description, Status: form.Status,
		Priority: form.Priority, AssigneeID: form.Assignee, Labels: form.Labels, Archived: form.Archived,
		StartDate: form.Start, FinishDate: form.Finish, ExpectedVersion: form.Version,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return task, staleTask()
	}
	if err != nil {
		return task, err
	}
	return task, a.recordTaskChange(ctx, q, c, p, old, task)
}

// deleteTask removes a task and everything about it. Managers only, because nothing brings it back. The project audit
// keeps the title.
func (a *App) deleteTask(c fiber.Ctx) error {
	var form struct{ Version int32 }
	if err := input(c, &form); err != nil {
		return err
	}
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if p.Archived {
			return problem(409, "restoreToEdit", "Restore the project before changing its data")
		}
		task, err := q.GetTask(ctx, db.GetTaskParams{ID: c.Params("task"), ProjectID: p.ID})
		if err != nil {
			return err
		}
		if task.Version != form.Version {
			return staleTask()
		}
		for _, remove := range []func() error{
			func() error {
				return q.DeleteTaskNotifications(ctx, db.DeleteTaskNotificationsParams{WorkspaceID: p.WorkspaceID, Link: taskLink(p, task.ID)})
			},
			func() error {
				return q.DeleteTaskHistory(ctx, db.DeleteTaskHistoryParams{ProjectID: p.ID, TaskID: task.ID})
			},
			func() error { return q.DeleteTaskEntries(ctx, task.ID) },
			func() error { return q.DeleteTaskAttachments(ctx, task.ID) },
			func() error {
				return q.DeleteTaskDependencies(ctx, db.DeleteTaskDependenciesParams{ProjectID: p.ID, TaskID: task.ID})
			},
			func() error { return q.DeleteTask(ctx, db.DeleteTaskParams{ID: task.ID, ProjectID: p.ID}) },
			func() error { return a.audit(c, q, "task.deleted", task.Title) },
			func() error { return q.EnqueueEvent(ctx, "notification") },
		} {
			if err := remove(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func taskLink(p db.Project, id string) string { return projectURL(p.WorkspaceID, p.ID) + "?task=" + id }

func staleTask() error {
	return problem(409, "taskConflict", "This task changed. Reload the latest version and try again.")
}

func (a *App) moveTask(c fiber.Ctx) error {
	var form struct {
		Status  string `json:"status"`
		Before  string `json:"before_id"`
		Version int32  `json:"version"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	if !slices.Contains(statuses, form.Status) {
		return problem(422, "invalidStatus", "Choose a valid status")
	}
	var result db.Task
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		id := c.Params("task")
		old, err := q.GetTask(ctx, db.GetTaskParams{ID: id, ProjectID: p.ID})
		if err != nil {
			return err
		}
		if old.Archived || old.Version != form.Version {
			return staleTask()
		}
		column, err := q.ColumnRanks(ctx, db.ColumnRanksParams{ProjectID: p.ID, Status: form.Status})
		if err != nil {
			return err
		}
		column = slices.DeleteFunc(column, func(item db.ColumnRanksRow) bool { return item.ID == id })
		index := len(column)
		if form.Before != "" {
			index = slices.IndexFunc(column, func(item db.ColumnRanksRow) bool { return item.ID == form.Before })
			if index < 0 {
				return problem(409, "boardConflict", "The destination changed. Reload the board and try again.")
			}
		}
		shifted := db.SetTaskRanksParams{ProjectID: p.ID}
		for i, item := range column {
			rank := int64(i + 1)
			if i >= index {
				rank++
			}
			if item.Rank != rank {
				shifted.Ids = append(shifted.Ids, item.ID)
				shifted.Ranks = append(shifted.Ranks, rank)
			}
		}
		if len(shifted.Ids) > 0 {
			if err := q.SetTaskRanks(ctx, shifted); err != nil {
				return err
			}
		}
		result, err = q.MoveTask(ctx, db.MoveTaskParams{ID: id, ProjectID: p.ID, Status: form.Status,
			Rank: int64(index + 1), ExpectedVersion: form.Version})
		if err != nil {
			return err
		}
		return a.recordTaskChange(ctx, q, c, p, old, result)
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.JSON(result)
}

func (a *App) recordTaskChange(ctx context.Context, q *db.Queries, c fiber.Ctx, p db.Project, old, task db.Task) error {
	if old.Status != task.Status || old.Archived != task.Archived {
		if err := q.RecordTaskStatus(ctx, db.RecordTaskStatusParams{
			ProjectID: p.ID, TaskID: task.ID, ActorID: ptr(actor(c).ID), Kind: "changed",
			PreviousStatus: &old.Status, Status: task.Status,
			PreviousArchived: &old.Archived, Archived: task.Archived,
		}); err != nil {
			return err
		}
	}
	changes := []string{}
	assignment := !sameAssignee(old.AssigneeID, task.AssigneeID)
	if assignment {
		changes = append(changes, "assignee")
	}
	if old.Title != task.Title || old.Description != task.Description || old.Priority != task.Priority || !slices.Equal(old.Labels, task.Labels) {
		changes = append(changes, "task details")
	}
	if old.Rank != task.Rank && old.Status == task.Status {
		changes = append(changes, "board position")
	}
	if old.Status != task.Status {
		changes = append(changes, "status to "+statusName(task.Status))
	}
	if old.StartDate != task.StartDate || old.FinishDate != task.FinishDate {
		changes = append(changes, "schedule")
	}
	if old.Archived != task.Archived {
		activity := "Restored the task"
		if task.Archived {
			activity = "Archived the task"
		}
		return a.entry(ctx, q, c, task.ID, "activity", activity)
	}
	if len(changes) == 0 {
		return nil
	}
	if err := a.entry(ctx, q, c, task.ID, "activity", "Changed "+strings.Join(changes, ", ")); err != nil {
		return err
	}
	if !assignment && old.Status == task.Status && old.StartDate == task.StartDate && old.FinishDate == task.FinishDate {
		return nil
	}
	recipients := []string{old.CreatedBy}
	if old.AssigneeID != nil {
		recipients = append(recipients, *old.AssigneeID)
	}
	if task.AssigneeID != nil {
		uid := *task.AssigneeID
		if assignment && uid != actor(c).ID {
			if err := a.taskNotice(ctx, q, p, task, []string{uid}, "assignment", "You were assigned to "+task.Title); err != nil {
				return err
			}
			recipients = slices.DeleteFunc(recipients, func(id string) bool { return id == uid })
		} else {
			recipients = append(recipients, uid)
		}
	}
	recipients = slices.DeleteFunc(recipients, func(id string) bool { return id == actor(c).ID })
	return a.taskNotice(ctx, q, p, task, recipients, "task_updated", "Updated "+task.Title)
}

func statusName(status string) string {
	return map[string]string{"todo": "To do", "progress": "In progress", "blocked": "Blocked", "done": "Done"}[status]
}

func sameAssignee(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (a *App) entry(ctx context.Context, q *db.Queries, c fiber.Ctx, task, kind, body string) error {
	return q.CreateEntry(ctx, db.CreateEntryParams{TaskID: task, ActorID: actor(c).ID, Kind: kind, Body: body})
}

func (a *App) taskNotice(ctx context.Context, q *db.Queries, p db.Project, task db.Task, recipients []string, kind, body string) error {
	allowed := []string{}
	for _, recipient := range recipients {
		if _, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: p.ID, UserID: recipient}); err == nil {
			allowed = append(allowed, recipient)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	return a.notify(ctx, q, allowed, db.CreateNotificationParams{
		WorkspaceID: p.WorkspaceID, ProjectID: &p.ID, Kind: kind, Body: body,
		Link: taskLink(p, task.ID),
	})
}

func (a *App) addComment(c fiber.Ctx) error {
	var form struct {
		Body     string   `json:"body"`
		Mentions []string `json:"mentions"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	form.Body = strings.TrimSpace(form.Body)
	if form.Body == "" || utf8.RuneCountInString(form.Body) > 4000 || len(form.Mentions) > 20 {
		return problem(422, "commentLength", "Write a comment up to 4,000 characters")
	}
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		task, err := q.GetTask(ctx, db.GetTaskParams{ID: c.Params("task"), ProjectID: p.ID})
		if err != nil {
			return err
		}
		if task.Archived {
			return problem(409, "restoreToComment", "Restore the task before adding a comment")
		}
		if err := a.entry(ctx, q, c, task.ID, "comment", form.Body); err != nil {
			return err
		}
		mentions := slices.DeleteFunc(form.Mentions, func(id string) bool { return id == actor(c).ID })
		if err := a.taskNotice(ctx, q, p, task, mentions, "mention", "You were mentioned on "+task.Title); err != nil {
			return err
		}
		recipients := []string{task.CreatedBy}
		if task.AssigneeID != nil {
			recipients = append(recipients, *task.AssigneeID)
		}
		recipients = slices.DeleteFunc(recipients, func(id string) bool { return slices.Contains(mentions, id) || id == actor(c).ID })
		return a.taskNotice(ctx, q, p, task, recipients, "comment", "New comment on "+task.Title)
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) addDependency(c fiber.Ctx) error {
	var form struct {
		Predecessor string `json:"predecessor_id"`
		Successor   string `json:"successor_id"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		return insertDependency(ctx, q, db.AddDependencyParams{ProjectID: p.ID, PredecessorID: form.Predecessor, SuccessorID: form.Successor})
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func insertDependency(ctx context.Context, q *db.Queries, edge db.AddDependencyParams) error {
	if edge.PredecessorID == edge.SuccessorID {
		return problem(422, "dependencyCycle", "This dependency would create a cycle")
	}
	for _, id := range []string{edge.PredecessorID, edge.SuccessorID} {
		t, err := q.GetTask(ctx, db.GetTaskParams{ID: id, ProjectID: edge.ProjectID})
		if err != nil {
			return err
		}
		if t.Archived {
			return problem(422, "activeTasks", "Choose two active tasks")
		}
	}
	cycle, err := q.WouldCycle(ctx, db.WouldCycleParams{ProjectID: edge.ProjectID, PredecessorID: edge.PredecessorID, SuccessorID: edge.SuccessorID})
	if err != nil {
		return err
	}
	if cycle {
		return problem(422, "dependencyCycle", "This dependency would create a cycle")
	}
	return q.AddDependency(ctx, edge)
}

func (a *App) removeDependency(c fiber.Ctx) error {
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		return q.DeleteDependency(ctx, db.DeleteDependencyParams{ProjectID: p.ID, PredecessorID: c.Params("predecessor"), SuccessorID: c.Params("successor")})
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) createMilestone(c fiber.Ctx) error { return a.saveMilestone(c, "") }
func (a *App) updateMilestone(c fiber.Ctx) error { return a.saveMilestone(c, c.Params("milestone")) }

func (a *App) saveMilestone(c fiber.Ctx, id string) error {
	var form struct {
		Title string
		Date  pgtype.Date
	}
	if err := input(c, &form); err != nil {
		return err
	}
	form.Title = strings.TrimSpace(form.Title)
	if form.Title == "" || utf8.RuneCountInString(form.Title) > 200 || !validDate(form.Date) {
		return problem(422, "milestoneDetails", "Enter a milestone title and calendar date")
	}
	var result db.Milestone
	status := 200
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if id != "" && c.Get("If-Match") != "" {
			if err := requireProjectRevision(c, p); err != nil {
				return err
			}
		}
		var err error
		if id == "" {
			status = 201
			result, err = q.CreateMilestone(ctx, db.CreateMilestoneParams{ID: newID(), ProjectID: p.ID, Title: form.Title, Date: form.Date})
		} else {
			result, err = q.UpdateMilestone(ctx, db.UpdateMilestoneParams{ID: id, ProjectID: p.ID, Title: form.Title, Date: form.Date})
		}
		return err
	})
	if err != nil {
		return err
	}
	return c.Status(status).JSON(result)
}

func (a *App) removeMilestone(c fiber.Ctx) error {
	err := a.scoped(c, "work", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if c.Get("If-Match") != "" {
			if err := requireProjectRevision(c, p); err != nil {
				return err
			}
		}
		return changed(q.DeleteMilestone(ctx, db.DeleteMilestoneParams{ID: c.Params("milestone"), ProjectID: p.ID}))
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) httpDeadline() (context.Context, context.CancelFunc) {
	return context.WithTimeout(a.lifecycle, 5*time.Second)
}
