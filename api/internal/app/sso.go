package app

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

const (
	// The usual addresses, so a provider can fill them in from the base URL.
	ssoCallbackPath  = "/auth/callback"
	ssoLogoutPath    = "/auth/backchannel-logout"
	ssoBrowserCookie = "planee_sso"
)

type ssoProvider struct {
	version    int32 // Of the settings it was made from.
	issuer     string
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string
}

// ssoContext bounds every call to the provider. Back-channel logout has to answer within 5 seconds.
func ssoContext(ctx context.Context) context.Context {
	return oidc.ClientContext(ctx, &http.Client{
		Timeout: 4 * time.Second,
		// The configured addresses are final. A redirect could carry the client secret elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
}

// ssoProvider reads the provider's configuration on first use, so Planee also starts while the provider is down.
func (a *App) ssoProvider(ctx context.Context) (*ssoProvider, error) {
	settings, err := a.settings(ctx)
	if err != nil {
		return nil, err
	}
	if !settings.ssoOn() {
		return nil, problem(404, "notFound", "Not found")
	}
	if loaded := a.sso.Load(); loaded != nil && loaded.version == settings.Version {
		return loaded, nil
	}
	loaded, err := a.discoverSSO(ctx, settings.SsoIssuer, settings.SsoClientID, settings.secret, settings.origin)
	if err != nil {
		slog.Warn("the SSO provider could not be reached", "error", err)
		return nil, problem(503, "ssoUnavailable", "The company sign-in service is unavailable. Try again shortly.")
	}
	loaded.version = settings.Version
	a.sso.Store(loaded)
	return loaded, nil
}

func (a *App) discoverSSO(ctx context.Context, issuer, id, value, origin string) (*ssoProvider, error) {
	provider, err := oidc.NewProvider(ssoContext(ctx), issuer)
	if err != nil {
		return nil, err
	}
	var extra struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := provider.Claims(&extra); err != nil {
		return nil, err
	}
	endpoint := provider.Endpoint()
	for _, address := range []string{endpoint.AuthURL, endpoint.TokenURL} {
		if _, ok := a.webAddress(address); !ok {
			return nil, errors.New("the provider's configuration has an unusable address")
		}
	}
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	return &ssoProvider{
		issuer: issuer,
		oauth: oauth2.Config{
			ClientID: id, ClientSecret: value, Endpoint: endpoint,
			RedirectURL: origin + ssoCallbackPath, Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
		},
		verifier:   provider.Verifier(&oidc.Config{ClientID: id}),
		endSession: extra.EndSession,
	}, nil
}

// localPath accepts only a path on this site, so signing in can never send someone to another site.
func localPath(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || len(next) > 500 ||
		strings.ContainsFunc(next, func(r rune) bool { return r == '\\' || r < 0x20 || r == 0x7f }) {
		return "/"
	}
	if target, err := url.Parse(next); err != nil || target.IsAbs() || target.Host != "" {
		return "/"
	}
	return next
}

func (a *App) ssoStatus(c fiber.Ctx) error {
	settings, err := a.settings(c.Context())
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"enabled": settings.ssoOn()})
}

// ssoStart returns the provider address to open. Behind authenticate, it connects the signed-in account.
func (a *App) ssoStart(c fiber.Ctx) error {
	var form struct {
		Next   string
		Silent bool
	}
	if err := input(c, &form); err != nil {
		return err
	}
	ctx := c.Context()
	provider, err := a.ssoProvider(ctx)
	if err != nil {
		return err
	}
	session, _ := c.Locals("session").(string)
	silent := form.Silent && session == ""
	// The provider returns people to the public address, and the cookie below belongs to the address that is open now.
	if origin := a.origin(ctx); c.Get("Origin") != origin {
		next := url.Values{"next": {localPath(form.Next)}}
		switch {
		case silent:
			// Nobody asked for it, and the public address may not work yet. Stay here.
			next.Set("local", "1")
			return c.JSON(fiber.Map{"url": "/login?" + next.Encode()})
		case session != "":
			return c.JSON(fiber.Map{"url": origin + "/settings"})
		}
		// They already asked for the company account, so that page goes straight on to the provider.
		next.Set("company", "1")
		return c.JSON(fiber.Map{"url": origin + "/login?" + next.Encode()})
	}
	// Tabs of one browser share this cookie, so parallel sign-ins do not break each other.
	browser := c.Cookies(a.cookieName(ssoBrowserCookie))
	if len(browser) != 43 {
		browser = secret()
	}
	state, nonce, verifier := secret(), secret(), oauth2.GenerateVerifier()
	err = a.tx(ctx, func(q *db.Queries) error {
		if err := q.DeleteExpiredSignIns(ctx); err != nil {
			return err
		}
		return q.CreateSSOLogin(ctx, db.CreateSSOLoginParams{
			StateHash: digest(state), BrowserHash: digest(browser), Nonce: nonce, Verifier: verifier,
			Next: localPath(form.Next), Silent: silent, SessionHash: optional(session),
		})
	})
	if err != nil {
		return err
	}
	a.putCookie(c, ssoBrowserCookie, browser, 10*60)
	options := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if silent {
		// The provider answers at once instead of showing its sign-in page.
		options = append(options, oauth2.SetAuthURLParam("prompt", "none"))
	}
	return c.JSON(fiber.Map{"url": provider.oauth.AuthCodeURL(state, options...)})
}

