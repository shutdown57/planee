package app

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/gofiber/fiber/v3"
)

// testProvider is a small OpenID provider that checks what a strict one would check.
type testProvider struct {
	*httptest.Server
	t         *testing.T
	key       *rsa.PrivateKey
	claims    map[string]any // The next ID token, on top of valid defaults.
	challenge string
	nonce     string
}

func newTestProvider(t *testing.T) *testProvider {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &testProvider{t: t, key: key}
	routes := http.NewServeMux()
	reply := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(value)
	}
	routes.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "end_session_endpoint": p.URL + "/end_session",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	routes.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: key.Public(), KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
	})
	routes.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, password, _ := r.BasicAuth()
		password, _ = url.QueryUnescape(password) // RFC 6749 section 2.3.1
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		// Like the company's provider, it looks at the code before the client.
		if r.FormValue("grant_type") == "authorization_code" && (r.FormValue("code") != "good" ||
			r.FormValue("redirect_uri") != "http://planee.test/auth/callback" ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != p.challenge) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(400)
			reply(w, map[string]string{"error": "invalid_grant"})
			return
		}
		if id != "planee" || password != "test client secret" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			reply(w, map[string]string{"error": "invalid_client"})
			return
		}
		if r.FormValue("grant_type") != "authorization_code" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(400)
			reply(w, map[string]string{"error": "unauthorized_client"})
			return
		}
		reply(w, map[string]any{"access_token": "unused", "token_type": "Bearer", "id_token": p.sign(p.idClaims())})
	})
	p.Server = httptest.NewTLSServer(routes)
	usual := http.DefaultTransport
	http.DefaultTransport = p.Client().Transport // Planee trusts the test certificate.
	t.Cleanup(func() { http.DefaultTransport = usual; p.Close() })
	return p
}

func (p *testProvider) idClaims() map[string]any {
	claims := map[string]any{"iss": p.URL, "aud": "planee", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "nonce": p.nonce}
	maps.Copy(claims, p.claims)
	return claims
}

