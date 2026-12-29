package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"planee/api/internal/db"

	"github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v3"
)

func TestPasswordRecovery(t *testing.T) {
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
	address := newID() + "@example.test"
	link, err := service.Bootstrap(t.Context(), "Password recovery", address)
	if err != nil {
		t.Fatal(err)
	}
	session, user := verifyInvitation(t, server, link, "Reset test owner", "")
	invoke(t, server, "", "POST", "/auth/forgot-password", map[string]string{"email": newID() + "@example.test"}, 204, nil)
	invoke(t, server, "", "POST", "/auth/forgot-password", map[string]string{"email": address}, 204, nil)

	// Seed a known reset link so the test can exercise the completion flow without a mail server.
	token := secret()
	if err := service.q.CreatePasswordReset(t.Context(), db.CreatePasswordResetParams{UserID: user.ID, TokenHash: digest(token)}); err != nil {
		t.Fatal(err)
	}
	form := map[string]string{"token": token, "password": "second temporary test passphrase"}
	invoke(t, server, "", "POST", "/auth/reset-password", form, 204, nil)
	invoke(t, server, "", "POST", "/auth/reset-password", form, 410, nil)
	invoke(t, server, session, "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, "", "POST", "/auth/login", map[string]string{"email": address, "password": "temporary passphrase for integration"}, 401, nil)
	invoke(t, server, "", "POST", "/auth/login", map[string]string{"email": address, "password": form["password"]}, 200, nil)
}

func TestProjectAccessAndConcurrentScheduling(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	config := Config{DatabaseURL: databaseURL, Origin: "http://planee.test", Development: true}
	service, err := Open(t.Context(), config, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	server := service.HTTP()
	ownerAddress := newID() + "@example.test"
	link, err := service.Bootstrap(t.Context(), "API test workspace", ownerAddress)
	if err != nil {
		t.Fatal(err)
	}
	owner, ownerLogin := verifyInvitation(t, server, link, "Workspace owner", "")
	var membership []struct{ ID string }
	invoke(t, server, owner, "GET", "/workspaces", nil, 200, &membership)
	if len(membership) != 1 {
		t.Fatalf("workspace count = %d", len(membership))
	}
	workspace := "/workspaces/" + membership[0].ID

	colleagueAddress := newID() + "@example.test"
	var invitation struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, server, owner, "POST", workspace+"/invites", map[string]any{"email": colleagueAddress}, 201, &invitation)
	colleague, colleagueLogin := verifyInvitation(t, server, invitation.Link, "Project member", "")
	invoke(t, server, "", "POST", "/auth/accept-invite", map[string]any{"token": tokenFrom(invitation.Link), "password": "temporary passphrase for integration"}, 410, nil)

	var project struct{ ID string }
	invoke(t, server, owner, "POST", workspace+"/projects", map[string]any{"name": "Private schedule"}, 201, &project)
	path := workspace + "/projects/" + project.ID
	invoke(t, server, colleague, "GET", path+"/tasks", nil, 404, nil)
	invoke(t, server, owner, "POST", path+"/invites", map[string]any{"email": colleagueAddress}, 201, &invitation)
	invoke(t, server, owner, "POST", "/auth/accept-invite", map[string]any{"token": tokenFrom(invitation.Link)}, 403, nil)
	invoke(t, server, colleague, "GET", path, nil, 404, nil)
	colleague, _ = verifyInvitation(t, server, invitation.Link, "", colleague)
	invoke(t, server, colleague, "GET", path, nil, 200, nil)
	invoke(t, server, colleague, "POST", path+"/invites", map[string]any{"email": ownerAddress}, 403, nil)

	t.Run("project settings revision and audit", func(t *testing.T) {
		var before, saved db.Project
		invoke(t, server, owner, "GET", path, nil, 200, &before)
		revision := strconv.FormatInt(before.Revision, 10)
		current := http.Header{"If-Match": {strconv.Quote(revision)}}
		form := projectForm{Name: "برنامهٔ انتشار", Description: "مرحلهٔ اول\nمرحلهٔ دوم"}
		assertError := func(session string, header http.Header, status int, code string) {
			t.Helper()
			var failure struct{ Code string }
			invoke(t, server, session, "PATCH", path, projectForm{Name: "Rejected change"}, status, &failure, header)
			if failure.Code != code {
				t.Fatalf("problem code = %q, want %q", failure.Code, code)
			}
		}
		assertError(owner, http.Header{"If-Match": {revision}}, 422, "projectRevisionRequired")
		assertError(colleague, current, 403, "forbidden")
		invoke(t, server, owner, "PATCH", path, form, 200, &saved, current)
		assertError(owner, current, 409, "projectConflict")
		var persisted db.Project
		invoke(t, server, owner, "GET", path, nil, 200, &persisted)
		for _, result := range []db.Project{saved, persisted} {
			if result.Name != form.Name || result.Description != form.Description || result.Revision != before.Revision+1 || result.Archived {
				t.Fatalf("unexpected project after settings update: %+v", result)
			}
		}
		var audit []struct{ Action, Subject string }
		invoke(t, server, owner, "GET", path+"/audit", nil, 200, &audit)
		updates := 0
		for _, entry := range audit {
			if entry.Action == "project.updated" && entry.Subject == project.ID {
				updates++
			}
		}
		if updates != 1 {
			t.Fatalf("project update audit count = %d, want 1", updates)
		}
	})

	type task struct {
		ID      string
		Version int32
		Title   string
	}
	var first, second task
	invoke(t, server, owner, "POST", path+"/tasks", map[string]any{"title": "Design α", "assignee_id": colleagueLogin.ID}, 201, &first)
	invoke(t, server, colleague, "POST", path+"/tasks", map[string]any{"title": "Ship β", "status": "progress"}, 201, &second)
	left := map[string]any{"predecessor_id": first.ID, "successor_id": second.ID}
	right := map[string]any{"predecessor_id": second.ID, "successor_id": first.ID}
	codes := make(chan int, 2)
	for _, edge := range []map[string]any{left, right} {
		go func(edge map[string]any) {
			result, err := request(server, owner, "POST", path+"/dependencies", edge)
			if err != nil {
				codes <- 0
				return
			}
			result.Body.Close()
			codes <- result.StatusCode
		}(edge)
	}
	x, y := <-codes, <-codes
	if !(x == 204 && y == 422 || x == 422 && y == 204) {
		t.Fatalf("concurrent edges: statuses %d, %d", x, y)
	}

	dates := map[string]any{"title": first.Title, "status": "todo", "priority": "none", "start_date": "2026-12-21", "finish_date": "2026-12-22", "version": first.Version, "assignee_id": colleagueLogin.ID}
	invoke(t, server, colleague, "PUT", path+"/tasks/"+first.ID, dates, 200, nil)
	invoke(t, server, owner, "PUT", path+"/tasks/"+first.ID, dates, 409, nil)
	invoke(t, server, owner, "POST", path+"/tasks/"+first.ID+"/comments", map[string]any{"body": "Please review", "mentions": []string{colleagueLogin.ID}}, 204, nil)
	var events struct{ Items []struct{ Kind string } }
	invoke(t, server, colleague, "GET", "/notifications", nil, 200, &events)
	if !hasKind(events.Items, "assignment") || !hasKind(events.Items, "mention") {
		t.Fatalf("expected assignment and mention, got %+v", events.Items)
	}

	// An administrator gains workspace capabilities without project content access.
	invoke(t, server, owner, "POST", workspace+"/transfer", map[string]any{"user_id": colleagueLogin.ID}, 204, nil)
	invoke(t, server, colleague, "DELETE", workspace+"/people/"+ownerLogin.ID, nil, 204, nil)
	invoke(t, server, owner, "GET", path, nil, 404, nil)
	var recoverable []string
	invoke(t, server, colleague, "GET", workspace+"/recovery", nil, 200, &recoverable)
	if len(recoverable) != 1 || recoverable[0] != project.ID {
		t.Fatalf("orphaned projects: %v", recoverable)
	}
	invoke(t, server, colleague, "POST", workspace+"/recovery/"+project.ID, map[string]any{"email": colleagueAddress}, 201, &invitation)
	colleague, _ = verifyInvitation(t, server, invitation.Link, "", colleague)
	invoke(t, server, colleague, "GET", path+"/invites", nil, 200, nil)
}

type testUser struct {
	ID       string
	Redirect string
}

func tokenFrom(link string) string {
	_, token, _ := strings.Cut(link, "#")
	return token
}
func verifyInvitation(t *testing.T, server *fiber.App, link, name, cookie string) (string, testUser) {
	t.Helper()
	var accepted testUser
	result := invoke(t, server, cookie, "POST", "/auth/accept-invite", map[string]any{
		"token": tokenFrom(link), "name": name, "password": "temporary passphrase for integration",
	}, 200, &accepted)
	if len(result.Cookies()) != 1 {
		t.Fatalf("expected session cookie")
	}
	session := result.Cookies()[0]
	cookie = session.Name + "=" + session.Value
	invoke(t, server, cookie, "GET", "/auth/me", nil, 200, &accepted)
	return cookie, accepted
}
func hasKind(items []struct{ Kind string }, value string) bool {
	for _, item := range items {
		if item.Kind == value {
			return true
		}
	}
	return false
}
func request(server *fiber.App, cookie, method, path string, body any, headers ...http.Header) (*http.Response, error) {
	payload := []byte{}
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	req := httptest.NewRequestWithContext(context.Background(), method, "http://planee.test/api/v1"+path, bytes.NewReader(payload))
	req.Header.Set("Origin", "http://planee.test")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", cookie)
	for _, header := range headers {
		for key, values := range header {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	}
	return server.Test(req)
}
func invoke(t *testing.T, server *fiber.App, cookie, method, path string, body any, status int, dest any, headers ...http.Header) *http.Response {
	t.Helper()
	result, err := request(server, cookie, method, path, body, headers...)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Body.Close()
	data, err := io.ReadAll(result.Body)
	if err != nil {
		t.Fatal(err)
	}
	if result.StatusCode != status {
		t.Fatal(fmt.Sprintf("%s %s got %d, want %d: %s", method, path, result.StatusCode, status, data))
	}
	if dest != nil {
		if err := json.Unmarshal(data, dest); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

func TestRealtimeReplayBetweenInstancesWithoutBroker(t *testing.T) {
	url := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	config := Config{DatabaseURL: url, Origin: "http://planee.test", Development: true}
	source, err := Open(t.Context(), config, false)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	receiver, err := Open(t.Context(), config, false)
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()

	sender := source.HTTP()
	ownerLink, err := source.Bootstrap(t.Context(), "Realtime test", newID()+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := verifyInvitation(t, sender, ownerLink, "Message sender", "")
	var workspaces []struct{ ID string }
	invoke(t, sender, owner, "GET", "/workspaces", nil, 200, &workspaces)
	workspace := "/workspaces/" + workspaces[0].ID
	var invitation struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, sender, owner, "POST", workspace+"/invites", map[string]any{"email": newID() + "@example.test"}, 201, &invitation)
	member, record := verifyInvitation(t, sender, invitation.Link, "Message receiver", "")
	var chat struct{ ID string }
	invoke(t, sender, owner, "POST", workspace+"/chats/direct", map[string]any{"user_id": record.ID}, 200, &chat)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := receiver.HTTP()
	go func() { _ = server.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true}) }()
	defer server.ShutdownWithTimeout(2 * time.Second)
	address := listener.Addr().String()
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	openStream := func(after string) (*http.Response, *bufio.Reader) {
		req, err := http.NewRequestWithContext(ctx, "GET", "http://"+address+"/api/v1/events?after=0", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", member)
		if after != "" {
			req.Header.Set("Last-Event-ID", after)
		}
		result, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if result.StatusCode != 200 {
			t.Fatalf("SSE status=%d", result.StatusCode)
		}
		reader := bufio.NewReader(result.Body)
		if received := readSSE(t, reader, "ready"); !strings.Contains(received, "ready") {
			t.Fatal(received)
		}
		return result, reader
	}
	stream, reader := openStream("")
	defer stream.Body.Close()

	socket := func(cookie string) *websocket.Conn {
		headers := http.Header{"Cookie": {cookie}, "Origin": {config.Origin}}
		conn, response, err := websocket.DefaultDialer.DialContext(ctx, "ws://"+address+"/api/v1/chat/ws", headers)
		if err != nil {
			t.Fatalf("upgrade: %v, response=%v", err, response)
		}
		t.Cleanup(func() { _ = conn.Close() })
		_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		return conn
	}
	memberSocket := socket(member)
	ownerSocket := socket(owner)
	if err := memberSocket.WriteJSON(chatCommand{Type: "subscribe", ConversationID: chat.ID}); err != nil {
		t.Fatal(err)
	}
	readChatFrame(t, memberSocket, "subscribed")
	frame := chatCommand{Type: "send", ConversationID: chat.ID, ClientID: newID(), Body: "Delivered after reconciliation"}
	// Write through a different App instance. No Valkey or shared in-memory signal is present.
	ownerUser, err := source.q.SessionUser(ctx, digest(strings.TrimPrefix(owner, sessionCookie+"=")))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := source.sendMessage(ctx, digest(strings.TrimPrefix(owner, sessionCookie+"=")), frame)
	if err != nil || msg.SenderID != ownerUser.ID {
		t.Fatalf("send failed: %v", err)
	}
	payload := readChatFrame(t, memberSocket, "messages")
	items, _ := json.Marshal(payload["items"])
	if !bytes.Contains(items, []byte(frame.Body)) {
		t.Fatal(string(items))
	}
	event := readSSE(t, reader, "notification")
	if !strings.Contains(event, "\"kind\":\"chat\"") {
		t.Fatal(event)
	}
	last := ""
	for _, line := range strings.Split(event, "\n") {
		if strings.HasPrefix(line, "id:") {
			last = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
		}
	}
	if last == "" {
		t.Fatal("SSE cursor missing")
	}
	stream.Body.Close()
	if err := ownerSocket.WriteJSON(frame); err != nil {
		t.Fatal(err)
	}
	ack := readChatFrame(t, ownerSocket, "ack")
	if ack["sequence"] != float64(msg.Sequence) {
		t.Fatalf("duplicate acknowledgement: %v", ack)
	}

	second := chatCommand{Type: "send", ConversationID: chat.ID, ClientID: newID(), Body: "Missed while disconnected"}
	if err := ownerSocket.WriteJSON(second); err != nil {
		t.Fatal(err)
	}
	readChatFrame(t, ownerSocket, "ack")
	longest := chatCommand{Type: "send", ConversationID: chat.ID, ClientID: newID(), Body: strings.Repeat("😀", 4000)}
	if err := ownerSocket.WriteJSON(longest); err != nil {
		t.Fatal(err)
	}
	readChatFrame(t, ownerSocket, "ack")
	replayed, replayReader := openStream(last)
	defer replayed.Body.Close()
	if event := readSSE(t, replayReader, "notification"); strings.Contains(event, "id: "+last+"\n") {
		t.Fatalf("replayed the already received notification: %s", event)
	}
	var history []struct{ Body string }
	invoke(t, sender, member, "GET", workspace+"/chats/"+chat.ID+"/messages", nil, 200, &history)
	if len(history) != 3 || history[2].Body != longest.Body || history[1].Body != second.Body {
		t.Fatalf("history: %+v", history)
	}
}

func readSSE(t *testing.T, stream *bufio.Reader, name string) string {
	t.Helper()
	var event strings.Builder
	for {
		line, err := stream.ReadString('\n')
		if err != nil {
			t.Fatalf("waiting for SSE %s: %v", name, err)
		}
		if strings.TrimSpace(line) == "" {
			payload := event.String()
			event.Reset()
			if strings.Contains(payload, "event: "+name+"\n") {
				return payload
			}
			continue
		}
		event.WriteString(line)
	}
}
func readChatFrame(t *testing.T, socket *websocket.Conn, kind string) map[string]any {
	t.Helper()
	frame := map[string]any{}
	if err := socket.ReadJSON(&frame); err != nil {
		t.Fatalf("waiting for chat frame %s: %v", kind, err)
	}
	if frame["type"] != kind {
		t.Fatalf("want chat frame %s: %v", kind, frame)
	}
	return frame
}
