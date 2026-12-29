package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"planee/api/internal/agentapi"
	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

const agentDigest = "agentDigest"

var agentTokenPattern = regexp.MustCompile(`^pln_agent_[A-Za-z0-9_-]{43}$`)
var planeeIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var requestKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (a *App) agentRoutes(server *fiber.App) {
	api := server.Group("/api/v1/agent", a.agentAuthenticate)
	api.Get("/me", a.agentMe)
	w := api.Group("/workspaces/:workspace", func(c fiber.Ctx) error {
		if workspace(c) != c.Locals("agentIdentity").(agentapi.Identity).WorkspaceID {
			return fiber.ErrNotFound
		}
		return c.Next()
	})
	w.Get("/projects", a.agentProjects)
	w.Post("/projects", a.agentCreateProject)
	p := w.Group("/projects/:project", func(c fiber.Ctx) error {
		if !planeeIDPattern.MatchString(projectID(c)) {
			return fiber.ErrNotFound
		}
		return c.Next()
	})
	p.Get("/", a.agentProject)
	a.agentProjectWorkRoutes(p)
	p.Post("/claim", a.agentClaimProject)
	p.Get("/tasks", a.agentTasks)
	p.Post("/tasks/batch", a.agentBatchCreate)
	p.Get("/tasks/:task", a.agentTaskDetail)
	p.Get("/tasks/:task/activity", a.agentTaskActivity)
	p.Get("/tasks/:task/attachments/:attachment", a.agentAttachment)
	p.Post("/tasks/:task/claim", a.agentClaimTask)
	p.Patch("/tasks/:task/status", a.agentTaskStatus)
	api.Use(func(c fiber.Ctx) error { return fiber.ErrNotFound })
}