func (p *testProvider) logoutClaims(sid, sub string) map[string]any {
	return map[string]any{
		"iss": p.URL, "aud": "planee", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "jti": newID(),
		"sid": sid, "sub": sub, "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	}
}

func (p *testProvider) sign(claims map[string]any) string { return signToken(p.t, p.key, claims) }

func signToken(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	token, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

type ssoBrowser struct {
	t        *testing.T
	server   *fiber.App
	provider *testProvider
	cookies  map[string]string
}

func (b *ssoBrowser) header() string {
	var pairs []string
	for name, value := range b.cookies {
		pairs = append(pairs, name+"="+value)
	}
	return strings.Join(pairs, "; ")
}

func (b *ssoBrowser) keep(result *http.Response) {
	b.t.Helper()
	for _, cookie := range result.Cookies() {
		if !strings.HasPrefix(cookie.Name, "__Host-") || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" ||
			cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode {
			b.t.Fatalf("unsafe cookie: %s", cookie.Name)
		}
		b.cookies[cookie.Name] = cookie.Value
	}
}

// start asks Planee for the provider address and returns the state in it.
func (b *ssoBrowser) start(path, next string) string {
	b.t.Helper()
	return b.open(path, map[string]any{"next": next}).Get("state")
}

func (b *ssoBrowser) open(path string, form map[string]any) url.Values {
	b.t.Helper()
	var reply struct{ URL string }
	b.keep(invoke(b.t, b.server, b.header(), "POST", path, form, 200, &reply))
	target, err := url.Parse(reply.URL)
	if err != nil || !strings.HasPrefix(reply.URL, b.provider.URL+"/authorize?") {
		b.t.Fatalf("unexpected provider address %q", reply.URL)
	}
	query := target.Query()
	if query.Get("code_challenge_method") != "S256" || query.Get("response_type") != "code" ||
		query.Get("scope") != "openid profile email" || query.Get("client_id") != "planee" {
		b.t.Fatalf("unexpected authorization request %v", query)
	}
	b.provider.challenge, b.provider.nonce = query.Get("code_challenge"), query.Get("nonce")
	return query
}

func (b *ssoBrowser) callback(query string) string {
	b.t.Helper()
	req := httptest.NewRequestWithContext(b.t.Context(), "GET", "http://planee.test/auth/callback?"+query, nil)
	req.Header.Set("Cookie", b.header())
	result, err := b.server.Test(req)
	if err != nil {
		b.t.Fatal(err)
	}
	defer result.Body.Close()
	if result.StatusCode != 303 || result.Header.Get("Cache-Control") != "no-store" {
		b.t.Fatalf("callback got %d", result.StatusCode)
	}
	b.keep(result)
	return result.Header.Get("Location")
}

func (b *ssoBrowser) signIn(path, next string) string {
	b.t.Helper()
	return b.callback("code=good&state=" + b.start(path, next))
}

type ssoUserReply struct {
	ID, Name, Email string
	SSOConnected    bool `json:"sso_connected"`
}

func TestCompanySignIn(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	provider := newTestProvider(t)
	service, err := Open(t.Context(), Config{
		DatabaseURL: databaseURL, Origin: "http://planee.test",
		SettingsKey: testSettingsKey,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	setTestSSO(t, service, provider.URL)
	server := service.HTTP()
	browser := func() *ssoBrowser {
		return &ssoBrowser{t: t, server: server, provider: provider, cookies: map[string]string{}}
	}
	const login, connect = "/auth/sso/login", "/auth/sso/connect"
	person := func() (string, string, string) { return newID(), newID(), newID() + "@example.test" }
	want := func(got, want string) {
		t.Helper()
		if got != want {
			t.Fatalf("redirected to %q, want %q", got, want)
		}
	}
	backchannel := func(token string) int {
		t.Helper()
		// Like the provider's server: a form without a cookie or an Origin.
		req := httptest.NewRequestWithContext(t.Context(), "POST", "http://planee.test/auth/backchannel-logout",
			strings.NewReader(url.Values{"logout_token": {token}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		result, err := server.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer result.Body.Close()
		if result.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("the logout response can be cached")
		}
		return result.StatusCode
	}

	// A person the provider lets in gets an account, and returns to where they were going.
	sub, sid, email := person()
	provider.claims = map[string]any{"sub": sub, "sid": sid, "email": strings.ToUpper(email), "name": "کاربر شرکت"}
	first := browser()
	want(first.signIn(login, "/my-tasks?view=all"), "/my-tasks?view=all")
	var me ssoUserReply
	invoke(t, server, first.header(), "GET", "/auth/me", nil, 200, &me)
	if me.Email != email || me.Name != "کاربر شرکت" || !me.SSOConnected {
		t.Fatalf("unexpected account %+v", me)
	}
	invoke(t, server, first.header(), "POST", "/workspaces", map[string]string{"name": "Company workspace"}, 201, nil)

	// The permanent ID decides, not the email address.
	provider.claims = map[string]any{"sub": sub, "sid": newID(), "email": "changed-" + email}
	second := browser()
	want(second.signIn(login, "//evil.test"), "/")
	var again ssoUserReply
	invoke(t, server, second.header(), "GET", "/auth/me", nil, 200, &again)
	if again.ID != me.ID || again.Email != email {
		t.Fatalf("signed in as %+v, want %+v", again, me)
	}

	// A forgotten password cannot turn a company-only account into a password account.
	invoke(t, server, "", "POST", "/auth/login", map[string]string{"email": email, "password": ""}, 401, nil)
	mailing := service.config
	mailing.SMTPAddress, mailing.MailFrom = "127.0.0.1:1", "planee@example.test"
	mailer, err := Open(t.Context(), mailing, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mailer.Close)
	invoke(t, mailer.HTTP(), "", "POST", "/auth/forgot-password", map[string]string{"email": email}, 204, nil)
	var resets int
	if err := service.pool.QueryRow(t.Context(), "SELECT count(*) FROM password_resets WHERE user_id = $1", me.ID).Scan(&resets); err != nil || resets != 0 {
		t.Fatalf("resets = %d, %v", resets, err)
	}

	// Invalid provider answers never sign anyone in.
	for name, claims := range map[string]map[string]any{
		"nonce":    {"nonce": "another"},
		"audience": {"aud": "another-service"},
		"issuer":   {"iss": "https://evil.test"},
		"expired":  {"exp": time.Now().Add(-time.Hour).Unix()},
		"no sid":   {"sid": ""},
		"no sub":   {"sub": ""},
	} {
		provider.claims = map[string]any{"sub": sub, "sid": newID(), "email": email}
		maps.Copy(provider.claims, claims)
		visitor := browser()
		if got := visitor.signIn(login, "/"); got != "/login?sso=ssoFailed" {
			t.Fatalf("%s: redirected to %q", name, got)
		}
		invoke(t, server, visitor.header(), "GET", "/auth/me", nil, 401, nil)
	}
	provider.claims = map[string]any{"sub": sub, "sid": newID(), "email": email}
	visitor := browser()
	want(visitor.callback("code=bad&state="+visitor.start(login, "/inbox")), "/login?next=%2Finbox&sso=ssoFailed")
	want(visitor.callback("error=access_denied&state="+visitor.start(login, "/")), "/login?sso=ssoDenied")
	silent := visitor.open(login, map[string]any{"next": "/inbox", "silent": true})
	if silent.Get("prompt") != "none" {
		t.Fatal("a silent check would show the provider's sign-in page")
	}
	want(visitor.callback("error=login_required&state="+silent.Get("state")), "/login?local=1&next=%2Finbox")
	want(visitor.callback("code=good&state="+visitor.open(login, map[string]any{"next": "/inbox", "silent": true}).Get("state")), "/inbox")
	want(visitor.callback("code=good&state=forged"), "/login?sso=ssoExpired")
	// A state works once, and only in the browser that started.
	state := visitor.start(login, "/")
	want(browser().callback("code=good&state="+state), "/login?sso=ssoExpired")
	want(visitor.callback("code=good&state="+state), "/")
	want(visitor.callback("code=good&state="+state), "/login?sso=ssoExpired")
	// Two tabs can sign in at the same time.
	tabs := browser()
	older := tabs.start(login, "/inbox")
	nonce, challenge := provider.nonce, provider.challenge
	tabs.start(login, "/")
	provider.nonce, provider.challenge = nonce, challenge
	want(tabs.callback("code=good&state="+older), "/inbox")
	provider.claims = map[string]any{"sub": newID(), "sid": newID()}
	want(browser().signIn(login, "/"), "/login?sso=ssoNoEmail")
	// Another site cannot start a sign-in or connect an account.
	foreign := httptest.NewRequestWithContext(t.Context(), "POST", "http://planee.test/api/v1"+login, strings.NewReader("{}"))
	foreign.Header.Set("Origin", "https://evil.test")
	foreign.Header.Set("Content-Type", "application/json")
	blocked, err := server.Test(foreign)
	if err != nil || blocked.StatusCode != 403 {
		t.Fatalf("foreign origin got %v, %v", blocked, err)
	}
	blocked.Body.Close()
	invoke(t, server, "", "POST", connect, map[string]string{}, 401, nil)

	// An existing account is never taken over by email. Signing in to it once connects it.
	ownerSub, ownerSID, ownerEmail := person()
	link, err := service.Bootstrap(t.Context(), "Password workspace", ownerEmail)
	if err != nil {
		t.Fatal(err)
	}
	cookie, owner := verifyInvitation(t, server, link, "Password owner", "")
	provider.claims = map[string]any{"sub": ownerSub, "sid": ownerSID, "email": ownerEmail}
	want(browser().signIn(login, "/inbox"), "/login?next=%2Finbox&sso=ssoConnect")
	ownerBrowser := browser()
	name, value, _ := strings.Cut(cookie, "=")
	ownerBrowser.cookies[name] = value
	// The connection fails if the browser signed out in between.
	state = ownerBrowser.start(connect, "/settings")
	delete(ownerBrowser.cookies, name)
	want(ownerBrowser.callback("code=good&state="+state), "/settings?sso=ssoExpired")
	// Or if someone else signed in there.
	ownerBrowser.cookies[name] = value
	state = ownerBrowser.start(connect, "/settings")
	ownerBrowser.cookies[name] = first.cookies[name]
	want(ownerBrowser.callback("code=good&state="+state), "/settings?sso=ssoExpired")
	ownerBrowser.cookies[name] = value
	want(ownerBrowser.signIn(connect, "/settings"), "/settings")
	invoke(t, server, cookie, "GET", "/auth/me", nil, 401, nil) // The session was replaced.
	ownerAgain := browser()
	want(ownerAgain.signIn(login, "/"), "/")
	var connected ssoUserReply
	invoke(t, server, ownerAgain.header(), "GET", "/auth/me", nil, 200, &connected)
	if connected.ID != owner.ID || !connected.SSOConnected {
		t.Fatalf("connected to %+v, want %s", connected, owner.ID)
	}
	// The password still works, for days when the provider is down.
	password := map[string]string{"email": ownerEmail, "password": "temporary passphrase for integration"}
	local := invoke(t, server, "", "POST", "/auth/login", password, 200, nil).Cookies()[0]

	// Accepting an invitation keeps the company session, so signing out there still ends it.
	var workspaces []struct{ ID string }
	invoke(t, server, first.header(), "GET", "/workspaces", nil, 200, &workspaces)
	var invitation struct {
		Link string `json:"invitation_link"`
	}
	invoke(t, server, first.header(), "POST", "/workspaces/"+workspaces[0].ID+"/invites", map[string]string{"email": ownerEmail, "role": "member"}, 201, &invitation)
	ownerBrowser.keep(invoke(t, server, ownerBrowser.header(), "POST", "/auth/accept-invite", map[string]string{"token": tokenFrom(invitation.Link)}, 200, nil))
	invoke(t, server, ownerBrowser.header(), "GET", "/auth/me", nil, 200, nil)

	// Back-channel logout: refused unless every check passes, then it ends exactly the named session.
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	refused := map[string]string{"empty": "", "garbage": "a.b.c", "signature": signToken(t, otherKey, provider.logoutClaims(ownerSID, ownerSub))}
	for name, change := range map[string]map[string]any{
		"nonce":    {"nonce": "x"},
		"audience": {"aud": "another-service"},
		"issuer":   {"iss": "https://evil.test"},
		"expired":  {"exp": time.Now().Add(-time.Minute).Unix()},
		"old":      {"iat": time.Now().Add(-time.Hour).Unix()},
		"event":    {"events": map[string]any{}},
		"subject":  {"sid": "", "sub": ""},
		"jti":      {"jti": ""},
	} {
		claims := provider.logoutClaims(ownerSID, ownerSub)
		maps.Copy(claims, change)
		refused[name] = provider.sign(claims)
	}
	for name, token := range refused {
		if status := backchannel(token); status != 400 {
			t.Fatalf("logout token with bad %s got %d", name, status)
		}
	}
	invoke(t, server, ownerBrowser.header(), "GET", "/auth/me", nil, 200, nil)
	token := provider.sign(provider.logoutClaims(ownerSID, ownerSub))
	if status := backchannel(token); status != 200 {
		t.Fatalf("logout got %d", status)
	}
	if status := backchannel(token); status != 400 {
		t.Fatalf("replayed logout got %d", status)
	}
	invoke(t, server, ownerBrowser.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, ownerAgain.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, first.header(), "GET", "/auth/me", nil, 200, nil)
	invoke(t, server, local.Name+"="+local.Value, "GET", "/auth/me", nil, 200, nil)
	// Without a session ID, every session of that person ends.
	if status := backchannel(provider.sign(provider.logoutClaims("", sub))); status != 200 {
		t.Fatalf("logout by person got %d", status)
	}
	invoke(t, server, first.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, second.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, local.Name+"="+local.Value, "GET", "/auth/me", nil, 200, nil)

	// Signing out of Planee also signs out of the provider. A password session has nothing to end there.
	provider.claims = map[string]any{"sub": ownerSub, "sid": newID(), "email": ownerEmail}
	want(first.signIn(login, "/"), "/")
	var signedOut struct{ URL string }
	invoke(t, server, first.header(), "POST", "/auth/logout", nil, 200, &signedOut)
	target, err := url.Parse(signedOut.URL)
	if err != nil || !strings.HasPrefix(signedOut.URL, provider.URL+"/end_session?") || target.Query().Get("id_token_hint") == "" ||
		target.Query().Get("post_logout_redirect_uri") != "http://planee.test/" {
		t.Fatalf("unexpected sign-out address %q", signedOut.URL)
	}
	invoke(t, server, first.header(), "GET", "/auth/me", nil, 401, nil)
	invoke(t, server, local.Name+"="+local.Value, "POST", "/auth/logout", nil, 204, nil)

	// A company account that opened a second Planee account by mistake can be moved to the right one.
	provider.claims = map[string]any{"sub": sub, "sid": newID(), "email": email}
	stray := browser()
	want(stray.signIn(login, "/"), "/")
	local = invoke(t, server, "", "POST", "/auth/login", password, 200, nil).Cookies()[0]
	mover := browser()
	mover.cookies[local.Name] = local.Value
	want(mover.signIn(connect, "/settings"), "/settings")
	invoke(t, server, stray.header(), "GET", "/auth/me", nil, 401, nil)
	want(stray.signIn(login, "/"), "/")
	invoke(t, server, stray.header(), "GET", "/auth/me", nil, 200, &connected)
	if connected.ID != owner.ID {
		t.Fatalf("moved to %s, want %s", connected.ID, owner.ID)
	}

	// Suspended people stay out.
	if _, err := service.q.SuspendUser(t.Context(), owner.ID); err != nil {
		t.Fatal(err)
	}
	want(browser().signIn(login, "/"), "/login?sso=accountSuspended")
}

func TestCompanySignInUnavailable(t *testing.T) {
	databaseURL := os.Getenv("PLANEE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set PLANEE_TEST_DATABASE_URL to a migrated disposable database")
	}
	for _, test := range []struct {
		issuer  string
		enabled bool
		status  int
	}{{"", false, 404}, {"http://127.0.0.1:1", true, 503}} {
		service, err := Open(t.Context(), Config{DatabaseURL: databaseURL, Origin: "http://planee.test", SettingsKey: testSettingsKey}, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(service.Close)
		if test.enabled {
			setTestSSO(t, service, test.issuer)
		}
		server := service.HTTP()
		var status struct{ Enabled bool }
		invoke(t, server, "", "GET", "/auth/sso", nil, 200, &status)
		if status.Enabled != test.enabled {
			t.Fatalf("enabled = %v with issuer %q", status.Enabled, test.issuer)
		}
		invoke(t, server, "", "POST", "/auth/sso/login", map[string]string{}, test.status, nil)
	}
}

func TestLocalPath(t *testing.T) {
	for next, want := range map[string]string{
		"/": "/", "/w/1/projects/2?view=people": "/w/1/projects/2?view=people", "/invite": "/invite",
		"": "/", "inbox": "/", "//evil.test": "/", "/\\evil.test": "/", "https://evil.test": "/", "javascript:alert(1)": "/",
		"/\t/evil.test": "/", "/a\r\nb": "/", "/" + strings.Repeat("a", 500): "/",
	} {
		if got := localPath(next); got != want {
			t.Errorf("localPath(%q) = %q, want %q", next, got, want)
		}
	}
}