type ssoIdentity struct {
	Subject  string `json:"sub"`
	Name     string `json:"name"`
	Username string `json:"preferred_username"`
	Email    string `json:"email"`
	SID      string `json:"sid"`
	raw      string
	issuer   string
}

func (a *App) ssoIdentity(ctx context.Context, code string, login db.SsoLogin) (ssoIdentity, error) {
	var identity ssoIdentity
	provider, err := a.ssoProvider(ctx)
	if err != nil {
		return identity, err
	}
	ctx = ssoContext(ctx)
	token, err := provider.oauth.Exchange(ctx, code, oauth2.VerifierOption(login.Verifier))
	if err != nil {
		// The error text can hold the provider's response, so log only its code.
		var refused *oauth2.RetrieveError
		if errors.As(err, &refused) {
			return identity, errors.New("the code was refused: " + refused.ErrorCode)
		}
		return identity, errors.New("the code could not be exchanged")
	}
	identity.issuer = provider.issuer
	identity.raw, _ = token.Extra("id_token").(string)
	verified, err := provider.verifier.Verify(ctx, identity.raw)
	if err != nil {
		return identity, err
	}
	// The library leaves the nonce to its caller.
	if subtle.ConstantTimeCompare([]byte(verified.Nonce), []byte(login.Nonce)) != 1 {
		return identity, errors.New("the nonce does not match")
	}
	if err := verified.Claims(&identity); err != nil {
		return identity, err
	}
	if identity.Subject == "" || identity.SID == "" {
		return identity, errors.New("the ID token has no sub or sid")
	}
	return identity, nil
}

func ssoProblem(code string) error { return problem(403, code, "Company sign-in was not completed") }

