package app

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

type agentContextKey int

const (
	agentMutationKey agentContextKey = iota
	agentWriteScopeKey
	skipProjectRevisionKey
)

type agentWriteScope struct {
	queries *db.Queries
	project db.Project
}

var agentGrants = []string{"tasks", "settings", "chat", "invitations", "membership", "audit"}

func isManagerGrant(grant string) bool { return grant != "tasks" && grant != "chat" }

func (a *App) agentProjectWorkRoutes(p fiber.Router) {
	p.Get("/people", a.agentProjectPeople)
	p.Get("/board", a.agentBoard)
	p.Get("/dependencies", a.agentDependencies)
	p.Get("/milestones", a.agentMilestones)
	p.Get("/aging-work", a.agentAgingWork)
	p.Get("/audit", a.agentProjectRead("audit", a.agentAudit))
	p.Get("/chat", a.agentProjectRead("chat", a.agentChatHistory))
	p.Get("/invites", a.agentProjectRead("invitations", a.agentInvitations))
	p.Post("/tasks", a.agentProjectWrite("tasks", "task.create", 201, a.agentCreateTask))
	p.Patch("/tasks/:task", a.agentProjectWrite("tasks", "task.edit", 200, a.agentEditTask))
	p.Post("/tasks/:task/move", a.agentProjectWrite("tasks", "task.move", 200, a.moveTask))
	p.Post("/tasks/:task/comments", a.agentProjectWrite("tasks", "task.comment", 200, a.addComment))
	p.Post("/dependencies", a.agentProjectWrite("tasks", "dependency.add", 200, a.addDependency))
	p.Delete("/dependencies/:predecessor/:successor", a.agentProjectWrite("tasks", "dependency.remove", 200, a.agentRemoveDependency))
	p.Post("/milestones", a.agentProjectWrite("tasks", "milestone.create", 201, a.createMilestone))
	p.Put("/milestones/:milestone", a.agentProjectWrite("tasks", "milestone.edit", 200, a.updateMilestone))
	p.Delete("/milestones/:milestone", a.agentProjectWrite("tasks", "milestone.remove", 200, a.removeMilestone))
	p.Patch("/", a.agentProjectWrite("settings", "project.edit", 200, a.agentEditProject))
	p.Put("/lead", a.agentProjectWrite("settings", "project.lead", 200, a.setProjectLead))
	p.Post("/chat", a.agentProjectWrite("chat", "chat.send", 201, a.agentSendChat))
	p.Post("/chat/read", a.agentProjectWrite("chat", "chat.read", 200, a.agentMarkChatRead))
	p.Post("/invites", a.agentInvitationWrite("invitation.create", 201))
	p.Post("/invites/:invite/resend", a.agentInvitationWrite("invitation.resend", 200))
	p.Delete("/invites/:invite", a.agentProjectWrite("invitations", "invitation.revoke", 200, a.agentRevokeInvite))
	p.Delete("/people/:person", a.agentProjectWrite("membership", "member.remove", 200, a.agentRemoveMember))
}

func (a *App) agentProject(c fiber.Ctx) error {
	role, err := a.require(c, "read")
	if err != nil {
		return err
	}
	p, err := a.q.GetProject(c.Context(), db.GetProjectParams{ID: projectID(c), WorkspaceID: workspace(c)})
	if err != nil {
		return err
	}
	grants, err := a.q.ProjectAgentGrants(c.Context(), db.ProjectAgentGrantsParams{ProjectID: p.ID, UserID: actor(c).ID})
	if err != nil {
		return err
	}
	grants = slices.DeleteFunc(append([]string{}, grants...), func(grant string) bool { return role != "manager" && isManagerGrant(grant) })
	return c.JSON(struct {
		db.Project
		Role   string   `json:"role"`
		Grants []string `json:"grants"`
	}{p, role, grants})
}

