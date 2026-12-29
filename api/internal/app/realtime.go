package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/sse"
	"github.com/jackc/pgx/v5"
	"github.com/valkey-io/valkey-go"
	"golang.org/x/time/rate"
)

type signal struct {
	mu sync.Mutex
	ch chan struct{}
}

func newSignal() *signal { return &signal{ch: make(chan struct{})} }
func (s *signal) wait() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ch
}
func (s *signal) notify() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.ch)
	s.ch = make(chan struct{})
}

const channel = "planee:events:v1"

func withRetryClock(ctx context.Context, interval time.Duration, work func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		work()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *App) getBroker() valkey.Client {
	a.brokerMu.RLock()
	defer a.brokerMu.RUnlock()
	return a.valkey
}

func (a *App) connectBroker() (valkey.Client, error) {
	client, err := valkey.NewClient(valkey.ClientOption{
		InitAddress:       []string{a.config.ValkeyAddress},
		ForceSingleClient: true,
		Dialer:            net.Dialer{Timeout: 2 * time.Second},
	})
	if err != nil {
		return nil, err
	}
	a.brokerMu.Lock()
	defer a.brokerMu.Unlock()
	if a.closed {
		client.Close()
		return nil, context.Canceled
	}
	a.valkey = client
	return client, nil
}

func (a *App) receiveWakeups(ctx context.Context) {
	withRetryClock(ctx, 2*time.Second, func() {
		client := a.getBroker()
		if client == nil {
			var err error
			client, err = a.connectBroker()
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("Valkey unavailable; using database reconciliation", "error", err)
				}
				return
			}
		}
		err := client.Receive(ctx, client.B().Subscribe().Channel(channel).Build(), func(_ valkey.PubSubMessage) {
			a.wake.notify()
		})
		if err != nil && ctx.Err() == nil {
			slog.Warn("Valkey subscription interrupted", "error", err)
		}
	})
}

func (a *App) runOutbox(ctx context.Context) {
	withRetryClock(ctx, time.Second, func() {
		client := a.getBroker()
		if client == nil {
			return
		}
		workCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		err := a.tx(workCtx, func(q *db.Queries) error {
			items, err := q.ClaimOutbox(workCtx)
			if err != nil {
				return err
			}
			if len(items) == 0 {
				return nil
			}
			if err := client.Do(workCtx, client.B().Publish().Channel(channel).Message("changed").Build()).Error(); err != nil {
				return err
			}
			ids := make([]int64, len(items))
			for i, item := range items {
				ids[i] = item.ID
			}
			return q.DeleteOutbox(workCtx, ids)
		})
		if err != nil && ctx.Err() == nil {
			slog.Warn("outbox relay delayed", "error", err)
		}
	})
}