// ssoCallback is opened by the browser, so every outcome is a redirect. The page explains the problem code.
func (a *App) ssoCallback(c fiber.Ctx) error {
	privateResponse(c)
	ctx := c.Context()
	login, err := a.q.TakeSSOLogin(ctx, db.TakeSSOLoginParams{
		StateHash: digest(c.Query("state")), BrowserHash: digest(c.Cookies(a.cookieName(ssoBrowserCookie))),
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		err = ssoProblem("ssoExpired")
	case err != nil:
	case login.Silent && c.Query("error") != "":
		// Not signed in there, or no access. Nobody asked for it, so show the ordinary sign-in page.
		return c.Redirect().Status(303).To("/login?" + url.Values{"local": {"1"}, "next": {localPath(login.Next)}}.Encode())
	case c.Query("error") == "access_denied":
		err = ssoProblem("ssoDenied")
	case c.Query("error") != "" || c.Query("code") == "":
		slog.Warn("the SSO provider returned an error")
		err = ssoProblem("ssoFailed")
	default:
		var identity ssoIdentity
		identity, err = a.ssoIdentity(ctx, c.Query("code"), login)
		if err != nil {
			slog.Warn("company sign-in failed", "error", err)
			err = ssoProblem("ssoFailed")
			break
		}
		err = a.ssoSignIn(c, login, identity)
	}
	if err == nil {
		return c.Redirect().Status(303).To(localPath(login.Next))
	}
	code := "ssoFailed"
	var known *codedProblem
	if errors.As(err, &known) {
		code = known.code
	} else {
		slog.Error("company sign-in failed", "error", err)
	}
	query := url.Values{"sso": {code}}
	if login.SessionHash != nil {
		return c.Redirect().Status(303).To("/settings?" + query.Encode())
	}
	if login.Next != "" && login.Next != "/" {
		query.Set("next", login.Next)
	}
	return c.Redirect().Status(303).To("/login?" + query.Encode())
}

func (a *App) ssoSignIn(c fiber.Ctx, login db.SsoLogin, identity ssoIdentity) error {
	ctx, value := c.Context(), secret()
	previous := digest(c.Cookies(a.cookieName(sessionCookie)))
	err := a.tx(ctx, func(q *db.Queries) error {
		// Saving other settings waits for this, or this sees them: an ID is only valid for the provider it came from.
		settings, err := q.ShareSystemSettings(ctx)
		if err != nil {
			return err
		}
		if !settings.SsoEnabled || settings.SsoIssuer != identity.issuer {
			return ssoProblem("ssoExpired")
		}
		var user db.User
		if login.SessionHash != nil {
			user, err = a.connectSSO(ctx, q, *login.SessionHash, previous, identity.Subject)
		} else {
			user, err = a.ssoUser(ctx, q, identity)
		}
		if err != nil {
			return err
		}
		if user.SuspendedAt.Valid {
			return accountSuspended()
		}
		if err := q.DeleteSession(ctx, previous); err != nil {
			return err
		}
		if err := q.CreateSession(ctx, db.CreateSessionParams{
			TokenHash: digest(value), UserID: user.ID, SsoSid: &identity.SID, SsoIDToken: &identity.raw,
		}); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "session")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	a.setCookie(c, value, sessionSeconds)
	return nil
}

// ssoUser finds the person by the provider's permanent ID, or creates their account: the provider only lets in people
// who were given access to Planee. An existing account with the same email must be connected by signing in to it once,
// because the provider does not verify email addresses.
func (a *App) ssoUser(ctx context.Context, q *db.Queries, identity ssoIdentity) (db.User, error) {
	user, err := q.LockUserBySSOSubject(ctx, identity.Subject)
	if !errors.Is(err, pgx.ErrNoRows) {
		return user, err
	}
	email, err := normalizeEmail(identity.Email)
	if err != nil {
		return user, ssoProblem("ssoNoEmail")
	}
	if _, err := q.UserByEmail(ctx, email); err == nil {
		return user, ssoProblem("ssoConnect")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return user, err
	}
	name := email
	for _, candidate := range []string{identity.Name, identity.Username} {
		if candidate = strings.TrimSpace(candidate); candidate != "" {
			name = candidate
			break
		}
	}
	if utf8.RuneCountInString(name) > 120 {
		name = string([]rune(name)[:120])
	}
	user = db.User{ID: newID(), Email: email, Name: name}
	return user, q.CreateSSOUser(ctx, db.CreateSSOUserParams{ID: user.ID, Email: email, Name: name, Subject: identity.Subject})
}

// connectSSO links the company account to the person who started from a signed-in session in this browser. Both accounts
// are theirs, so a link to another Planee account moves here.
func (a *App) connectSSO(ctx context.Context, q *db.Queries, started, current, subject string) (db.User, error) {
	if started != current {
		return db.User{}, ssoProblem("ssoExpired")
	}
	signedIn, err := q.SessionUser(ctx, current)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, ssoProblem("ssoExpired")
	}
	if err != nil {
		return db.User{}, err
	}
	owner, err := q.LockUserBySSOSubject(ctx, subject)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return db.User{}, err
	}
	if owner.ID != signedIn.ID {
		if owner.ID != "" {
			if err := q.ReleaseSSOSubject(ctx, subject); err != nil {
				return db.User{}, err
			}
			if err := q.DeleteUserSSOSessions(ctx, owner.ID); err != nil {
				return db.User{}, err
			}
		}
		if err := q.ConnectSSOSubject(ctx, db.ConnectSSOSubjectParams{ID: signedIn.ID, Subject: subject}); err != nil {
			return db.User{}, err
		}
		slog.Info("company account connected", "user", signedIn.ID, "previous_user", owner.ID)
	}
	return q.LockUserByID(ctx, signedIn.ID)
}

// ssoLogoutURL ends the provider's session too. Without the provider, only the Planee session ends.
func (a *App) ssoLogoutURL(ctx context.Context, idToken *string) string {
	if idToken == nil {
		return ""
	}
	provider, err := a.ssoProvider(ctx)
	if err != nil || provider.endSession == "" {
		return ""
	}
	return provider.endSession + "?" + url.Values{
		"id_token_hint": {*idToken}, "post_logout_redirect_uri": {a.origin(ctx) + "/"},
	}.Encode()
}

// ssoBackchannelLogout is called by the provider's server. The signed token is the credential: there is no browser,
// cookie or Origin.
func (a *App) ssoBackchannelLogout(c fiber.Ctx) error {
	privateResponse(c)
	ctx := c.Context()
	provider, err := a.ssoProvider(ctx)
	if err != nil {
		return err
	}
	token, err := provider.verifier.VerifyLogout(ssoContext(ctx), c.FormValue("logout_token"))
	if err == nil && time.Since(token.IssuedAt).Abs() > 5*time.Minute {
		err = errors.New("issued too long ago")
	}
	if err == nil && !a.logoutTokens.take(token.TokenID) {
		err = errors.New("already used")
	}
	if err != nil {
		slog.Warn("SSO logout rejected", "error", err)
		return problem(400, "invalidBody", "Invalid logout token")
	}
	err = a.tx(ctx, func(q *db.Queries) error {
		if err := q.DeleteSSOSessions(ctx, db.DeleteSSOSessionsParams{Sid: token.SessionID, Subject: token.Subject}); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "session")
	})
	if err != nil {
		a.logoutTokens.clear(token.TokenID) // The provider tries again.
		return err
	}
	a.wake.notify()
	return c.SendStatus(200)
}
