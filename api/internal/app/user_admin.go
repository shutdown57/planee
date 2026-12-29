package app

import (
	"context"
	"log/slog"
	"strings"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

const userPageSize = 50

func (a *App) requirePlatformAdmin(c fiber.Ctx) error {
	role := "member"
	if actor(c).PlatformAdmin {
		role = "platform_admin"
	}
	if _, err := a.enforceRole(role, "platform", "users"); err != nil {
		return err
	}
	return c.Next()
}

func (a *App) users(c fiber.Ctx) error {
	items, err := a.q.ListUsers(c.Context(), db.ListUsersParams{
		After: c.Query("after"), Search: strings.TrimSpace(c.Query("q")), Filter: c.Query("filter"), PageSize: userPageSize + 1,
	})
	if err != nil {
		return err
	}
	next := ""
	if len(items) > userPageSize {
		items = items[:userPageSize]
		next = items[userPageSize-1].Email
	}
	return c.JSON(fiber.Map{"items": items, "next_after": next})
}

func (a *App) platformAudit(c fiber.Ctx) error {
	items, err := a.q.PlatformAdminEvents(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(items)
}

// manageUser locks the account and records the action when work reports a change. Platform Admins, including the
// person acting, are managed from the host so that one session cannot take over or lock out the others.
func (a *App) manageUser(c fiber.Ctx, action string, work func(context.Context, *db.Queries, db.User) (bool, error)) error {
	ctx := c.Context()
	err := a.tx(ctx, func(q *db.Queries) error {
		user, err := q.LockUserByID(ctx, c.Params("user"))
		if err != nil {
			return err
		}
		admin, err := q.IsPlatformAdmin(ctx, user.ID)
		if err != nil {
			return err
		}
		if admin {
			return problem(403, "platformAdminManaged", "Manage Platform Admin accounts from the Planee server")
		}
		modified, err := work(ctx, q, user)
		if err != nil || !modified {
			return err
		}
		if err := q.AuditPlatformAdminChange(ctx, db.AuditPlatformAdminChangeParams{
			UserID: user.ID, Action: action, ActorID: ptr(actor(c).ID),
		}); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "session")
	})
	if err == nil {
		a.wake.notify()
	}
	return err
}

func (a *App) suspendUser(c fiber.Ctx) error {
	err := a.manageUser(c, "suspend", func(ctx context.Context, q *db.Queries, user db.User) (bool, error) {
		rows, err := q.SuspendUser(ctx, user.ID)
		if err != nil || rows == 0 {
			return false, err
		}
		if err := q.DeleteUserResets(ctx, user.ID); err != nil {
			return false, err
		}
		return true, q.DeleteUserSessions(ctx, user.ID)
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) reactivateUser(c fiber.Ctx) error {
	err := a.manageUser(c, "reactivate", func(ctx context.Context, q *db.Queries, user db.User) (bool, error) {
		rows, err := q.ReactivateUser(ctx, user.ID)
		return rows != 0, err
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) signOutUser(c fiber.Ctx) error {
	err := a.manageUser(c, "sign_out", func(ctx context.Context, q *db.Queries, user db.User) (bool, error) {
		return true, q.DeleteUserSessions(ctx, user.ID)
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

// resetUserPassword replaces earlier reset links. The current password and sessions last until the new link is used.
func (a *App) resetUserPassword(c fiber.Ctx) error {
	token := secret()
	var email string
	err := a.manageUser(c, "password_reset", func(ctx context.Context, q *db.Queries, user db.User) (bool, error) {
		if user.SuspendedAt.Valid {
			return false, problem(409, "reactivateFirst", "Reactivate this account first")
		}
		email = user.Email
		if err := q.DeleteUserResets(ctx, user.ID); err != nil {
			return false, err
		}
		return true, q.CreatePasswordReset(ctx, db.CreatePasswordResetParams{TokenHash: digest(token), UserID: user.ID})
	})
	if err != nil {
		return err
	}
	err = a.sendResetMail(c.Context(), email, token)
	if err != nil {
		slog.Warn("reset email could not be sent", "error", err)
	}
	result := fiber.Map{"email_sent": err == nil && a.config.SMTPAddress != ""}
	if a.config.showLinks() {
		result["reset_link"] = a.origin(c.Context()) + "/reset#" + token
	}
	return c.JSON(result)
}

// createWorkspaceFor creates a workspace and invites its owner, who creates an account when accepting.
func (a *App) createWorkspaceFor(c fiber.Ctx) error {
	var form struct{ Name, Email string }
	if err := input(c, &form); err != nil {
		return err
	}
	name, err := normalizeWorkspaceName(form.Name)
	if err != nil {
		return err
	}
	email, err := normalizeEmail(form.Email)
	if err != nil {
		return err
	}
	ctx, id, wid, token, uid := c.Context(), newID(), newID(), secret(), actor(c).ID
	err = a.tx(ctx, func(q *db.Queries) error {
		if err := q.CreateWorkspace(ctx, db.CreateWorkspaceParams{ID: wid, Name: name}); err != nil {
			return err
		}
		if err := a.issueInvite(ctx, q, id, wid, nil, uid, email, "owner", token); err != nil {
			return err
		}
		if err := q.Audit(ctx, db.AuditParams{WorkspaceID: wid, ActorID: ptr(uid), Action: "workspace.created", Subject: name}); err != nil {
			return err
		}
		return q.Audit(ctx, db.AuditParams{WorkspaceID: wid, ActorID: ptr(uid), Action: "invitation.sent", Subject: email})
	})
	if err != nil {
		return err
	}
	return a.invitationResponse(c, id, email, token, 201)
}
