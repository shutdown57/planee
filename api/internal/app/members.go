package app

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

func (a *App) workspaces(c fiber.Ctx) error {
	items, err := a.q.MyWorkspaces(c.Context(), actor(c).ID)
	if err != nil {
		return err
	}
	return c.JSON(items)
}

// setDefaultWorkspace saves which workspace opens after signing in. Null lets Planee choose.
func (a *App) setDefaultWorkspace(c fiber.Ctx) error {
	var form struct {
		WorkspaceID *string `json:"workspace_id"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	ctx, uid := c.Context(), actor(c).ID
	err := a.tx(ctx, func(q *db.Queries) error {
		if form.WorkspaceID != nil {
			if _, err := a.role(ctx, q, uid, *form.WorkspaceID, "", "read"); err != nil {
				return err
			}
		}
		return q.SetDefaultWorkspace(ctx, db.SetDefaultWorkspaceParams{ID: uid, DefaultWorkspaceID: form.WorkspaceID})
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) workspacePeople(c fiber.Ctx) error {
	if _, err := a.require(c, "read"); err != nil {
		return err
	}
	items, err := a.q.WorkspacePeople(c.Context(), workspace(c))
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) projectPeople(c fiber.Ctx) error {
	role, err := a.require(c, "read")
	if err != nil {
		return err
	}
	items, err := a.q.ProjectPeople(c.Context(), projectID(c))
	if err != nil {
		return err
	}
	if role != "manager" {
		for i := range items {
			items[i].AgentGrants = nil
		}
	}
	return c.JSON(items)
}

// Scoped writes lock the workspace before reading memberships. This makes
// removal, role changes and authorized writes atomic relative to one another.
func (a *App) scoped(c fiber.Ctx, action string, work func(context.Context, *db.Queries, db.Project) error) error {
	ctx, wid, pid, uid := c.Context(), workspace(c), projectID(c), actor(c).ID
	if scope, ok := c.Locals(agentWriteScopeKey).(agentWriteScope); ok {
		return work(ctx, scope.queries, scope.project)
	}
	return a.tx(ctx, func(q *db.Queries) error {
		c.Locals(skipProjectRevisionKey, nil)
		if _, err := q.LockWorkspace(ctx, wid); err != nil {
			return err
		}
		if _, agent := c.Locals(agentDigest).(string); agent {
			if _, err := a.checkAgent(ctx, q, c); err != nil {
				return err
			}
		}
		permission := action
		if action == "manageAgentWrite" {
			permission = "read"
		}
		if _, err := a.role(ctx, q, uid, wid, pid, permission); err != nil {
			return err
		}
		var project db.Project
		if pid != "" {
			var err error
			project, err = q.LockProject(ctx, db.LockProjectParams{ID: pid, WorkspaceID: wid})
			if err != nil {
				return err
			}
			if project.Archived && action != "manage" && action != "manageAgentWrite" {
				return problem(409, "restoreToEdit", "Restore the project before changing its data")
			}
		}
		if err := work(ctx, q, project); err != nil {
			return err
		}
		if pid != "" && c.Locals(agentMutationKey) == nil && c.Locals(skipProjectRevisionKey) == nil {
			_, err := q.BumpProjectRevision(ctx, pid)
			return err
		}
		return nil
	})
}

func (a *App) audit(c fiber.Ctx, q *db.Queries, action, subject string) error {
	return q.Audit(c.Context(), db.AuditParams{
		WorkspaceID: workspace(c), ProjectID: optional(projectID(c)), ActorID: ptr(actor(c).ID),
		Action: action, Subject: subject,
	})
}

func normalizeWorkspaceName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return "", problem(422, "workspaceName", "Enter a workspace name up to 120 characters")
	}
	return name, nil
}

// createWorkspace is open to every signed-in person. They own the new workspace.
func (a *App) createWorkspace(c fiber.Ctx) error {
	var form struct{ Name string }
	if err := input(c, &form); err != nil {
		return err
	}
	name, err := normalizeWorkspaceName(form.Name)
	if err != nil {
		return err
	}
	ctx, wid, uid := c.Context(), newID(), actor(c).ID
	err = a.tx(ctx, func(q *db.Queries) error {
		if err := q.CreateWorkspace(ctx, db.CreateWorkspaceParams{ID: wid, Name: name}); err != nil {
			return err
		}
		if err := q.AddWorkspaceMember(ctx, db.AddWorkspaceMemberParams{WorkspaceID: wid, UserID: uid, Role: "owner"}); err != nil {
			return err
		}
		return q.Audit(ctx, db.AuditParams{WorkspaceID: wid, ActorID: ptr(uid), Action: "workspace.created", Subject: name})
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"id": wid, "name": name, "role": "owner"})
}

// deleteWorkspace permanently removes the workspace with all of its work and agents. People keep their accounts.
func (a *App) deleteWorkspace(c fiber.Ctx) error {
	var form struct{ Name string }
	if err := input(c, &form); err != nil {
		return err
	}
	err := a.scoped(c, "delete", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		wid := workspace(c)
		name, err := q.WorkspaceName(ctx, wid)
		if err != nil {
			return err
		}
		if strings.TrimSpace(form.Name) != strings.TrimSpace(name) {
			return problem(422, "workspaceNameMatch", "Enter the current workspace name to delete it")
		}
		// Rows go before the rows they reference.
		for _, remove := range []func(context.Context, string) error{
			q.DeleteWorkspaceNotifications, q.DeleteWorkspaceReads, q.DeleteWorkspaceMessages, q.DeleteWorkspaceConversations,
			q.DeleteWorkspaceInvitations, q.DeleteWorkspaceAudit,
			q.DeleteWorkspaceStatusHistory, q.DeleteWorkspaceTaskEntries, q.DeleteWorkspaceDependencies,
			q.DeleteWorkspaceMilestones, q.DeleteWorkspaceAttachments, q.DeleteWorkspaceTasks,
			q.DeleteWorkspaceAgentReceipts, q.DeleteWorkspaceProjectMembers, q.DeleteWorkspaceProjects,
		} {
			if err := remove(ctx, wid); err != nil {
				return err
			}
		}
		agents, err := q.DeleteWorkspaceAgents(ctx, wid)
		if err != nil {
			return err
		}
		if err := q.DeleteWorkspaceMembers(ctx, wid); err != nil {
			return err
		}
		if err := q.DeleteWorkspace(ctx, wid); err != nil {
			return err
		}
		if err := q.DeleteAgentUsers(ctx, agents); err != nil {
			return err
		}
		if err := q.AuditWorkspaceDeletion(ctx, db.AuditWorkspaceDeletionParams{ActorID: actor(c).ID, Name: name}); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "access")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) updateWorkspace(c fiber.Ctx) error {
	var form struct{ Name string }
	if err := input(c, &form); err != nil {
		return err
	}
	name, err := normalizeWorkspaceName(form.Name)
	if err != nil {
		return err
	}
	var result db.Workspace
	err = a.scoped(c, "settings", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		var err error
		result, err = q.UpdateWorkspaceName(ctx, db.UpdateWorkspaceNameParams{ID: workspace(c), Name: name})
		if err != nil {
			return err
		}
		return a.audit(c, q, "workspace.renamed", result.Name)
	})
	if err != nil {
		return err
	}
	return c.JSON(result)
}

func (a *App) updateWorkspaceMember(c fiber.Ctx) error {
	var form struct{ Role string }
	if err := input(c, &form); err != nil {
		return err
	}
	if form.Role != "admin" && form.Role != "member" {
		return problem(422, "workspaceRole", "Choose Admin or Member")
	}
	err := a.scoped(c, "roles", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		uid := c.Params("person")
		role, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: workspace(c), UserID: uid})
		if err != nil {
			return err
		}
		if role == "owner" {
			return problem(409, "changeOwner", "Transfer ownership to change the owner")
		}
		if err := humanWorkspaceTarget(ctx, q, workspace(c), uid); err != nil {
			return err
		}
		if uid == actor(c).ID {
			return problem(403, "selfRole", "Another administrator must change your workspace role")
		}
		if err := changed(q.SetWorkspaceRole(ctx, db.SetWorkspaceRoleParams{WorkspaceID: workspace(c), UserID: uid, Role: form.Role})); err != nil {
			return err
		}
		if err := a.audit(c, q, "workspace.role."+form.Role, uid); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "access")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) transferWorkspace(c fiber.Ctx) error {
	var form struct {
		UserID string `json:"user_id"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	wid := workspace(c)
	err := a.scoped(c, "transfer", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		owner, err := q.WorkspaceOwner(ctx, wid)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(409, "ownerPending", "The workspace owner has not accepted their invitation")
		}
		if err != nil {
			return err
		}
		if form.UserID == owner || form.UserID == actor(c).ID {
			return problem(422, "differentMember", "Choose a different workspace member")
		}
		if _, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: wid, UserID: form.UserID}); err != nil {
			return err
		}
		if err := humanWorkspaceTarget(ctx, q, wid, form.UserID); err != nil {
			return err
		}
		if err := changed(q.SetWorkspaceRole(ctx, db.SetWorkspaceRoleParams{WorkspaceID: wid, UserID: owner, Role: "admin"})); err != nil {
			return err
		}
		if err := changed(q.SetWorkspaceRole(ctx, db.SetWorkspaceRoleParams{WorkspaceID: wid, UserID: form.UserID, Role: "owner"})); err != nil {
			return err
		}
		if err := a.audit(c, q, "workspace.owner.transferred", form.UserID); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "access")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) removeWorkspaceMember(c fiber.Ctx) error {
	err := a.scoped(c, "remove", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		uid, wid := c.Params("person"), workspace(c)
		target, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: wid, UserID: uid})
		if err != nil {
			return err
		}
		if target == "owner" {
			return problem(409, "transferFirst", "Transfer ownership first")
		}
		if target == "admin" {
			if _, err := a.role(ctx, q, actor(c).ID, wid, "", "roles"); err != nil {
				return err
			}
		}
		if err := q.ClearWorkspaceAssignments(ctx, db.ClearWorkspaceAssignmentsParams{WorkspaceID: wid, AssigneeID: ptr(uid)}); err != nil {
			return err
		}
		if err := q.RevokeInvitesForMember(ctx, db.RevokeInvitesForMemberParams{WorkspaceID: wid, UserID: uid}); err != nil {
			return err
		}
		if err := changed(q.DeleteWorkspaceMember(ctx, db.DeleteWorkspaceMemberParams{WorkspaceID: wid, UserID: uid})); err != nil {
			return err
		}
		if err := a.audit(c, q, "workspace.member.removed", uid); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "access")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) keepManager(ctx context.Context, q *db.Queries, pid, user, next string) error {
	role, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: pid, UserID: user})
	if err != nil {
		return err
	}
	if role == "manager" && next != "manager" {
		count, err := q.CountProjectManagers(ctx, pid)
		if err != nil {
			return err
		}
		if count < 2 {
			return problem(409, "appointManager", "Appoint another project manager first")
		}
	}
	return nil
}