func (a *App) projectRevision(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	p, err := a.q.GetProject(c.Context(), db.GetProjectParams{ID: projectID(c), WorkspaceID: workspace(c)})
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"revision": p.Revision})
}

func (a *App) saveAgentProjectGrants(c fiber.Ctx) error {
	var form struct {
		Grants []string `json:"grants"`
	}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	if form.Grants == nil {
		return problem(422, "agentGrants", "Supply the full list of grants or an empty list")
	}
	seen := map[string]bool{}
	for _, grant := range form.Grants {
		if !slices.Contains(agentGrants, grant) || seen[grant] {
			return problem(422, "agentGrants", "Use distinct supported project grants")
		}
		seen[grant] = true
	}
	id := c.Params("agent")
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if _, err := q.AgentInWorkspace(ctx, db.AgentInWorkspaceParams{WorkspaceID: p.WorkspaceID, UserID: id}); err != nil {
			return err
		}
		role, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: p.ID, UserID: id})
		if err != nil {
			return err
		}
		previous, err := q.ProjectAgentGrants(ctx, db.ProjectAgentGrantsParams{ProjectID: p.ID, UserID: id})
		if err != nil {
			return err
		}
		for _, grant := range form.Grants {
			if role != "manager" && isManagerGrant(grant) {
				return problem(422, "agentGrants", "This grant requires a project Manager role")
			}
			if p.Archived && !slices.Contains(previous, grant) {
				return problem(409, "restoreToEdit", "Restore the project before adding grants")
			}
		}
		slices.Sort(form.Grants)
		if err := changed(q.SetProjectAgentGrants(ctx, db.SetProjectAgentGrantsParams{ProjectID: p.ID, UserID: id, AgentGrants: form.Grants})); err != nil {
			return err
		}
		return a.audit(c, q, "agent.project.grants", id+" "+strings.Join(form.Grants, ","))
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) checkProjectGrant(ctx context.Context, q *db.Queries, pid, uid, grant string) error {
	role, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: pid, UserID: uid})
	if err != nil {
		return err
	}
	grants, err := q.ProjectAgentGrants(ctx, db.ProjectAgentGrantsParams{ProjectID: pid, UserID: uid})
	if err != nil {
		return err
	}
	if !slices.Contains(grants, grant) || (isManagerGrant(grant) && role != "manager") {
		return problem(403, "agentProjectGrantRequired", "This operation requires the project grant: "+grant)
	}
	return nil
}

func (a *App) agentProjectRead(grant string, read fiber.Handler) fiber.Handler {
	return func(c fiber.Ctx) error {
		if _, err := a.require(c, "read"); err != nil {
			return err
		}
		if err := a.checkProjectGrant(c.Context(), a.q, projectID(c), actor(c).ID, grant); err != nil {
			return err
		}
		return read(c)
	}
}

func (a *App) agentProjectWrite(grant, operation string, status int, write fiber.Handler) fiber.Handler {
	return func(c fiber.Ctx) error {
		return a.runAgentProjectWrite(c, grant, operation, status, write, nil)
	}
}

