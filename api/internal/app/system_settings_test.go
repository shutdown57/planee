package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
)

var testSettingsKey = bytes.Repeat([]byte{7}, 32)

// clearTestSettings also runs as a cleanup, when the test's own context has ended. It leaves nothing behind for the other tests, which share the database.
func clearTestSettings(t *testing.T, service *App) {
	t.Helper()
	if _, err := service.pool.Exec(context.Background(), `UPDATE system_settings SET public_address = '', sso_enabled = false, sso_issuer = '',
		sso_client_id = '', sso_client_secret = '', trusted_proxies = '{}', version = version + 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.loadSettings(context.Background(), true); err != nil {
		t.Fatal(err)
	}
}

func keepTestSettingsClean(t *testing.T, service *App) {
	t.Helper()
	clearTestSettings(t, service)
	t.Cleanup(func() { clearTestSettings(t, service) })
}

func setTestSSO(t *testing.T, service *App, issuer string) {
	t.Helper()
	keepTestSettingsClean(t, service)
	encrypted, err := service.encryptSecret("test client secret", issuer, "planee")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.q.SaveSSO(t.Context(), db.SaveSSOParams{SsoIssuer: issuer, SsoClientID: "planee", SsoClientSecret: encrypted}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.loadSettings(t.Context(), true); err != nil {
		t.Fatal(err)
	}
}

type settingsReply struct {
	Version       int32
	PublicAddress string   `json:"public_address"`
	Recent        bool     `json:"recent_sign_in"`
	Proxies       []string `json:"trusted_proxies"`
	SSO           struct {
		Enabled     bool
		Issuer      string
		SecretSaved bool   `json:"secret_saved"`
		KeyAvail    bool   `json:"key_available"`
		RedirectURL string `json:"redirect_url"`
		Connected   int
	} `json:"sso"`
}

func TestSystemSettings(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	const clientSecret = "test client secret"
	var logs bytes.Buffer
	usualLog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(usualLog) })

	provider := newTestProvider(t)
	config := Config{DatabaseURL: databaseURL, Origin: "http://planee.test", SettingsKey: testSettingsKey}
	service, err := Open(t.Context(), config, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	keepTestSettingsClean(t, service)
	server := service.HTTP()

	email := newID() + "@example.test"
	link, err := service.Bootstrap(t.Context(), "Settings", email)
	if err != nil {
		t.Fatal(err)
	}
	cookie, admin := verifyInvitation(t, server, link, "Settings admin", "")
	const path = "/admin/system-settings"
	var seen []byte // Everything the API returned.
	call := func(method, path string, body any, status int, code string) settingsReply {
		t.Helper()
		result, err := request(server, cookie, method, path, body)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Body.Close()
		data, err := io.ReadAll(result.Body)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, data...)
		var problem struct{ Code string }
		var reply settingsReply
		_ = json.Unmarshal(data, &problem)
		if result.StatusCode != status || problem.Code != code {
			t.Fatalf("%s %s got %d %s, want %d %s: %s", method, path, result.StatusCode, problem.Code, status, code, data)
		}
		_ = json.Unmarshal(data, &reply)
		return reply
	}

	// Workspace owners who are not Platform Admins have no access.
	call("GET", path, nil, 403, "forbidden")
	for _, name := range []string{"/address", "/sso", "/proxies"} {
		call("PUT", path+name, map[string]any{}, 403, "forbidden")
		invoke(t, server, "", "PUT", path+name, map[string]any{}, 401, nil)
	}
	if _, err := service.SetPlatformAdmin(t.Context(), email, true); err != nil {
		t.Fatal(err)
	}
	now := call("GET", path, nil, 200, "")
	if !now.Recent || now.PublicAddress != "" || now.SSO.Enabled || now.SSO.SecretSaved || !now.SSO.KeyAvail {
		t.Fatalf("unexpected first settings %+v", now)
	}

	// Public address.
	for _, address := range []string{"planee.example.com", "http://planee.example.com", "https://planee.example.com/", "https://planee.example.com/x",
		"https://Planee.example.com", "https://planee.example.com:443", "https://planee.example.com:", "https://a@planee.example.com", "https://planee.example.com?",
		"https://192.0.2.1", "https://a.b.c.d.e.example.com", "https://localhost", "https://*.example.com", "https://planee.example.com\n.evil.test", "javascript:alert(1)"} {
		call("PUT", path+"/address", map[string]any{"version": now.Version, "address": address}, 422, "invalidAddress")
	}
	stale := now.Version
	now = call("PUT", path+"/address", map[string]any{"version": now.Version, "address": " https://planee.example.com "}, 200, "")
	if now.PublicAddress != "https://planee.example.com" || now.SSO.RedirectURL != "https://planee.example.com/auth/callback" {
		t.Fatalf("unexpected address %+v", now)
	}
	call("PUT", path+"/address", map[string]any{"version": stale, "address": ""}, 409, "settingsChanged")
	reset, err := service.PasswordResetLink(t.Context(), email)
	if err != nil || !strings.HasPrefix(reset, "https://planee.example.com/reset#") {
		t.Fatalf("reset link does not use the public address: %v", err)
	}
	guard := func(origin string, status int) {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), "POST", "http://planee.test/api/v1/auth/invite", strings.NewReader(`{"token":"unknown"}`))
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		result, err := server.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		result.Body.Close()
		if result.StatusCode != status {
			t.Fatalf("origin %q got %d, want %d", origin, result.StatusCode, status)
		}
	}
	guard("https://planee.example.com", 410)
	guard("http://planee.test", 410) // The installation address always works.
	guard("https://evil.test", 403)
	guard("", 403)
	for domain, status := range map[string]int{"planee.example.com": 200, "evil.test": 404, "": 404, "planee.test": 404} {
		req := httptest.NewRequestWithContext(t.Context(), "GET", "http://api:8080/tls-allowed?domain="+domain, nil)
		result, err := server.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		result.Body.Close()
		if result.StatusCode != status {
			t.Fatalf("certificate for %q got %d", domain, result.StatusCode)
		}
	}
	now = call("PUT", path+"/address", map[string]any{"version": now.Version, "address": "http://planee.test"}, 200, "")
	if now.PublicAddress != "" {
		t.Fatal("the installation address must not be stored as a public address")
	}
	guard("https://planee.example.com", 403)

	// Trusted proxies.
	for _, bad := range []string{"nginx", "0.0.0.0/0", "10.0.0.0/7", "::/0", "192.0.2.1/33", "::ffff:192.0.2.1/120", "fe80::1%eth0"} {
		call("PUT", path+"/proxies", map[string]any{"version": now.Version, "proxies": []string{bad}}, 422, "invalidProxies")
	}
	call("PUT", path+"/proxies", map[string]any{"version": now.Version, "proxies": strings.Split(strings.Repeat("192.0.2.1,", 21), ",")}, 422, "invalidProxies")
	now = call("PUT", path+"/proxies", map[string]any{"version": now.Version, "proxies": []string{" 192.168.1.43 ", "", "10.1.2.3/8", "2001:db8::1"}}, 200, "")
	if strings.Join(now.Proxies, " ") != "192.168.1.43/32 10.0.0.0/8 2001:db8::1/128" {
		t.Fatalf("proxies = %v", now.Proxies)
	}

	// Company sign-in. Wrong details are refused and nothing is saved.
	sso := func(changes map[string]any) map[string]any {
		body := map[string]any{"version": now.Version, "enabled": true, "issuer": provider.URL, "client_id": "planee", "client_secret": clientSecret}
		for key, value := range changes {
			body[key] = value
		}
		return body
	}
	redirecting := httptest.NewTLSServer(http.RedirectHandler(provider.URL+"/.well-known/openid-configuration", 302))
	defer redirecting.Close()
	for _, test := range []struct {
		change map[string]any
		code   string
	}{
		{map[string]any{"issuer": ""}, "invalidIssuer"},
		{map[string]any{"issuer": "http://sso.example.com"}, "invalidIssuer"},
		{map[string]any{"issuer": "file:///etc/passwd"}, "invalidIssuer"},
		{map[string]any{"client_id": " "}, "invalidClientID"},
		{map[string]any{"client_secret": ""}, "secretRequired"},
		{map[string]any{"issuer": "https://127.0.0.1:1"}, "ssoCheckFailed"},
		{map[string]any{"issuer": redirecting.URL}, "ssoCheckFailed"},
		{map[string]any{"client_secret": "wrong"}, "ssoClientRefused"},
		{map[string]any{"client_id": "another"}, "ssoClientRefused"},
	} {
		call("PUT", path+"/sso", sso(test.change), 422, test.code)
	}
	if after := call("GET", path, nil, 200, ""); after.Version != now.Version || after.SSO.Enabled {
		t.Fatalf("a failed check changed the settings: %+v", after)
	}
	now = call("PUT", path+"/sso", sso(map[string]any{"issuer": provider.URL + "/"}), 200, "")
	if !now.SSO.Enabled || !now.SSO.SecretSaved || now.SSO.Issuer != provider.URL {
		t.Fatalf("unexpected company sign-in %+v", now)
	}
	var row db.SystemSetting
	if row, err = service.q.SystemSettings(t.Context()); err != nil || bytes.Contains(row.SsoClientSecret, []byte(clientSecret)) {
		t.Fatalf("the secret is not encrypted: %v", err)
	}
	// The saved secret stays usable, but never for another provider or client.
	now = call("PUT", path+"/sso", sso(map[string]any{"client_secret": ""}), 200, "")
	call("PUT", path+"/sso", sso(map[string]any{"client_secret": "", "issuer": "https://evil.test"}), 422, "secretRequired")
	call("PUT", path+"/sso", sso(map[string]any{"client_secret": "", "client_id": "another"}), 422, "secretRequired")
	if _, err := service.decryptSecret(row.SsoClientSecret, "https://evil.test", "planee"); err == nil {
		t.Fatal("the secret can be used for another provider")
	}

	// Another key, or none, turns company sign-in off without stopping Planee.
	for _, key := range [][]byte{nil, bytes.Repeat([]byte{8}, 32)} {
		other := config
		other.SettingsKey = key
		instance, err := Open(t.Context(), other, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(instance.Close)
		var status struct{ Enabled bool }
		invoke(t, instance.HTTP(), "", "GET", "/auth/sso", nil, 200, &status)
		var reply settingsReply
		invoke(t, instance.HTTP(), cookie, "GET", path, nil, 200, &reply)
		if status.Enabled || reply.SSO.SecretSaved || !reply.SSO.Enabled || reply.SSO.KeyAvail != (key != nil) {
			t.Fatalf("key %v: enabled=%v settings=%+v", key != nil, status.Enabled, reply)
		}
		if key == nil {
			invoke(t, instance.HTTP(), cookie, "PUT", path+"/sso", sso(nil), 409, nil)
		}
	}

	// Company sign-in starts at the public address. A silent check never leaves an address that works.
	browser := &ssoBrowser{t: t, server: server, provider: provider, cookies: map[string]string{}}
	sub := newID()
	provider.claims = map[string]any{"sub": sub, "sid": newID(), "email": newID() + "@example.test", "name": "Company person"}
	if got := browser.signIn("/auth/sso/login", "/"); got != "/" {
		t.Fatalf("sign-in with saved settings went to %q", got)
	}
	now = call("PUT", path+"/address", map[string]any{"version": now.Version, "address": "https://planee.example.com"}, 200, "")
	for _, test := range []struct {
		silent bool
		want   string
	}{{false, "https://planee.example.com/login?company=1&next=%2Finbox"}, {true, "/login?local=1&next=%2Finbox"}} {
		var reply struct{ URL string }
		invoke(t, server, "", "POST", "/auth/sso/login", map[string]any{"next": "/inbox", "silent": test.silent}, 200, &reply)
		if reply.URL != test.want {
			t.Fatalf("silent=%v opens %q, want %q", test.silent, reply.URL, test.want)
		}
	}
	now = call("PUT", path+"/address", map[string]any{"version": now.Version, "address": ""}, 200, "")

	// A sign-in that started before the provider changed is worthless afterwards, and so is every connection.
	state := browser.start("/auth/sso/login", "/")
	second := newTestProvider(t)
	invoke(t, server, browser.header(), "GET", "/auth/me", nil, 200, nil)
	now = call("GET", path, nil, 200, "")
	if now.SSO.Connected == 0 {
		t.Fatal("the connected account is not counted")
	}
	// Both test servers use the same certificate, so either transport reaches them.
	now = call("PUT", path+"/sso", sso(map[string]any{"issuer": second.URL}), 200, "")
	if now.SSO.Connected != 0 {
		t.Fatal("company accounts of the old provider are still connected")
	}
	invoke(t, server, browser.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, cookie, "GET", "/auth/me", nil, 200, nil)
	if got := browser.callback("code=good&state=" + state); got != "/login?sso=ssoExpired" {
		t.Fatalf("an old sign-in went to %q", got)
	}
	browser.provider = second
	second.claims = map[string]any{"sub": sub, "sid": newID(), "email": newID() + "@example.test"}
	if got := browser.signIn("/auth/sso/login", "/"); got != "/" {
		t.Fatalf("the new provider went to %q", got)
	}

	// Turning it off ends company sessions, but not for an admin who could not come back.
	if _, err := service.pool.Exec(t.Context(), "UPDATE users SET password_hash = '' WHERE id = $1", admin.ID); err != nil {
		t.Fatal(err)
	}
	call("PUT", path+"/sso", map[string]any{"version": now.Version, "enabled": false}, 409, "adminNeedsPassword")
	if _, err := service.pool.Exec(t.Context(), "UPDATE users SET password_hash = 'x' WHERE id = $1", admin.ID); err != nil {
		t.Fatal(err)
	}
	now = call("PUT", path+"/sso", map[string]any{"version": now.Version, "enabled": false}, 200, "")
	invoke(t, server, browser.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, "", "POST", "/auth/sso/login", map[string]string{}, 404, nil)
	if now.SSO.Enabled || !now.SSO.SecretSaved || now.SSO.Connected != 1 {
		t.Fatalf("unexpected settings after turning off %+v", now)
	}

	// The host command helps when saved settings keep people out.
	now = call("PUT", path+"/sso", sso(map[string]any{"issuer": second.URL, "client_secret": ""}), 200, "")
	call("PUT", path+"/address", map[string]any{"version": now.Version, "address": "https://planee.example.com"}, 200, "")
	if err := service.ResetSettings(t.Context()); err != nil {
		t.Fatal(err)
	}
	now = call("GET", path, nil, 200, "")
	if now.PublicAddress != "" || len(now.Proxies) != 0 || now.SSO.Enabled {
		t.Fatalf("unexpected settings after a reset %+v", now)
	}

	// Saving needs a recent sign-in, and refuses before it contacts any server.
	if _, err := service.pool.Exec(t.Context(), "UPDATE sessions SET expires_at = expires_at - interval '16 minutes' WHERE user_id = $1", admin.ID); err != nil {
		t.Fatal(err)
	}
	if now = call("GET", path, nil, 200, ""); now.Recent {
		t.Fatal("an old sign-in counts as recent")
	}
	call("PUT", path+"/address", map[string]any{"version": now.Version, "address": ""}, 403, "signInAgain")
	call("PUT", path+"/proxies", map[string]any{"version": now.Version, "proxies": []string{}}, 403, "signInAgain")
	call("PUT", path+"/sso", sso(map[string]any{"issuer": "https://127.0.0.1:1"}), 403, "signInAgain")
	call("PUT", path+"/sso", map[string]any{"version": now.Version, "enabled": false}, 403, "signInAgain")

	// The history says who changed what, and the secret is nowhere.
	var events []db.PlatformAdminEventsRow
	invoke(t, server, cookie, "GET", "/admin/audit", nil, 200, &events)
	actions := map[string]bool{}
	for _, event := range events {
		actions[event.Action] = true
		if strings.Contains(event.Subject, clientSecret) {
			t.Fatal("the secret is in the history")
		}
	}
	for _, action := range []string{"public_address", "sso_on", "sso_off", "trusted_proxies", "settings_reset"} {
		if !actions[action] {
			t.Fatalf("%s is not in the history", action)
		}
	}
	if bytes.Contains(seen, []byte(clientSecret)) || strings.Contains(logs.String(), clientSecret) {
		t.Fatal("the secret was returned or logged")
	}
}

func TestVisitorAddress(t *testing.T) {
	service, _, _ := throttleServer(t)
	keepTestSettingsClean(t, service)
	if err := service.q.SaveTrustedProxies(t.Context(), []string{"192.168.1.43/32", "2001:db8:5::/64"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.loadSettings(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	app := fiber.New(fiber.Config{TrustProxy: true, TrustProxyConfig: fiber.TrustProxyConfig{Proxies: []string{"0.0.0.0"}}})
	app.Get("/", func(c fiber.Ctx) error { return c.SendString(service.visitorAddress(c).String()) })
	for forwarded, want := range map[string]string{
		"198.51.100.7":                              "198.51.100.7",
		"6.6.6.6, 198.51.100.7":                     "198.51.100.7", // Made up by the visitor.
		"198.51.100.7, 192.168.1.43":                "198.51.100.7", // Through the trusted proxy.
		"6.6.6.6, 198.51.100.7, 192.168.1.43":       "198.51.100.7",
		"192.168.1.43, 198.51.100.7":                "198.51.100.7",
		"6.6.6.6, 192.168.1.44":                     "192.168.1.44", // Not a trusted proxy.
		"198.51.100.7, 2001:db8:5::9, 192.168.1.43": "198.51.100.7",
		"junk, 192.168.1.43":                        "192.168.1.43",
		"::ffff:198.51.100.7, 192.168.1.43":         "198.51.100.7",
		"192.168.1.43":                              "192.168.1.43",
		"":                                          "0.0.0.0",
	} {
		req := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
		req.Header.Set("X-Forwarded-For", forwarded)
		result, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(result.Body)
		result.Body.Close()
		if string(got) != want {
			t.Errorf("%q gives %s, want %s", forwarded, got, want)
		}
	}
}

func TestSettingsKey(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("PUBLIC_ORIGIN", "https://planee.example.com")
	for value, valid := range map[string]bool{strings.Repeat("ab", 32): true, strings.Repeat("ab", 16): false, "": false, strings.Repeat("zz", 32): false} {
		t.Setenv("SETTINGS_KEY", value)
		config, err := ConfigFromEnv()
		if err != nil || (config.SettingsKey != nil) != valid {
			t.Fatalf("key %q: %v", value, err)
		}
	}
}
