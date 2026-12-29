package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func humanWorkspaceTarget(ctx context.Context, q *db.Queries, wid, uid string) error {
	_, err := q.AgentInWorkspace(ctx, db.AgentInWorkspaceParams{WorkspaceID: wid, UserID: uid})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return problem(422, "agentWorkspaceRole", "Agent accounts use the workspace member role")
}

func requireWorkspaceOwner(ctx context.Context, q *db.Queries, wid, uid string) error {
	role, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: wid, UserID: uid})
	if err != nil {
		return err
	}
	if role != "owner" {
		return problem(403, "forbidden", "The workspace owner manages agent accounts")
	}
	return nil
}

func (a *App) agentAdmin(c fiber.Ctx, work func(context.Context, *db.Queries) error) error {
	return a.scoped(c, "roles", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		if err := requireWorkspaceOwner(ctx, q, workspace(c), actor(c).ID); err != nil {
			return err
		}
		return work(ctx, q)
	})
}

func (a *App) workspaceAgents(c fiber.Ctx) error {
	ctx := c.Context()
	if err := requireWorkspaceOwner(ctx, a.q, workspace(c), actor(c).ID); err != nil {
		return err
	}
	rows, err := a.q.WorkspaceAgents(ctx, workspace(c))
	if err != nil {
		return err
	}
	return c.JSON(rows)
}

func (a *App) createAgent(c fiber.Ctx) error {
	var form struct {
		Name           string `json:"name"`
		CreateProjects bool   `json:"create_projects"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	form.Name = strings.TrimSpace(form.Name)
	if form.Name == "" || utf8.RuneCountInString(form.Name) > 120 {
		return problem(422, "agentName", "Enter an agent name up to 120 characters")
	}
	id, wid := newID(), workspace(c)
	err := a.agentAdmin(c, func(ctx context.Context, q *db.Queries) error {
		if err := q.CreateAgentUser(ctx, db.CreateAgentUserParams{ID: id, Name: form.Name}); err != nil {
			return err
		}
		if err := q.RegisterAgent(ctx, db.RegisterAgentParams{UserID: id, WorkspaceID: wid, CreateProjects: form.CreateProjects}); err != nil {
			return err
		}
		if err := q.AddWorkspaceMember(ctx, db.AddWorkspaceMemberParams{WorkspaceID: wid, UserID: id, Role: "member"}); err != nil {
			return err
		}
		return a.audit(c, q, "agent.created", id)
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": id, "name": form.Name, "create_projects": form.CreateProjects})
}

func (a *App) updateAgent(c fiber.Ctx) error {
	var form struct {
		CreateProjects *bool `json:"create_projects"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	if form.CreateProjects == nil {
		return problem(422, "agentCreationPermission", "Choose whether the agent may create projects")
	}
	id := c.Params("agent")
	err := a.agentAdmin(c, func(ctx context.Context, q *db.Queries) error {
		if err := changed(q.UpdateAgent(ctx, db.UpdateAgentParams{WorkspaceID: workspace(c), UserID: id, CreateProjects: *form.CreateProjects})); err != nil {
			return err
		}
		action := "agent.project_creation.disabled"
		if *form.CreateProjects {
			action = "agent.project_creation.enabled"
		}
		return a.audit(c, q, action, id)
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) rotateAgentToken(c fiber.Ctx) error {
	id, wid, token := c.Params("agent"), workspace(c), "pln_agent_"+secret()
	var expires pgtype.Timestamptz
	err := a.agentAdmin(c, func(ctx context.Context, q *db.Queries) error {
		if _, err := q.AgentInWorkspace(ctx, db.AgentInWorkspaceParams{WorkspaceID: wid, UserID: id}); err != nil {
			return err
		}
		var err error
		expires, err = q.RotateAgentToken(ctx, db.RotateAgentTokenParams{WorkspaceID: wid, UserID: id, TokenHash: ptr(digest(token))})
		if err != nil {
			return err
		}
		return a.audit(c, q, "agent.token.issued", id)
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"token": token, "expires_at": expires})
}

func (a *App) revokeAgentToken(c fiber.Ctx) error {
	id := c.Params("agent")
	err := a.agentAdmin(c, func(ctx context.Context, q *db.Queries) error {
		if err := changed(q.RevokeAgentToken(ctx, db.RevokeAgentTokenParams{WorkspaceID: workspace(c), UserID: id})); err != nil {
			return err
		}
		return a.audit(c, q, "agent.token.revoked", id)
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) availableProjectAgents(c fiber.Ctx) error {
	if _, err := a.require(c, "manage"); err != nil {
		return err
	}
	items, err := a.q.AvailableProjectAgents(c.Context(), db.AvailableProjectAgentsParams{
		WorkspaceID: workspace(c), ProjectID: projectID(c),
	})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) grantProjectAgent(c fiber.Ctx) error {
	var form struct{ Role string }
	if err := input(c, &form); err != nil {
		return err
	}
	if form.Role != "manager" && form.Role != "contributor" {
		return problem(422, "projectRole", "Choose Manager or Contributor")
	}
	id := c.Params("agent")
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if p.Archived {
			return problem(409, "restoreToEdit", "Restore the project before changing its data")
		}
		if _, err := q.AgentInWorkspace(ctx, db.AgentInWorkspaceParams{WorkspaceID: p.WorkspaceID, UserID: id}); err != nil {
			return err
		}
		if _, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: p.ID, UserID: id}); !errors.Is(err, pgx.ErrNoRows) {
			if err != nil {
				return err
			}
			return problem(409, "duplicate", "This agent already belongs to the project")
		}
		if err := q.AddProjectMember(ctx, db.AddProjectMemberParams{ProjectID: p.ID, WorkspaceID: p.WorkspaceID, UserID: id, Role: form.Role}); err != nil {
			return err
		}
		return a.audit(c, q, "agent.project.granted", id)
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) setProjectLead(c fiber.Ctx) error {
	var form struct {
		LeadID json.RawMessage `json:"lead_id"`
	}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	var lead *string
	if err := json.Unmarshal(form.LeadID, &lead); err != nil || (lead != nil && !planeeIDPattern.MatchString(*lead)) {
		return problem(400, "invalidBody", "Send lead_id as a project member ID or null")
	}
	var result db.Project
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		if p.Archived {
			return problem(409, "restoreToEdit", "Restore the project before changing its data")
		}
		if c.Get("If-Match") != "" {
			if err := requireProjectRevision(c, p); err != nil {
				return err
			}
		}
		if lead != nil {
			if _, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: p.ID, UserID: *lead}); err != nil {
				return err
			}
		}
		var err error
		result, err = a.storeProjectLead(ctx, q, c, p, lead)
		if err == nil && !sameAssignee(p.LeadID, lead) {
			result.Revision++
		}
		return err
	})
	if err != nil {
		return err
	}
	return c.JSON(result)
}

func (a *App) storeProjectLead(ctx context.Context, q *db.Queries, c fiber.Ctx, p db.Project, lead *string) (db.Project, error) {
	if sameAssignee(p.LeadID, lead) {
		c.Locals(skipProjectRevisionKey, true)
		return p, nil
	}
	result, err := q.SetProjectLead(ctx, db.SetProjectLeadParams{WorkspaceID: p.WorkspaceID, ID: p.ID, LeadID: lead})
	if err != nil {
		return result, err
	}
	if lead == nil {
		return result, a.audit(c, q, "project.lead.cleared", p.ID)
	}
	return result, a.audit(c, q, "project.lead.assigned", *lead)
}