func (a *App) runAgentProjectWrite(c fiber.Ctx, grant, operation string, status int, write fiber.Handler, afterCommit func(db.GetAgentReceiptParams, json.RawMessage) json.RawMessage) error {
	key, err := agentRequestKey(c)
	if err != nil {
		return err
	}
	target := []string{}
	for _, param := range []string{"task", "milestone", "predecessor", "successor", "person", "invite"} {
		if value := c.Params(param); value != "" {
			if !planeeIDPattern.MatchString(value) {
				return fiber.ErrNotFound
			}
			target = append(target, value)
		}
	}
	body := map[string]json.RawMessage{}
	if c.Method() != fiber.MethodDelete || len(c.Body()) != 0 {
		if err := agentInput(c, &body); err != nil {
			return err
		}
	}
	if err := validateAgentMutationFields(operation, body); err != nil {
		return err
	}
	if c.Method() == fiber.MethodDelete && len(body) > 0 {
		return problem(400, "invalidBody", "This operation takes its target from the URL")
	}
	request := struct {
		Target   []string
		Body     map[string]json.RawMessage
		Revision string
	}{target, body, c.Get("If-Match")}
	params := db.GetAgentReceiptParams{AgentID: actor(c).ID, Operation: operation, ScopeID: projectID(c), RequestKey: key}
	c.Locals(agentMutationKey, true)
	var payload json.RawMessage
	executed := false
	err = a.scoped(c, "manageAgentWrite", func(ctx context.Context, q *db.Queries, p db.Project) error {
		executed = false
		if err := a.checkProjectGrant(ctx, q, p.ID, actor(c).ID, grant); err != nil {
			return err
		}
		var err error
		payload, err = agentReceipt(ctx, q, params, request, func() (any, error) {
			if p.Archived && !slices.Contains([]string{"project.edit", "invitation.revoke", "member.remove", "chat.read"}, operation) {
				return nil, problem(409, "restoreToEdit", "Restore the project before changing its data")
			}
			switch operation {
			case "milestone.edit", "milestone.remove", "project.edit", "project.lead":
				if err := requireProjectRevision(c, p); err != nil {
					return nil, err
				}
			}
			c.Locals(agentWriteScopeKey, agentWriteScope{q, p})
			writeErr := write(c)
			c.Locals(agentWriteScopeKey, nil)
			if writeErr != nil {
				return nil, writeErr
			}
			if err := a.auditAgentProjectWrite(c, q, operation, p.ID, target, body); err != nil {
				return nil, err
			}
			if operation != "chat.read" && operation != "chat.send" && c.Locals(skipProjectRevisionKey) == nil {
				if _, err := q.BumpProjectRevision(ctx, p.ID); err != nil {
					return nil, err
				}
			}
			executed = true
			if c.Response().StatusCode() == 204 {
				return fiber.Map{"ok": true}, nil
			}
			return json.RawMessage(slices.Clone(c.Response().Body())), nil
		})
		return err
	})
	if err != nil {
		return err
	}
	if executed {
		if afterCommit != nil {
			payload = afterCommit(params, payload)
		}
		a.wake.notify()
	}
	return c.Status(status).JSON(payload)
}

func (a *App) auditAgentProjectWrite(c fiber.Ctx, q *db.Queries, operation, pid string, targets []string, input map[string]json.RawMessage) error {
	switch operation {
	case "project.lead", "invitation.revoke", "member.remove":
		// These operations already write audit entries through the shared handler.
		return nil
	}
	subject := strings.Join(targets, "/")
	if subject == "" {
		switch operation {
		case "dependency.add":
			var predecessor, successor string
			_ = json.Unmarshal(input["predecessor_id"], &predecessor)
			_ = json.Unmarshal(input["successor_id"], &successor)
			subject = predecessor + "/" + successor
		default:
			var record struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(c.Response().Body(), &record)
			subject = record.ID
		}
	}
	if subject == "" {
		subject = pid
	}
	return a.audit(c, q, "agent."+operation, subject)
}

func validateAgentMutationFields(operation string, body map[string]json.RawMessage) error {
	switch operation {
	case "task.create", "task.edit", "project.edit":
		for field, value := range body {
			if operation == "task.create" && (field == "archived" || field == "version") {
				return problem(400, "invalidBody", "Do not supply an archive state or version when creating a task")
			}
			if string(value) == "null" && !slices.Contains([]string{"assignee_id", "start_date", "finish_date"}, field) {
				return problem(400, "invalidBody", "This field does not accept null: "+field)
			}
		}
	}
	return nil
}

func requireProjectRevision(c fiber.Ctx, p db.Project) error {
	raw := c.Get("If-Match")
	revision, err := strconv.ParseInt(strings.Trim(raw, "\""), 10, 64)
	if err != nil || revision < 1 || strconv.Quote(strconv.FormatInt(revision, 10)) != raw {
		return problem(422, "projectRevisionRequired", "Send the current project revision in If-Match")
	}
	if revision != p.Revision {
		return problem(409, "projectConflict", "The project changed. Reload the project and try again")
	}
	return nil
}

