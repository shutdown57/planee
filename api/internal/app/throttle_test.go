package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

const testPassword = "temporary passphrase for throttling"

func TestAttemptLimit(t *testing.T) {
	limit := newAttemptLimit(2, time.Minute)
	if !limit.take("a") || !limit.take("a") || limit.take("a") || !limit.take("b") {
		t.Fatal("each key must get exactly two attempts")
	}
	limit.refund("a")
	if !limit.take("a") || limit.take("a") {
		t.Fatal("a refund must return one attempt")
	}
	limit.clear("a")
	if !limit.take("a") {
		t.Fatal("a cleared key must start again")
	}
	limit.entries["b"] = attemptWindow{count: 2, ends: time.Now().Add(-time.Second)}
	limit.entries["old"] = limit.entries["b"]
	limit.swept = time.Now().Add(-time.Hour)
	if !limit.take("b") {
		t.Fatal("an expired window must start again")
	}
	if _, kept := limit.entries["old"]; kept {
		t.Fatal("expired keys must be removed")
	}
}

func TestPasswordWorkWaitsForASlot(t *testing.T) {
	a := &App{passwordSlots: make(chan struct{}, 1)}
	release, err := a.passwordWork(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(50*time.Millisecond, release)
	if _, err = a.passwordWork(t.Context()); err != nil {
		t.Fatalf("a short queue must wait: %v", err)
	}
	var refused *codedProblem
	if _, err = a.passwordWork(t.Context()); !errors.As(err, &refused) || a.authBlocked.Load() != 1 {
		t.Fatalf("a full queue must refuse and be counted: %v", err)
	}
}

// throttleServer listens on loopback, which the API trusts as a proxy, so each test names its visitors.
func throttleServer(t *testing.T) (*App, *fiber.App, func(visitor, path string, body any) (int, string)) {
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
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go server.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true})
	t.Cleanup(func() { server.Shutdown() })
	return service, server, func(visitor, path string, body any) (int, string) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), "POST", "http://"+listener.Addr().String()+"/api/v1/auth/"+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "http://planee.test")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", visitor)
		result, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Body.Close()
		var failure struct{ Code string }
		json.NewDecoder(result.Body).Decode(&failure)
		if result.StatusCode == 429 && failure.Code == "rateLimited" && result.Header.Get("Retry-After") == "" {
			t.Error("a visitor limit must say when to retry")
		}
		return result.StatusCode, failure.Code
	}
}

func TestVisitorLimits(t *testing.T) {
	_, server, post := throttleServer(t)
	expect := func(visitor string, status int) {
		t.Helper()
		if got, code := post(visitor, "invite", map[string]string{"token": "unknown"}); got != status {
			t.Fatalf("%s got %d %s, want %d", visitor, got, code, status)
		}
	}
	for range 20 {
		expect("198.51.100.1", 410)
	}
	expect("198.51.100.1", 429)
	expect("203.0.113.9, 198.51.100.1", 429) // only the address the proxy appended counts
	expect("198.51.100.2", 410)

	for i := range 20 {
		expect(fmt.Sprintf("2001:db8:0:1::%x", i+1), 410)
	}
	expect("2001:db8:0:1:ffff::1", 429)
	expect("2001:db8:0:2::1", 410)

	// server.Test connects from 0.0.0.0, which is not a trusted proxy.
	for i := range 21 {
		want := 410
		if i == 20 {
			want = 429
		}
		header := http.Header{"X-Forwarded-For": {fmt.Sprintf("192.0.2.%d", i+1)}}
		invoke(t, server, "", "POST", "/auth/invite", map[string]string{"token": "unknown"}, want, nil, header)
	}
}

