package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

func (a *App) agentChatHistory(c fiber.Ctx) error {
	before, size, err := agentSequencePage(c)
	if err != nil {
		return err
	}
	ctx := c.Context()
	conv, err := a.q.ProjectConversation(ctx, db.ProjectConversationParams{WorkspaceID: workspace(c), ProjectID: ptr(projectID(c))})
	if err != nil {
		return err
	}
	items, err := a.q.AgentProjectMessages(ctx, db.AgentProjectMessagesParams{ConversationID: conv.ID, BeforeSequence: before, PageSize: size + 1})
	if err != nil {
		return err
	}
	next := ""
	if len(items) > int(size) {
		items = items[:size]
		next = strconv.FormatInt(items[len(items)-1].Sequence, 10)
	}
	return c.JSON(fiber.Map{"items": items, "next_after": next, "latest_sequence": conv.Sequence})
}

func (a *App) agentSendChat(c fiber.Ctx) error {
	var form struct {
		Body string `json:"body"`
	}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	form.Body = strings.TrimSpace(form.Body)
	if form.Body == "" || utf8.RuneCountInString(form.Body) > 4000 {
		return problem(422, "chatLength", "Write a message up to 4,000 characters")
	}
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	ctx := c.Context()
	conv, err := scope.queries.ProjectConversation(ctx, db.ProjectConversationParams{WorkspaceID: scope.project.WorkspaceID, ProjectID: &scope.project.ID})
	if err != nil {
		return err
	}
	uid := actor(c).ID
	message, err := a.storeChatMessage(ctx, scope.queries, uid, conv, chatCommand{
		Body: form.Body, ClientID: digest("agent.chat:" + c.Get("Idempotency-Key")),
	})
	if err != nil {
		return err
	}
	return c.Status(201).JSON(fiber.Map{"sequence": message.Sequence, "sender_id": uid, "created_at": message.CreatedAt})
}

func (a *App) agentMarkChatRead(c fiber.Ctx) error {
	var form struct {
		Sequence *int64 `json:"sequence"`
	}
	if err := agentInput(c, &form); err != nil {
		return err
	}
	scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
	ctx := c.Context()
	conv, err := scope.queries.ProjectConversation(ctx, db.ProjectConversationParams{WorkspaceID: scope.project.WorkspaceID, ProjectID: &scope.project.ID})
	if err != nil {
		return err
	}
	if form.Sequence == nil || *form.Sequence < 0 || *form.Sequence > conv.Sequence {
		return problem(422, "chatCursor", "Provide a valid project message sequence")
	}
	uid := actor(c).ID
	if err := scope.queries.MarkConversationRead(ctx, db.MarkConversationReadParams{ConversationID: conv.ID, UserID: uid, Sequence: *form.Sequence}); err != nil {
		return err
	}
	if *form.Sequence == conv.Sequence {
		if err := scope.queries.ClearChatNotifications(ctx, db.ClearChatNotificationsParams{UserID: uid, ConversationID: &conv.ID}); err != nil {
			return err
		}
	}
	return c.SendStatus(204)
}

type invitationReceipt struct {
	ID       string `json:"id"`
	Delivery string `json:"delivery"`
}

func (a *App) agentInvitationWrite(operation string, status int) fiber.Handler {
	return func(c fiber.Ctx) error {
		var email, token string
		return a.runAgentProjectWrite(c, "invitations", operation, status, func(c fiber.Ctx) error {
			scope := c.Locals(agentWriteScopeKey).(agentWriteScope)
			ctx, q, p := c.Context(), scope.queries, scope.project
			token = secret()
			var id string
			if operation == "invitation.create" {
				var form struct {
					Email string `json:"email"`
				}
				if err := agentInput(c, &form); err != nil {
					return err
				}
				address, err := normalizeEmail(form.Email)
				if err != nil {
					return err
				}
				id, email = newID(), address
				if err := a.agentInviteRecipient(ctx, q, p, email); err != nil {
					return err
				}
				if err := a.issueInvite(ctx, q, id, p.WorkspaceID, &p.ID, actor(c).ID, email, "contributor", token); err != nil {
					return err
				}
			} else {
				if err := agentInput(c, &struct{}{}); err != nil {
					return err
				}
				invitation, err := q.InviteByID(ctx, db.InviteByIDParams{ID: c.Params("invite"), WorkspaceID: p.WorkspaceID, ProjectID: &p.ID})
				if err != nil {
					return err
				}
				if invitation.Role != "contributor" {
					return problem(403, "humanContributorRequired", "Only Contributor invitations can be managed with this grant")
				}
				id, email = invitation.ID, invitation.Email
				if err := a.agentInviteRecipient(ctx, q, p, email); err != nil {
					return err
				}
				if err := changed(q.RotateInvite(ctx, db.RotateInviteParams{ID: id, TokenHash: digest(token)})); err != nil {
					return err
				}
			}
			return c.Status(status).JSON(invitationReceipt{ID: id, Delivery: "pending"})
		}, func(params db.GetAgentReceiptParams, payload json.RawMessage) json.RawMessage {
			var receipt invitationReceipt
			if err := json.Unmarshal(payload, &receipt); err != nil {
				return payload
			}
			switch {
			case a.config.Development && a.config.SMTPAddress == "":
				receipt.Delivery = "development"
				// The existing development mail sink is available to the operator.
				_ = a.sendMail(c.Context(), email, "You’re invited to Planee", "دعوت به Planee", "/invite#"+token)
			case a.config.SMTPAddress == "":
				receipt.Delivery = "not_configured"
			default:
				receipt.Delivery = "sent"
				if err := a.sendMail(c.Context(), email, "You’re invited to Planee", "دعوت به Planee", "/invite#"+token); err != nil {
					receipt.Delivery = "unknown"
					slog.Warn("agent invitation delivery could not be confirmed", "invite", receipt.ID)
				}
			}
			ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Context()), 3*time.Second)
			defer cancel()
			err := a.q.AgentInviteDelivery(ctx, db.AgentInviteDeliveryParams{
				AgentID: params.AgentID, Operation: params.Operation, ScopeID: params.ScopeID, RequestKey: params.RequestKey, Delivery: receipt.Delivery,
			})
			if err != nil {
				slog.Warn("agent invitation delivery result could not be recorded", "invite", receipt.ID)
				return payload
			}
			result, err := json.Marshal(receipt)
			if err != nil {
				return payload
			}
			return result
		})
	}
}

func (a *App) agentInviteRecipient(ctx context.Context, q *db.Queries, p db.Project, email string) error {
	person, err := q.UserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(422, "inviteToWorkspaceFirst", "Invite this person to the workspace first")
	}
	if err != nil {
		return err
	}
	if _, err := q.WorkspaceRole(ctx, db.WorkspaceRoleParams{WorkspaceID: p.WorkspaceID, UserID: person.ID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(422, "inviteToWorkspaceFirst", "Invite this person to the workspace first")
		}
		return err
	}
	return nil
}