func (a *App) agentCreateTask(c fiber.Ctx) error {
	form := taskForm{Status: "todo", Priority: "none"}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	if form.Archived || form.Version != 0 {
		return problem(422, "agentTaskCreate", "New tasks start active and receive a server version")
	}
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	task, err := a.insertTask(c.Context(), scope.queries, c, scope.project, form)
	if err != nil {
		return err
	}
	return c.Status(201).JSON(task)
}

func (a *App) agentEditTask(c fiber.Ctx) error {
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	ctx := c.Context()
	old, err := scope.queries.GetTask(ctx, db.GetTaskParams{ID: c.Params("task"), ProjectID: scope.project.ID})
	if err != nil {
		return err
	}
	form := taskForm{Title: old.Title, Description: old.Description, Status: old.Status, Priority: old.Priority, Assignee: old.AssigneeID,
		Labels: old.Labels, Start: old.StartDate, Finish: old.FinishDate, Archived: old.Archived}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	if form.Version < 1 {
		return problem(422, "taskVersionRequired", "Supply the current task version")
	}
	if old.Archived && form.Archived {
		return problem(409, "restoreToEdit", "Restore the task before changing its data")
	}
	task, err := a.storeTaskUpdate(ctx, scope.queries, c, scope.project, old, form)
	if err != nil {
		return err
	}
	return c.JSON(task)
}

func (a *App) agentEditProject(c fiber.Ctx) error {
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	p := scope.project
	form := projectForm{Name: p.Name, Description: p.Description, Archived: p.Archived}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	if p.Archived && form.Archived {
		return problem(409, "restoreToEdit", "Restore the project before changing its data")
	}
	if err := form.validate(); err != nil {
		return err
	}
	result, err := scope.queries.UpdateProject(c.Context(), db.UpdateProjectParams{ID: p.ID, WorkspaceID: p.WorkspaceID, Name: form.Name, Description: form.Description, Archived: form.Archived})
	if err != nil {
		return err
	}
	result.Revision++
	return c.JSON(result)
}

func (a *App) requireHumanContributor(ctx context.Context, q *db.Queries, pid, uid string) error {
	kind, err := q.ProjectMemberKind(ctx, db.ProjectMemberKindParams{ProjectID: pid, UserID: uid})
	if err != nil {
		return err
	}
	role, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: pid, UserID: uid})
	if err != nil {
		return err
	}
	if kind != "human" || role != "contributor" {
		return problem(403, "humanContributorRequired", "Only human Contributors can be managed with this grant")
	}
	return nil
}

func (a *App) agentRemoveMember(c fiber.Ctx) error {
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	if err := a.requireHumanContributor(c.Context(), scope.queries, scope.project.ID, c.Params("person")); err != nil {
		return err
	}
	return a.removeProjectMember(c)
}

func (a *App) agentRemoveDependency(c fiber.Ctx) error {
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	for _, id := range []string{c.Params("predecessor"), c.Params("successor")} {
		if _, err := scope.queries.GetTask(c.Context(), db.GetTaskParams{ID: id, ProjectID: scope.project.ID}); err != nil {
			return err
		}
	}
	return a.removeDependency(c)
}

func (a *App) agentRevokeInvite(c fiber.Ctx) error {
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	invite, err := scope.queries.InviteByID(c.Context(), db.InviteByIDParams{ID: c.Params("invite"), WorkspaceID: scope.project.WorkspaceID, ProjectID: &scope.project.ID})
	if err != nil {
		return err
	}
	if invite.Role != "contributor" {
		return problem(403, "humanContributorRequired", "Only Contributor invitations can be managed with this grant")
	}
	return a.revokeInvite(c)
}