func (a *App) updateProjectMember(c fiber.Ctx) error {
	var form struct{ Role string }
	if err := input(c, &form); err != nil {
		return err
	}
	if form.Role != "manager" && form.Role != "contributor" {
		return problem(422, "projectRole", "Choose Manager or Contributor")
	}
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		uid := c.Params("person")
		if err := a.keepManager(ctx, q, p.ID, uid, form.Role); err != nil {
			return err
		}
		if err := changed(q.SetProjectRole(ctx, db.SetProjectRoleParams{ProjectID: p.ID, UserID: uid, Role: form.Role})); err != nil {
			return err
		}
		if err := a.audit(c, q, "project.role."+form.Role, uid); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "access")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) removeProjectMember(c fiber.Ctx) error {
	err := a.scoped(c, "manage", func(ctx context.Context, q *db.Queries, p db.Project) error {
		uid := c.Params("person")
		if err := a.keepManager(ctx, q, p.ID, uid, ""); err != nil {
			return err
		}
		if err := q.ClearProjectAssignments(ctx, db.ClearProjectAssignmentsParams{ProjectID: p.ID, AssigneeID: ptr(uid)}); err != nil {
			return err
		}
		if err := q.RevokeProjectMemberInvites(ctx, db.RevokeProjectMemberInvitesParams{ProjectID: &p.ID, ID: uid}); err != nil {
			return err
		}
		if err := changed(q.DeleteProjectMember(ctx, db.DeleteProjectMemberParams{ProjectID: p.ID, UserID: uid})); err != nil {
			return err
		}
		if err := a.audit(c, q, "project.member.removed", uid); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "access")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	return c.SendStatus(204)
}

func (a *App) listInvitations(c fiber.Ctx) error {
	action := "invite"
	if projectID(c) != "" {
		action = "manage"
	}
	if _, err := a.require(c, action); err != nil {
		return err
	}
	items, err := a.q.PendingInvites(c.Context(), db.PendingInvitesParams{WorkspaceID: workspace(c), ProjectID: optional(projectID(c))})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) invite(c fiber.Ctx) error {
	var form struct{ Email, Role string }
	if err := input(c, &form); err != nil {
		return err
	}
	email, err := normalizeEmail(form.Email)
	if err != nil {
		return err
	}
	pid, wid, token := optional(projectID(c)), workspace(c), secret()
	if pid == nil && email == actor(c).Email {
		return problem(422, "otherEmail", "Enter another person's email address")
	}
	action, role := "invite", "member"
	if pid != nil {
		action, role = "manage", "contributor"
		if form.Role == "manager" {
			role = "manager"
		}
	}
	id := newID()
	err = a.scoped(c, action, func(ctx context.Context, q *db.Queries, p db.Project) error {
		if p.Archived {
			return problem(409, "restoreToInvite", "Restore the project before inviting people")
		}
		if err := a.issueInvite(ctx, q, id, wid, pid, actor(c).ID, email, role, token); err != nil {
			return err
		}
		return a.audit(c, q, "invitation.sent", email)
	})
	if err != nil {
		return err
	}
	return a.invitationResponse(c, id, email, token, 201)
}

func (a *App) issueInvite(ctx context.Context, q *db.Queries, id, wid string, pid *string, uid, email, role, token string) error {
	person, err := q.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if pid != nil {
		if person.ID == "" {
			return problem(422, "inviteToWorkspaceFirst", "Invite this person to the workspace first")
		}
		if _, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: wid, UserID: person.ID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return problem(422, "inviteToWorkspaceFirst", "Invite this person to the workspace first")
			}
			return err
		}
		if currentRole, err := q.ProjectRole(ctx, db.ProjectRoleParams{ProjectID: *pid, UserID: person.ID}); err == nil {
			if role != "manager" || currentRole == "manager" {
				return problem(409, "alreadyInProject", "This person already has project access")
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	} else if person.ID != "" {
		if _, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: wid, UserID: person.ID}); err == nil {
			return problem(409, "alreadyInWorkspace", "This person already has workspace access")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
	}
	if err := q.CreateInvite(ctx, db.CreateInviteParams{
		ID: id, WorkspaceID: wid, ProjectID: pid, Email: email, Role: role, TokenHash: digest(token), CreatedBy: ptr(uid),
	}); err != nil {
		return err
	}
	if person.ID != "" {
		return a.notify(ctx, q, []string{person.ID}, db.CreateNotificationParams{
			WorkspaceID: wid, Kind: "invitation", Body: "You have a Planee invitation. Open the link in your email.", Link: "/inbox",
		})
	}
	return nil
}