func (a *App) notify(ctx context.Context, q *db.Queries, ids []string, notice db.CreateNotificationParams) error {
	if len(ids) == 0 {
		return nil
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	for _, uid := range slices.Compact(ids) {
		seq, err := q.NextEventSequence(ctx, uid)
		if err != nil {
			return err
		}
		notice.UserID, notice.Sequence = uid, seq
		if err := q.CreateNotification(ctx, notice); err != nil {
			return err
		}
	}
	return q.EnqueueEvent(ctx, "notification")
}

type noticeScope struct{ workspace, project, conversation string }

// checked holds one batch's access results. Use a new map per batch so revoked access takes effect on the next one.
func (a *App) noticeVisible(ctx context.Context, uid string, n db.Notification, checked map[noticeScope]bool) (bool, error) {
	if n.Kind == "invitation" {
		return true, nil
	}
	scope := noticeScope{workspace: n.WorkspaceID}
	if n.ConversationID != nil {
		scope.conversation = *n.ConversationID
	} else if n.ProjectID != nil {
		scope.project = *n.ProjectID
	}
	if allowed, ok := checked[scope]; ok {
		return allowed, nil
	}
	allowed, err := a.noticeScopeVisible(ctx, uid, scope)
	if err == nil {
		checked[scope] = allowed
	}
	return allowed, err
}

func (a *App) noticeScopeVisible(ctx context.Context, uid string, scope noticeScope) (bool, error) {
	var err error
	if scope.conversation != "" {
		_, err = a.conversationAccess(ctx, a.q, uid, scope.workspace, scope.conversation)
	} else {
		_, err = a.role(ctx, a.q, uid, scope.workspace, scope.project, "read")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	var httpErr *fiber.Error
	if errors.As(err, &httpErr) && httpErr.Code == 403 {
		return false, nil
	}
	return err == nil, err
}

func cursor(value string) int64 {
	i, err := strconv.ParseInt(value, 10, 64)
	if err != nil || i < 0 {
		return 0
	}
	return i
}

func (a *App) notifications(c fiber.Ctx) error {
	ctx, uid := c.Context(), actor(c).ID
	watermark, err := a.q.EventCursor(ctx, uid)
	if err != nil {
		return err
	}
	items, err := a.q.RecentNotifications(ctx, db.RecentNotificationsParams{UserID: uid, Before: cursor(c.Query("before"))})
	if err != nil {
		return err
	}
	visible := []db.Notification{}
	var next int64
	checked := map[noticeScope]bool{}
	for _, n := range items {
		allowed, err := a.noticeVisible(ctx, uid, n, checked)
		if err != nil {
			return err
		}
		if allowed {
			visible = append(visible, n)
		}
	}
	if len(items) == 100 {
		next = items[len(items)-1].Sequence
	}
	return c.JSON(fiber.Map{"items": visible, "cursor": watermark, "next_before": next})
}

func (a *App) readNotification(c fiber.Ctx) error {
	err := changed(a.q.MarkNotificationRead(c.Context(), db.MarkNotificationReadParams{UserID: actor(c).ID, Sequence: cursor(c.Params("sequence"))}))
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

func (a *App) events() fiber.Handler {
	return sse.New(sse.Config{
		HeartbeatInterval: 15 * time.Second,
		WriteTimeout:      5 * time.Second,
		Handler: func(c fiber.Ctx, stream *sse.Stream) error {
			token, uid := c.Locals("session").(string), actor(c).ID
			release, ok := a.reserveConnection(uid, &a.streamCount)
			if !ok {
				return stream.Event(sse.Event{Name: "limit", Retry: 30 * time.Second, Data: "{}"})
			}
			defer release()
			position := cursor(c.Query("after"))
			if last := c.Get("Last-Event-ID"); last != "" {
				position = cursor(last)
			}
			ctx, cancel := a.httpDeadline()
			latest, err := a.q.EventCursor(ctx, uid)
			cancel()
			if err != nil {
				return err
			}
			if position > latest {
				if err := stream.Event(sse.Event{Name: "reset", ID: strconv.FormatInt(latest, 10), Data: "{}"}); err != nil {
					return err
				}
				position = latest
			}
			if err := stream.Event(sse.Event{Name: "ready", Retry: 3 * time.Second, Data: "{}"}); err != nil {
				return err
			}
			ticker := time.NewTicker(5 * time.Second)
			defer ticker.Stop()
			for {
				wake := a.wake.wait()
				ctx, cancel := a.httpDeadline()
				next, more, err := a.deliverNotifications(ctx, stream, token, uid, position)
				cancel()
				if errors.Is(err, pgx.ErrNoRows) {
					_ = stream.Event(sse.Event{Name: "session-ended", Data: "{}"})
					return nil
				}
				if err != nil {
					return err
				}
				position = next
				if more {
					continue
				}
				select {
				case <-stream.Done():
					return nil
				case <-a.lifecycle.Done():
					return nil
				case <-ticker.C:
				case <-wake:
				}
			}
		},
	})
}

func (a *App) deliverNotifications(ctx context.Context, stream *sse.Stream, token, uid string, position int64) (int64, bool, error) {
	if _, err := a.q.SessionUser(ctx, token); err != nil {
		return position, false, err
	}
	items, err := a.q.NotificationsAfter(ctx, db.NotificationsAfterParams{UserID: uid, After: position})
	if err != nil {
		return position, false, err
	}
	checked := map[noticeScope]bool{}
	for _, n := range items {
		position = n.Sequence
		allowed, err := a.noticeVisible(ctx, uid, n, checked)
		if err != nil {
			return position, false, err
		}
		event := sse.Event{Name: "cursor", ID: strconv.FormatInt(position, 10), Data: "{}"}
		if allowed {
			event.Name, event.Data = "notification", n
		}
		if err := stream.Event(event); err != nil {
			return position, false, err
		}
	}
	return position, len(items) == 100, nil
}

func (a *App) conversationAccess(ctx context.Context, q *db.Queries, uid, wid, id string) (db.Conversation, error) {
	conv, err := q.GetConversation(ctx, id)
	if err != nil {
		return conv, err
	}
	if wid != "" && conv.WorkspaceID != wid {
		return conv, pgx.ErrNoRows
	}
	if conv.ProjectID != nil {
		_, err := a.role(ctx, q, uid, conv.WorkspaceID, *conv.ProjectID, "chat")
		return conv, err
	}
	if conv.ParticipantA == nil || conv.ParticipantB == nil || (uid != *conv.ParticipantA && uid != *conv.ParticipantB) {
		return conv, pgx.ErrNoRows
	}
	for _, member := range []string{*conv.ParticipantA, *conv.ParticipantB} {
		if _, err := a.role(ctx, q, member, conv.WorkspaceID, "", "chat"); err != nil {
			return conv, err
		}
	}
	return conv, nil
}

func (a *App) conversations(c fiber.Ctx) error {
	if _, err := a.require(c, "chat"); err != nil {
		return err
	}
	items, err := a.q.ListConversations(c.Context(), db.ListConversationsParams{WorkspaceID: workspace(c), UserID: ptr(actor(c).ID)})
	if err != nil {
		return err
	}
	return c.JSON(items)
}

func (a *App) directChat(c fiber.Ctx) error {
	var form struct {
		UserID string `json:"user_id"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	uid := actor(c).ID
	if uid == form.UserID || form.UserID == "" {
		return problem(422, "otherMember", "Choose another workspace member")
	}
	var id string
	err := a.scoped(c, "chat", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		wid := workspace(c)
		if _, err := a.role(ctx, q, form.UserID, wid, "", "chat"); err != nil {
			return err
		}
		people := []string{uid, form.UserID}
		slices.Sort(people)
		var err error
		id, err = q.CreateDirectChat(ctx, db.CreateDirectChatParams{ID: newID(), WorkspaceID: wid, ParticipantA: &people[0], ParticipantB: &people[1]})
		return err
	})
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": id})
}

func (a *App) history(c fiber.Ctx) error {
	ctx, uid, id := c.Context(), actor(c).ID, c.Params("chat")
	if _, err := a.conversationAccess(ctx, a.q, uid, workspace(c), id); err != nil {
		return err
	}
	if after := c.Query("after"); after != "" {
		items, err := a.q.MessagesAfter(ctx, db.MessagesAfterParams{ConversationID: id, After: cursor(after)})
		if err != nil {
			return err
		}
		return c.JSON(items)
	}
	items, err := a.q.RecentMessages(ctx, db.RecentMessagesParams{ConversationID: id, Before: cursor(c.Query("before"))})
	if err != nil {
		return err
	}
	slices.Reverse(items)
	return c.JSON(items)
}

func (a *App) readChat(c fiber.Ctx) error {
	var form struct {
		Sequence int64 `json:"sequence"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	err := a.scoped(c, "chat", func(ctx context.Context, q *db.Queries, _ db.Project) error {
		uid, id := actor(c).ID, c.Params("chat")
		conv, err := a.conversationAccess(ctx, q, uid, workspace(c), id)
		if err != nil {
			return err
		}
		if form.Sequence < 0 || form.Sequence > conv.Sequence {
			return problem(422, "chatCursor", "Invalid chat cursor")
		}
		if err := q.MarkConversationRead(ctx, db.MarkConversationReadParams{ConversationID: id, UserID: uid, Sequence: form.Sequence}); err != nil {
			return err
		}
		if form.Sequence == conv.Sequence {
			return q.ClearChatNotifications(ctx, db.ClearChatNotificationsParams{UserID: uid, ConversationID: &id})
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.SendStatus(204)
}

type chatCommand struct {
	Type           string `json:"type"`
	ConversationID string `json:"conversation_id"`
	ClientID       string `json:"client_id"`
	Body           string `json:"body"`
	After          int64  `json:"after"`
}

func (a *App) sendMessage(ctx context.Context, token string, command chatCommand) (db.Message, error) {
	var message db.Message
	command.Body = strings.TrimSpace(command.Body)
	if command.Body == "" || utf8.RuneCountInString(command.Body) > 4000 || len(command.ClientID) < 16 || len(command.ClientID) > 80 {
		return message, problem(422, "chatLength", "Write a message up to 4,000 characters")
	}
	conv, err := a.q.GetConversation(ctx, command.ConversationID)
	if err != nil {
		return message, err
	}
	err = a.tx(ctx, func(q *db.Queries) error {
		if _, err := q.LockWorkspace(ctx, conv.WorkspaceID); err != nil {
			return err
		}
		user, err := q.SessionUser(ctx, token)
		if err != nil {
			return err
		}
		conv, err := a.conversationAccess(ctx, q, user.ID, conv.WorkspaceID, conv.ID)
		if err != nil {
			return err
		}
		if conv.ProjectID != nil {
			p, err := q.GetProject(ctx, db.GetProjectParams{ID: *conv.ProjectID, WorkspaceID: conv.WorkspaceID})
			if err != nil {
				return err
			}
			if p.Archived {
				return problem(409, "restoreToChat", "Restore the project before sending messages")
			}
		}
		message, err = a.storeChatMessage(ctx, q, user.ID, conv, command)
		return err
	})
	if err == nil {
		a.wake.notify()
	}
	return message, err
}

func (a *App) storeChatMessage(ctx context.Context, q *db.Queries, uid string, conv db.Conversation, command chatCommand) (db.Message, error) {
	var message db.Message
	var err error
	if _, err := q.LockConversation(ctx, conv.ID); err != nil {
		return message, err
	}
	message, err = q.MessageByClientID(ctx, db.MessageByClientIDParams{ConversationID: conv.ID, SenderID: uid, ClientID: command.ClientID})
	if err == nil {
		return message, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return message, err
	}
	seq, err := q.NextMessageSequence(ctx, conv.ID)
	if err != nil {
		return message, err
	}
	message, err = q.CreateMessage(ctx, db.CreateMessageParams{
		ConversationID: conv.ID, Sequence: seq, SenderID: uid, ClientID: command.ClientID, Body: command.Body,
	})
	if err != nil {
		return message, err
	}
	recipients := []string{}
	kind := "New direct message"
	if conv.ProjectID == nil {
		recipients = append(recipients, *conv.ParticipantA, *conv.ParticipantB)
	} else {
		kind = "New project message"
		people, err := q.ProjectPeople(ctx, *conv.ProjectID)
		if err != nil {
			return message, err
		}
		for _, person := range people {
			recipients = append(recipients, person.ID)
		}
	}
	recipients = slices.DeleteFunc(recipients, func(id string) bool { return id == uid })
	if err := a.notify(ctx, q, recipients, db.CreateNotificationParams{
		WorkspaceID: conv.WorkspaceID, ProjectID: conv.ProjectID, ConversationID: &conv.ID,
		Kind: "chat", Body: kind, Link: "/w/" + conv.WorkspaceID + "/messages?chat=" + conv.ID,
	}); err != nil {
		return message, err
	}
	if len(recipients) == 0 {
		return message, q.EnqueueEvent(ctx, "chat")
	}
	return message, nil
}

func (a *App) chatSocket() fiber.Handler {
	upgrade := websocket.New(a.runChatSocket, websocket.Config{HandshakeTimeout: 5 * time.Second})
	return func(c fiber.Ctx) error {
		// The addresses can change while Planee runs, so the library's fixed list does not fit.
		if !a.ownOrigin(c.Context(), c.Get("Origin")) {
			return problem(403, "invalidOrigin", "Request origin does not match Planee")
		}
		return upgrade(c)
	}
}

func (a *App) runChatSocket(conn *websocket.Conn) {
	defer conn.Close()
	uid := conn.Locals("actor").(db.SessionUserRow).ID
	token := conn.Locals("session").(string)
	release, ok := a.reserveConnection(uid, &a.chatCount)
	if !ok {
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "Too many connections"), time.Now().Add(time.Second))
		return
	}
	defer release()
	// Room for a 4,000 character message in any script, with JSON escapes.
	conn.SetReadLimit(32 << 10)
	_ = conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	commands := make(chan chatCommand, 8)
	done := make(chan struct{})
	defer close(done)
	go func() {
		defer close(commands)
		limit := rate.NewLimiter(5, 15)
		for {
			var command chatCommand
			if err := conn.ReadJSON(&command); err != nil {
				return
			}
			if !limit.Allow() {
				return
			}
			select {
			case commands <- command:
			case <-done:
				return
			}
		}
	}()
	write := func(value fiber.Map) error {
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteJSON(value)
	}
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	var chat string
	var position int64
	for {
		wake := a.wake.wait()
		ctx, cancel := a.httpDeadline()
		_, sessionErr := a.q.SessionUser(ctx, token)
		if sessionErr != nil {
			cancel()
			_ = write(fiber.Map{"type": "session-ended"})
			return
		}
		if chat != "" {
			if _, err := a.conversationAccess(ctx, a.q, uid, "", chat); err != nil {
				if err := write(fiber.Map{"type": "access-revoked", "conversation_id": chat}); err != nil {
					cancel()
					return
				}
				chat = ""
			} else {
				items, err := a.q.MessagesAfter(ctx, db.MessagesAfterParams{ConversationID: chat, After: position})
				if err != nil {
					cancel()
					return
				}
				if len(items) > 0 {
					if err := write(fiber.Map{"type": "messages", "conversation_id": chat, "items": items}); err != nil {
						cancel()
						return
					}
					position = items[len(items)-1].Sequence
				}
				if len(items) == 100 {
					cancel()
					continue
				}
			}
		}
		cancel()
		select {
		case <-a.lifecycle.Done():
			return
		case <-wake:
		case <-ticker.C:
		case <-ping.C:
			if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
				return
			}
		case command, ok := <-commands:
			if !ok {
				return
			}
			ctx, cancel := a.httpDeadline()
			err := a.handleChatCommand(ctx, command, uid, token, &chat, &position, write)
			cancel()
			if err != nil {
				title, code := "This conversation is unavailable", "conversationUnavailable"
				var coded *codedProblem
				if errors.As(err, &coded) {
					code = coded.code
				}
				var e *fiber.Error
				if errors.As(err, &e) {
					title = e.Message
				}
				if err := write(fiber.Map{"type": "error", "client_id": command.ClientID, "conversation_id": command.ConversationID, "title": title, "code": code}); err != nil {
					return
				}
			}
		}
	}
}

func (a *App) handleChatCommand(ctx context.Context, command chatCommand, uid, token string, chat *string, position *int64, write func(fiber.Map) error) error {
	switch command.Type {
	case "subscribe":
		if _, err := a.q.SessionUser(ctx, token); err != nil {
			return err
		}
		conversation, err := a.conversationAccess(ctx, a.q, uid, "", command.ConversationID)
		if err != nil {
			return err
		}
		if command.After < 0 || command.After > conversation.Sequence {
			return problem(422, "chatCursor", "Invalid chat cursor")
		}
		*chat, *position = conversation.ID, command.After
		return write(fiber.Map{"type": "subscribed", "conversation_id": conversation.ID})
	case "send":
		result, err := a.sendMessage(ctx, token, command)
		if err != nil {
			return err
		}
		return write(fiber.Map{"type": "ack", "client_id": command.ClientID, "conversation_id": result.ConversationID, "sequence": result.Sequence})
	default:
		return problem(422, "chatAction", "Unknown chat action")
	}
}

func (a *App) reserveConnection(user string, total *atomic.Int64) (func(), bool) {
	a.connectionMu.Lock()
	defer a.connectionMu.Unlock()
	if a.connections[user] >= 16 || a.streamCount.Load()+a.chatCount.Load() >= 400 {
		a.connectionRejects.Add(1)
		return nil, false
	}
	a.connections[user]++
	total.Add(1)
	return func() {
		a.connectionMu.Lock()
		defer a.connectionMu.Unlock()
		a.connections[user]--
		if a.connections[user] == 0 {
			delete(a.connections, user)
		}
		total.Add(-1)
	}, true
}

func (a *App) metrics(c fiber.Ctx) error {
	result, err := a.q.OutboxStatus(c.Context())
	if err != nil {
		return err
	}
	c.Type("txt")
	return c.SendString(fmt.Sprintf(
		"planee_sse_connections %d\nplanee_chat_connections %d\nplanee_connection_rejects_total %d\nplanee_auth_blocked_total %d\nplanee_outbox_pending %d\nplanee_outbox_oldest_seconds %g\n",
		a.streamCount.Load(), a.chatCount.Load(), a.connectionRejects.Load(), a.authBlocked.Load(), result.Pending, result.LagSeconds,
	))
}