func TestAccountLimits(t *testing.T) {
	service, _, post := throttleServer(t)
	account := func() (string, string) {
		t.Helper()
		email := newID() + "@example.test"
		link, err := service.Bootstrap(t.Context(), "Throttle", email)
		if err != nil {
			t.Fatal(err)
		}
		if status, code := post("198.51.100.10", "accept-invite", map[string]string{"token": tokenFrom(link), "name": "Owner", "password": testPassword}); status >= 300 {
			t.Fatalf("accept invitation: %d %s", status, code)
		}
		user, err := service.q.UserByEmail(t.Context(), email)
		if err != nil {
			t.Fatal(err)
		}
		return email, user.ID
	}
	login := func(visitor, email, password string) (int, string) {
		t.Helper()
		return post(visitor, "login", map[string]string{"email": email, "password": password})
	}

	email, id := account()
	for range 25 {
		if status, code := login("198.51.100.20", email, testPassword); status >= 300 {
			t.Fatalf("successful sign-ins must not be limited: %d %s", status, code)
		}
	}

	// One guess per address, through sign-in and through an invitation for the same account.
	link, err := service.Bootstrap(t.Context(), "Second workspace", email)
	if err != nil {
		t.Fatal(err)
	}
	accept := func(visitor, password string) (int, string) {
		t.Helper()
		return post(visitor, "accept-invite", map[string]string{"token": tokenFrom(link), "password": password})
	}
	unknown := newID() + "@example.test"
	for i := range 20 {
		visitor := fmt.Sprintf("203.0.113.%d", i+1)
		guess := accept
		if i%2 == 0 {
			guess = func(visitor, password string) (int, string) { return login(visitor, email, password) }
		}
		if status, code := guess(visitor, "wrong password"); status != 401 {
			t.Fatalf("guess %d: %d %s", i, status, code)
		}
		if status, code := login(visitor, unknown, "wrong password"); status != 401 {
			t.Fatalf("unknown email, guess %d: %d %s", i, status, code)
		}
	}
	for name, attempt := range map[string]func() (int, string){
		"known":      func() (int, string) { return login("203.0.113.100", strings.ToUpper(email), testPassword) },
		"unknown":    func() (int, string) { return login("203.0.113.101", unknown, "wrong password") },
		"invitation": func() (int, string) { return accept("203.0.113.102", testPassword) },
	} {
		if status, code := attempt(); status != 429 || code != "signInPaused" {
			t.Fatalf("%s account must be paused: %d %s", name, status, code)
		}
	}

	// A reset is the way out.
	token := secret()
	if err := service.q.CreatePasswordReset(t.Context(), db.CreatePasswordResetParams{TokenHash: digest(token), UserID: id}); err != nil {
		t.Fatal(err)
	}
	if status, code := post("203.0.113.103", "reset-password", map[string]string{"token": token, "password": testPassword + " again"}); status != 204 {
		t.Fatalf("reset: %d %s", status, code)
	}
	if status, code := login("203.0.113.104", email, testPassword+" again"); status >= 300 {
		t.Fatalf("a reset must lift the pause: %d %s", status, code)
	}

	email, id = account()
	for i := range 5 {
		if status, code := post(fmt.Sprintf("203.0.113.%d", 110+i), "forgot-password", map[string]string{"email": email}); status != 204 {
			t.Fatalf("forgot password: %d %s", status, code)
		}
	}
	var resets int
	if err := service.pool.QueryRow(t.Context(), "SELECT count(*) FROM password_resets WHERE user_id = $1", id).Scan(&resets); err != nil {
		t.Fatal(err)
	}
	if resets != 3 {
		t.Fatalf("reset emails = %d, want 3", resets)
	}
}

func TestWithoutMailServer(t *testing.T) {
	service, server, post := throttleServer(t)
	service.config.Development = false
	if status, code := post("198.51.100.77", "forgot-password", map[string]string{"email": "anyone@example.test"}); status != 503 || code != "emailNotConfigured" {
		t.Fatalf("forgotten password without a mail server got %d %s", status, code)
	}
	email := newID() + "@example.test"
	link, err := service.Bootstrap(t.Context(), "No mail server", email)
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := verifyInvitation(t, server, link, "Workspace owner", "")
	var workspaces []struct{ ID string }
	invoke(t, server, owner, "GET", "/workspaces", nil, 200, &workspaces)
	var invitation struct {
		Link string `json:"invitation_link"`
		Sent bool   `json:"email_sent"`
	}
	invite := map[string]any{"email": newID() + "@example.test"}
	invoke(t, server, owner, "POST", "/workspaces/"+workspaces[0].ID+"/invites", invite, 201, &invitation)
	if tokenFrom(invitation.Link) == "" || invitation.Sent {
		t.Fatalf("invitation without a mail server = %+v", invitation)
	}

	// With a mail server, links only travel by email.
	service.config.SMTPAddress = "127.0.0.1:1"
	service.config.MailFrom = "planee@example.test"
	if link, err := service.Bootstrap(t.Context(), "Mail server", email); err == nil || link != "" {
		t.Fatal("a failed invitation email must report an error without the link")
	}
	invite["email"], invitation.Link = newID()+"@example.test", ""
	invoke(t, server, owner, "POST", "/workspaces/"+workspaces[0].ID+"/invites", invite, 201, &invitation)
	if invitation.Link != "" {
		t.Fatal("the invitation link must not be returned when a mail server is configured")
	}

	link, err = service.PasswordResetLink(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	form := map[string]string{"token": tokenFrom(link), "password": "a replacement passphrase for the owner"}
	if status, code := post("198.51.100.77", "reset-password", form); status >= 300 {
		t.Fatalf("reset link got %d %s", status, code)
	}
	if status, _ := post("198.51.100.77", "reset-password", form); status != 410 {
		t.Fatalf("used reset link got %d, want 410", status)
	}
	if _, err := service.PasswordResetLink(t.Context(), "missing@example.test"); err == nil {
		t.Fatal("an unknown account must not get a reset link")
	}
}