func (a *App) agentAuthenticate(c fiber.Ctx) error {
	privateResponse(c)
	if origin := c.Get("Origin"); origin != "" && !a.ownOrigin(c.Context(), origin) {
		return problem(403, "invalidOrigin", "Request origin does not match Planee")
	}
	scheme, raw, _ := strings.Cut(c.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || !agentTokenPattern.MatchString(raw) || c.Cookies(a.cookieName(sessionCookie)) != "" {
		return invalidAgentToken(c)
	}
	c.Locals(agentDigest, digest(raw))
	identity, err := a.checkAgent(c.Context(), a.q, c)
	if err != nil {
		return err
	}
	c.Locals("actor", db.SessionUserRow{ID: identity.ID, Name: identity.Name})
	c.Locals("agentIdentity", identity)
	return c.Next()
}

func invalidAgentToken(c fiber.Ctx) error {
	c.Set("WWW-Authenticate", `Bearer realm="Planee"`)
	return problem(401, "agentTokenRequired", "Use a valid, unexpired Planee agent token")
}

func (a *App) checkAgent(ctx context.Context, q *db.Queries, c fiber.Ctx) (agentapi.Identity, error) {
	identity, err := q.AgentByToken(ctx, ptr(c.Locals(agentDigest).(string)))
	if errors.Is(err, pgx.ErrNoRows) {
		return agentapi.Identity{}, invalidAgentToken(c)
	}
	if err == nil && workspace(c) != "" && identity.WorkspaceID != workspace(c) {
		return agentapi.Identity{}, fiber.ErrNotFound
	}
	return agentapi.Identity(identity), err
}

func (a *App) agentMe(c fiber.Ctx) error {
	return c.JSON(c.Locals("agentIdentity").(agentapi.Identity))
}

func agentInput(c fiber.Ctx, dst any) error {
	if !c.Is("json") {
		return problem(415, "jsonRequired", "Send a JSON request")
	}
	body := bytes.TrimSpace(c.Body())
	if len(body) == 0 || body[0] != '{' {
		return problem(400, "invalidBody", "Send a JSON object")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return problem(400, "invalidBody", "Invalid request body: "+err.Error())
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return problem(400, "invalidBody", "Send a single JSON object")
	}
	return nil
}

func agentPageArgs(c fiber.Ctx) (string, int32, error) {
	after, size := c.Query("after"), c.Query("limit", "50")
	limit, err := strconv.Atoi(size)
	if (after != "" && !planeeIDPattern.MatchString(after)) || err != nil || limit < 1 || limit > 100 {
		return "", 0, problem(422, "invalidAgentPage", "Provide a valid cursor and a page size from 1 to 100")
	}
	return after, int32(limit), nil
}

func agentPage[T any](c fiber.Ctx, items []T, limit int32, id func(T) string) error {
	next := ""
	if len(items) > int(limit) {
		items = items[:limit]
		next = id(items[len(items)-1])
	}
	return c.JSON(fiber.Map{"items": items, "next_after": next})
}

type agentProjectItem struct {
	db.ListAgentProjectsRow
	URL string `json:"url"`
}

func (a *App) agentProjects(c fiber.Ctx) error {
	after, limit, err := agentPageArgs(c)
	if err != nil {
		return err
	}
	items, err := a.q.ListAgentProjects(c.Context(), db.ListAgentProjectsParams{
		WorkspaceID: workspace(c), UserID: actor(c).ID, ID: after, Limit: limit + 1,
	})
	if err != nil {
		return err
	}
	origin := a.origin(c.Context())
	projects := make([]agentProjectItem, 0, len(items))
	for _, item := range items {
		projects = append(projects, agentProjectItem{item, origin + projectURL(item.WorkspaceID, item.ID)})
	}
	return agentPage(c, projects, limit, func(item agentProjectItem) string { return item.ID })
}

func (a *App) agentTasks(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	after, limit, err := agentPageArgs(c)
	if err != nil {
		return err
	}
	archive, status, assignee, search := c.Query("archive", "active"), c.Query("status"), c.Query("assignee_id"), strings.TrimSpace(c.Query("q"))
	if !slices.Contains([]string{"active", "archived", "all"}, archive) || (status != "" && !slices.Contains(statuses, status)) ||
		(assignee != "" && assignee != "unassigned" && !planeeIDPattern.MatchString(assignee)) || utf8.RuneCountInString(search) > 120 {
		return problem(422, "agentTaskFilter", "Use a valid archive, status, assignee or search filter")
	}
	items, err := a.q.ListAgentTasks(c.Context(), db.ListAgentTasksParams{
		ProjectID: projectID(c), AfterID: after, ArchiveFilter: archive, StatusFilter: status, AssigneeFilter: assignee, Search: search, PageSize: limit + 1,
	})
	if err != nil {
		return err
	}
	return agentPage(c, items, limit, func(task db.ListAgentTasksRow) string { return task.ID })
}

func (a *App) agentTaskDetail(c fiber.Ctx) error {
	if !planeeIDPattern.MatchString(c.Params("task")) {
		return fiber.ErrNotFound
	}
	return a.task(c)
}

func agentRequestKey(c fiber.Ctx) (string, error) {
	key := c.Get("Idempotency-Key")
	if !requestKeyPattern.MatchString(key) {
		return "", problem(422, "agentRequestKey", "Supply an Idempotency-Key of 1 to 128 letters, digits, dashes or underscores")
	}
	return key, nil
}

// Called inside the same workspace-locked transaction as the protected write.
func agentReceipt(ctx context.Context, q *db.Queries, params db.GetAgentReceiptParams, form any, write func() (any, error)) (json.RawMessage, error) {
	request, err := json.Marshal(form)
	if err != nil {
		return nil, err
	}
	fingerprint := digest(string(request))
	existing, err := q.GetAgentReceipt(ctx, params)
	if err == nil {
		if existing.Fingerprint != fingerprint {
			return nil, problem(409, "agentRequestConflict", "This idempotency key was already used with a different request")
		}
		return existing.Response, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	result, err := write()
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	err = q.SaveAgentReceipt(ctx, db.SaveAgentReceiptParams{
		AgentID: params.AgentID, Operation: params.Operation, ScopeID: params.ScopeID, RequestKey: params.RequestKey,
		Fingerprint: fingerprint, Response: payload,
	})
	return payload, err
}

type projectReceipt struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
	URL         string `json:"url"`
}

func (a *App) agentCreateProject(c fiber.Ctx) error {
	var request agentapi.ProjectForm
	if err := agentInput(c, &request); err != nil {
		return err
	}
	form := projectForm{Name: request.Name, Description: request.Description}
	if err := form.validate(); err != nil {
		return err
	}
	key, err := agentRequestKey(c)
	if err != nil {
		return err
	}
	wid, uid, origin := workspace(c), actor(c).ID, a.origin(c.Context())
	var payload json.RawMessage
	err = a.tx(c.Context(), func(q *db.Queries) error {
		ctx := c.Context()
		if _, err := q.LockWorkspace(ctx, wid); err != nil {
			return err
		}
		identity, err := a.checkAgent(ctx, q, c)
		if err != nil {
			return err
		}
		if !identity.CreateProjects {
			return problem(403, "agentProjectCreationForbidden", "The workspace owner has disabled project creation for this agent")
		}
		payload, err = agentReceipt(ctx, q, db.GetAgentReceiptParams{AgentID: uid, Operation: "project.create", ScopeID: wid, RequestKey: key}, request, func() (any, error) {
			owner, err := q.WorkspaceOwner(ctx, wid)
			if err != nil {
				return nil, err
			}
			project, err := insertProject(ctx, q, wid, form, uid, owner)
			if err != nil {
				return nil, err
			}
			if err := q.Audit(ctx, db.AuditParams{WorkspaceID: wid, ProjectID: &project.ID, ActorID: &uid, Action: "agent.project.created", Subject: project.ID}); err != nil {
				return nil, err
			}
			return projectReceipt{ID: project.ID, WorkspaceID: wid, URL: origin + projectURL(wid, project.ID)}, nil
		})
		if err != nil {
			return err
		}
		var project projectReceipt
		if err := json.Unmarshal(payload, &project); err != nil {
			return err
		}
		_, err = q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: project.ID, UserID: uid})
		return err
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(payload)
}

func (a *App) agentClaimProject(c fiber.Ctx) error {
	uid := actor(c).ID
	var result db.Project
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if p.Archived {
			return problem(409, "restoreToEdit", "Restore the project before changing its data")
		}
		if p.LeadID != nil && *p.LeadID != uid {
			return problem(409, "projectLeadTaken", "The project already has a lead")
		}
		var err error
		result, err = a.storeProjectLead(ctx, q, c, p, &uid)
		if err == nil && p.LeadID == nil {
			result.Revision++
		}
		return err
	})
	if err != nil {
		return err
	}
	return c.JSON(result)
}