func (a *App) invitationResponse(c fiber.Ctx, id, email, token string, status int) error {
	path := "/invite#" + token
	result := fiber.Map{"id": id}
	err := a.sendMail(c.Context(), email, "You’re invited to Planee", "دعوت به Planee", path)
	result["email_sent"] = err == nil && a.config.SMTPAddress != ""
	if err != nil {
		slog.Warn("invitation email could not be sent", "error", err)
	}
	if a.config.showLinks() {
		result["invitation_link"] = a.origin(c.Context()) + path
	}
	a.wake.notify()
	return c.Status(status).JSON(result)
}

func (a *App) resendInvite(c fiber.Ctx) error {
	var invitation db.Invitation
	action := "invite"
	if projectID(c) != "" {
		action = "manage"
	}
	token := secret()
	err := a.scoped(c, action, func(ctx context.Context, q *db.Queries, p db.Project) error {
		if p.Archived {
			return problem(409, "restoreToResend", "Restore the project before sending invitations")
		}
		var err error
		invitation, err = q.InviteByID(ctx, db.InviteByIDParams{ID: c.Params("invite"), WorkspaceID: workspace(c), ProjectID: optional(projectID(c))})
		if err != nil {
			return err
		}
		if invitation.Role == "owner" && !actor(c).PlatformAdmin {
			return problem(403, "cannotResendOwnerInvite", "Cannot resend an owner setup invitation here")
		}
		if err := changed(q.RotateInvite(ctx, db.RotateInviteParams{ID: invitation.ID, TokenHash: digest(token)})); err != nil {
			return err
		}
		return a.audit(c, q, "invitation.resent", invitation.Email)
	})
	if err != nil {
		return err
	}
	return a.invitationResponse(c, invitation.ID, invitation.Email, token, 200)
}

func (a *App) revokeInvite(c fiber.Ctx) error {
	action := "invite"
	if projectID(c) != "" {
		action = "manage"
	}
	err := a.scoped(c, action, func(ctx context.Context, q *db.Queries, _ db.Project) error {
		invitation, err := q.InviteByID(ctx, db.InviteByIDParams{ID: c.Params("invite"), WorkspaceID: workspace(c), ProjectID: optional(projectID(c))})
		if err != nil {
			return err
		}
		if invitation.Role == "owner" && !actor(c).PlatformAdmin {
			return problem(403, "cannotRevokeOwnerInvite", "Cannot revoke an owner setup invitation here")
		}
		if err := changed(q.RevokeInvite(ctx, invitation.ID)); err != nil {
			return err
		}
		return a.audit(c, q, "invitation.revoked", invitation.Email)
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) inviteInfo(c fiber.Ctx) error {
	var form struct{ Token string }
	if err := input(c, &form); err != nil {
		return err
	}
	invite, err := a.q.InviteByToken(c.Context(), digest(form.Token))
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(410, "invitationExpired", "This invitation expired, was revoked, or was already used")
	}
	if err != nil {
		return err
	}
	wname, err := a.q.WorkspaceName(c.Context(), invite.WorkspaceID)
	if err != nil {
		return err
	}
	name := ""
	if invite.ProjectID != nil {
		project, err := a.q.GetProject(c.Context(), db.GetProjectParams{ID: *invite.ProjectID, WorkspaceID: invite.WorkspaceID})
		if err != nil {
			return err
		}
		name = project.Name
	}
	_, err = a.q.UserByEmail(c.Context(), invite.Email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return c.JSON(fiber.Map{"email": invite.Email, "project": name, "workspace": wname, "existing_account": err == nil})
}

func (a *App) acceptInvite(c fiber.Ctx) error {
	var form struct{ Token, Name, Password string }
	if err := input(c, &form); err != nil {
		return err
	}
	ctx := c.Context()
	tokenHash := digest(form.Token)
	pending, err := a.q.InviteByToken(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(410, "invitationExpired", "This invitation expired, was revoked, or was already used")
	}
	if err != nil {
		return err
	}
	existing, err := a.q.UserByEmail(ctx, pending.Email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	session := c.Cookies(a.cookieName(sessionCookie))
	signedIn, err := a.q.SessionUser(ctx, digest(session))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var encoded string
	name := strings.TrimSpace(form.Name)
	switch {
	case signedIn.ID != "" && signedIn.Email != pending.Email:
		return problem(403, "invitationAccount", "Sign out and use the email address that was invited")
	case existing.ID != "" && signedIn.ID != existing.ID:
		matches, err := a.checkedPassword(ctx, pending.Email, form.Password, existing.PasswordHash)
		if err != nil {
			return err
		}
		if !matches {
			return problem(401, "invitationPassword", "Enter the password for the invited email address")
		}
	case existing.ID == "":
		if name == "" || utf8.RuneCountInString(name) > 120 {
			return problem(422, "nameRequired", "Enter your name")
		}
		encoded, err = a.newPassword(ctx, form.Password)
		if err != nil {
			return err
		}
	}
	session = secret()
	redirect := "/w/" + pending.WorkspaceID
	if pending.ProjectID != nil {
		redirect = projectURL(pending.WorkspaceID, *pending.ProjectID)
	}
	err = a.tx(ctx, func(q *db.Queries) error {
		if _, err := q.LockWorkspace(ctx, pending.WorkspaceID); err != nil {
			return err
		}
		invitation, err := q.LockInvite(ctx, tokenHash)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(410, "invitationUnavailable", "This invitation is no longer available")
		}
		if err != nil {
			return err
		}
		uid := existing.ID
		if uid != "" {
			current, err := q.LockUserByEmail(ctx, invitation.Email)
			if err != nil {
				return err
			}
			if signedIn.ID == "" && current.PasswordHash != existing.PasswordHash {
				return problem(401, "retryInvitation", "Try accepting the invitation again")
			}
			if current.SuspendedAt.Valid {
				return accountSuspended()
			}
			if signedIn.ID != "" {
				if _, err := q.SessionUser(ctx, digest(c.Cookies(a.cookieName(sessionCookie)))); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return problem(401, "signInForInvitation", "Sign in again to accept this invitation")
					}
					return err
				}
			}
		}
		if uid == "" {
			uid = newID()
			if err := q.CreateUser(ctx, db.CreateUserParams{ID: uid, Email: invitation.Email, Name: name, PasswordHash: encoded}); err != nil {
				return err
			}
		}
		wid := invitation.WorkspaceID
		if invitation.ProjectID == nil {
			if err := q.AddWorkspaceMember(ctx, db.AddWorkspaceMemberParams{WorkspaceID: wid, UserID: uid, Role: invitation.Role}); err != nil {
				return err
			}
		} else {
			pid := *invitation.ProjectID
			p, err := q.LockProject(ctx, db.LockProjectParams{ID: pid, WorkspaceID: wid})
			if err != nil {
				return err
			}
			if invitation.CreatedBy != nil {
				author, err := q.UserKind(ctx, *invitation.CreatedBy)
				if err != nil {
					return err
				}
				if author == "agent" {
					if err := a.checkProjectGrant(ctx, q, pid, *invitation.CreatedBy, "invitations"); err != nil {
						var denied *codedProblem
						if errors.Is(err, pgx.ErrNoRows) || errors.As(err, &denied) {
							return problem(410, "invitationUnavailable", "This invitation is no longer available")
						}
						return err
					}
				}
			}
			if p.Archived && invitation.Role != "manager" {
				return problem(409, "projectArchived", "The project is archived")
			}
			if _, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: wid, UserID: uid}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return problem(403, "acceptWorkspaceFirst", "Accept your workspace invitation first")
				}
				return err
			}
			if err := q.AddProjectMember(ctx, db.AddProjectMemberParams{ProjectID: pid, WorkspaceID: wid, UserID: uid, Role: invitation.Role}); err != nil {
				return err
			}
			if invitation.Role == "manager" {
				if err := changed(q.SetProjectRole(ctx, db.SetProjectRoleParams{ProjectID: pid, UserID: uid, Role: "manager"})); err != nil {
					return err
				}
			}
		}
		if invitation.ProjectID != nil {
			if _, err := q.BumpProjectRevision(ctx, *invitation.ProjectID); err != nil {
				return err
			}
		}
		if err := q.ClaimInvite(ctx, invitation.ID); err != nil {
			return err
		}
		if err := q.Audit(ctx, db.AuditParams{WorkspaceID: wid, ProjectID: invitation.ProjectID, ActorID: ptr(uid), Action: "invitation.accepted", Subject: invitation.Email}); err != nil {
			return err
		}
		if invitation.CreatedBy != nil && *invitation.CreatedBy != uid {
			link := "/w/" + wid + "/people"
			if invitation.ProjectID != nil {
				link = projectURL(wid, *invitation.ProjectID) + "?view=people"
			}
			if err := a.notify(ctx, q, []string{*invitation.CreatedBy}, db.CreateNotificationParams{
				WorkspaceID: wid, ProjectID: invitation.ProjectID, Kind: "invitation_accepted",
				Body: invitation.Email + " accepted your invitation", Link: link,
			}); err != nil {
				return err
			}
		}
		// A company sign-in stays one, so signing out there still ends this session.
		var ended db.EndSessionRow
		if signedIn.ID != "" {
			var err error
			if ended, err = q.EndSession(ctx, digest(c.Cookies(a.cookieName(sessionCookie)))); err != nil {
				return err
			}
		}
		return q.CreateSession(ctx, db.CreateSessionParams{
			TokenHash: digest(session), UserID: uid, SsoSid: ended.SsoSid, SsoIDToken: ended.SsoIDToken,
		})
	})
	if err != nil {
		return err
	}
	a.setCookie(c, session, sessionSeconds)
	a.wake.notify()
	return c.JSON(fiber.Map{"redirect": redirect})
}

func (a *App) workspaceAudit(c fiber.Ctx) error { return a.auditList(c, "audit") }
func (a *App) projectAudit(c fiber.Ctx) error   { return a.auditList(c, "manage") }
func (a *App) auditList(c fiber.Ctx, action string) error {
	if _, err := a.require(c, action); err != nil {
		return err
	}
	items, err := a.q.AuditList(c.Context(), db.AuditListParams{WorkspaceID: workspace(c), ProjectID: optional(projectID(c))})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) recoveryProjects(c fiber.Ctx) error {
	if _, err := a.require(c, "recover-project"); err != nil {
		return err
	}
	items, err := a.q.RecoveryProjects(c.Context(), workspace(c))
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) recoverProject(c fiber.Ctx) error {
	var form struct{ Email string }
	if err := input(c, &form); err != nil {
		return err
	}
	email, err := normalizeEmail(form.Email)
	if err != nil {
		return err
	}
	wid, pid, id, token := workspace(c), projectID(c), newID(), secret()
	ctx := c.Context()
	err = a.tx(ctx, func(q *db.Queries) error {
		if _, err := q.LockWorkspace(ctx, wid); err != nil {
			return err
		}
		if _, err := a.role(ctx, q, actor(c).ID, wid, "", "recover-project"); err != nil {
			return err
		}
		if _, err := q.LockProject(ctx, db.LockProjectParams{ID: pid, WorkspaceID: wid}); err != nil {
			return err
		}
		count, err := q.CountProjectManagers(ctx, pid)
		if err != nil {
			return err
		}
		if count != 0 {
			return problem(409, "projectHasManager", "This project already has a manager")
		}
		if err := a.issueInvite(ctx, q, id, wid, &pid, actor(c).ID, email, "manager", token); err != nil {
			return err
		}
		return a.audit(c, q, "project.recovery.invited", email)
	})
	if err != nil {
		return err
	}
	return a.invitationResponse(c, id, email, token, 201)
}
