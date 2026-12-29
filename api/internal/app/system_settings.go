package app

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"golang.org/x/oauth2"
)

// systemSettings are what Platform Admins changed in the web app, ready to use.
type systemSettings struct {
	db.SystemSetting
	origin  string // Where links point to.
	proxies []netip.Prefix
	secret  string // Empty when it cannot be decrypted.
	loaded  time.Time
}

func (s *systemSettings) ssoOn() bool { return s.SsoEnabled && s.secret != "" }

// The host command and other instances also change settings, so a copy lives only briefly.
const settingsLifetime = 5 * time.Second

func (a *App) settings(ctx context.Context) (*systemSettings, error) {
	if current := a.system.Load(); current != nil && time.Since(current.loaded) < settingsLifetime {
		return current, nil
	}
	return a.loadSettings(ctx, false)
}

// loadSettings reads one at a time, so an older read never replaces a newer one.
func (a *App) loadSettings(ctx context.Context, fresh bool) (*systemSettings, error) {
	a.systemMu.Lock()
	defer a.systemMu.Unlock()
	previous := a.system.Load()
	if !fresh && previous != nil && time.Since(previous.loaded) < settingsLifetime {
		return previous, nil
	}
	started := time.Now()
	row, err := a.q.SystemSettings(ctx)
	if err != nil {
		return nil, err
	}
	loaded := &systemSettings{SystemSetting: row, origin: a.config.Origin, loaded: started}
	if row.PublicAddress != "" {
		loaded.origin = row.PublicAddress
	}
	for _, value := range row.TrustedProxies {
		if proxy, err := netip.ParsePrefix(value); err == nil {
			loaded.proxies = append(loaded.proxies, proxy)
		}
	}
	if len(row.SsoClientSecret) != 0 {
		loaded.secret, err = a.decryptSecret(row.SsoClientSecret, row.SsoIssuer, row.SsoClientID)
		if err != nil && row.SsoEnabled && (previous == nil || previous.Version != row.Version) {
			slog.Warn("company sign-in is off: the saved client secret does not belong to this SETTINGS_KEY")
		}
	}
	a.system.Store(loaded)
	return loaded, nil
}

// origin is the address for links. The installation address is always a working fallback.
func (a *App) origin(ctx context.Context) string {
	settings, err := a.settings(ctx)
	if err != nil {
		slog.Warn("system settings could not be read", "error", err)
		return a.config.Origin
	}
	return settings.origin
}

// ownOrigin accepts the installation address whatever is saved, so a wrong public address locks nobody out.
func (a *App) ownOrigin(ctx context.Context, origin string) bool {
	return origin == a.config.Origin || (origin != "" && origin == a.origin(ctx))
}

func (a *App) settingsCipher() (cipher.AEAD, error) {
	if len(a.config.SettingsKey) != 32 {
		return nil, problem(409, "settingsKeyMissing", "The server has no SETTINGS_KEY")
	}
	block, err := aes.NewCipher(a.config.SettingsKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// The secret is tied to the provider and client it was entered for, so it can never be sent to another one.
func secretOwner(issuer, clientID string) []byte { return []byte(issuer + "\n" + clientID) }

func (a *App) encryptSecret(value, issuer, clientID string) ([]byte, error) {
	aead, err := a.settingsCipher()
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, []byte(value), secretOwner(issuer, clientID)), nil
}

func (a *App) decryptSecret(value []byte, issuer, clientID string) (string, error) {
	aead, err := a.settingsCipher()
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, nil, value, secretOwner(issuer, clientID))
	return string(plain), err
}

func (a *App) systemSettings(c fiber.Ctx) error {
	settings, err := a.loadSettings(c.Context(), true)
	if err != nil {
		return err
	}
	return a.systemSettingsResponse(c, settings)
}

func (a *App) systemSettingsResponse(c fiber.Ctx, settings *systemSettings) error {
	ctx := c.Context()
	counts, err := a.q.CompanyAccountCounts(ctx)
	if err != nil {
		return err
	}
	recent, err := a.q.SignedInRecently(ctx, c.Locals("session").(string))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"version": settings.Version, "installation_address": a.config.Origin, "public_address": settings.PublicAddress,
		"recent_sign_in": recent, "trusted_proxies": settings.TrustedProxies,
		"sso": fiber.Map{
			"enabled": settings.SsoEnabled, "issuer": settings.SsoIssuer, "client_id": settings.SsoClientID,
			// Never the secret itself, only whether it can be used.
			"secret_saved": settings.secret != "", "key_available": len(a.config.SettingsKey) == 32,
			"redirect_url": settings.origin + ssoCallbackPath, "logout_url": settings.origin + ssoLogoutPath,
			"connected": counts.Connected, "without_password": counts.WithoutPassword,
		},
	})
}

func signInAgain() error {
	return problem(403, "signInAgain", "Sign in again to change system settings")
}

// changeSettings applies one change to the version the person saw, and records it.
func (a *App) changeSettings(c fiber.Ctx, version int32, work func(context.Context, *db.Queries, db.SystemSetting) (action, subject string, err error)) error {
	ctx := c.Context()
	err := a.tx(ctx, func(q *db.Queries) error {
		recent, err := q.SignedInRecently(ctx, c.Locals("session").(string))
		if err != nil {
			return err
		}
		if !recent {
			return signInAgain()
		}
		current, err := q.LockSystemSettings(ctx)
		if err != nil {
			return err
		}
		if current.Version != version {
			return problem(409, "settingsChanged", "Someone else changed the settings. Reload and try again.")
		}
		action, subject, err := work(ctx, q, current)
		if err != nil {
			return err
		}
		if err := q.AuditSystemSettings(ctx, db.AuditSystemSettingsParams{Action: action, ActorID: ptr(actor(c).ID), Subject: subject}); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "session")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	settings, err := a.loadSettings(ctx, true)
	if err != nil {
		return err
	}
	return a.systemSettingsResponse(c, settings)
}

var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])$`)

// webAddress accepts an address exactly as a browser reports it as an origin.
func (a *App) webAddress(value string) (*url.URL, bool) {
	address, err := url.Parse(value)
	if err != nil || len(value) > 300 || address.Host == "" || address.User != nil || address.RawQuery != "" || address.ForceQuery ||
		address.Fragment != "" || (address.Scheme != "https" && !(a.config.Development && address.Scheme == "http")) {
		return nil, false
	}
	return address, true
}

func (a *App) savePublicAddress(c fiber.Ctx) error {
	var form struct {
		Version int32
		Address string
	}
	if err := input(c, &form); err != nil {
		return err
	}
	value := strings.TrimSpace(form.Address)
	if value == a.config.Origin {
		value = ""
	}
	if value != "" {
		// A domain name, because browsers do not say which IP address they opened when Caddy picks the certificate.
		address, ok := a.webAddress(value)
		if !ok || value != address.Scheme+"://"+address.Host || !domainName.MatchString(address.Hostname()) || len(address.Hostname()) > 253 ||
			strings.Count(address.Hostname(), ".") > 5 || // The Caddyfile lists names of up to six parts.
			strings.HasSuffix(address.Host, ":") || (address.Scheme == "https" && address.Port() == "443") || (address.Scheme == "http" && address.Port() == "80") {
			return problem(422, "invalidAddress", "Enter a public address such as https://planee.example.com")
		}
	}
	return a.changeSettings(c, form.Version, func(ctx context.Context, q *db.Queries, _ db.SystemSetting) (string, string, error) {
		subject := value
		if subject == "" {
			subject = a.config.Origin
		}
		return "public_address", subject, q.SavePublicAddress(ctx, value)
	})
}

const maxProxies = 20

func parseProxies(values []string) ([]string, error) {
	invalid := problem(422, "invalidProxies", "Enter IP addresses or ranges of your own proxies, at most 20")
	proxies := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		proxy, err := netip.ParsePrefix(value)
		if err != nil {
			address, err := netip.ParseAddr(value)
			if err != nil || address.Zone() != "" {
				return nil, invalid
			}
			address = address.Unmap()
			proxy = netip.PrefixFrom(address, address.BitLen())
		}
		// Trusting a large part of the internet would let visitors choose their own address.
		if proxy.Addr().Is4In6() || (proxy.Addr().Is4() && proxy.Bits() < 8) || (proxy.Addr().Is6() && proxy.Bits() < 16) || len(proxies) == maxProxies {
			return nil, invalid
		}
		proxies = append(proxies, proxy.Masked().String())
	}
	return proxies, nil
}

func (a *App) saveTrustedProxies(c fiber.Ctx) error {
	var form struct {
		Version int32
		Proxies []string
	}
	if err := input(c, &form); err != nil {
		return err
	}
	proxies, err := parseProxies(form.Proxies)
	if err != nil {
		return err
	}
	return a.changeSettings(c, form.Version, func(ctx context.Context, q *db.Queries, _ db.SystemSetting) (string, string, error) {
		subject := strings.Join(proxies, ", ")
		if subject == "" {
			subject = "–"
		}
		return "trusted_proxies", subject, q.SaveTrustedProxies(ctx, proxies)
	})
}

func (a *App) saveSSO(c fiber.Ctx) error {
	var form struct {
		Version  int32
		Enabled  bool
		Issuer   string
		ClientID string `json:"client_id"`
		Secret   string `json:"client_secret"`
	}
	if err := input(c, &form); err != nil {
		return err
	}
	ctx := c.Context()
	session := c.Locals("session").(string)
	if !form.Enabled {
		return a.changeSettings(c, form.Version, func(ctx context.Context, q *db.Queries, current db.SystemSetting) (string, string, error) {
			if err := endCompanySessions(ctx, q, actor(c).ID, session); err != nil {
				return "", "", err
			}
			return "sso_off", current.SsoIssuer, q.DisableSSO(ctx)
		})
	}
	// Do not contact a server for someone who may not save.
	if recent, err := a.q.SignedInRecently(ctx, session); err != nil {
		return err
	} else if !recent {
		return signInAgain()
	}
	issuer := strings.TrimRight(strings.TrimSpace(form.Issuer), "/")
	if _, ok := a.webAddress(issuer); !ok {
		return problem(422, "invalidIssuer", "Enter the https address of the company sign-in service")
	}
	id := strings.TrimSpace(form.ClientID)
	if id == "" || utf8.RuneCountInString(id) > 200 {
		return problem(422, "invalidClientID", "Enter the client ID")
	}
	settings, err := a.loadSettings(ctx, true)
	if err != nil {
		return err
	}
	value := strings.TrimSpace(form.Secret)
	if value == "" && issuer == settings.SsoIssuer && id == settings.SsoClientID {
		value = settings.secret
	}
	if value == "" || len(value) > 1000 {
		return problem(422, "secretRequired", "Enter the client secret")
	}
	encrypted, err := a.encryptSecret(value, issuer, id)
	if err != nil {
		return err
	}
	if err := a.checkSSO(ctx, issuer, id, value, settings.origin); err != nil {
		return err
	}
	return a.changeSettings(c, form.Version, func(ctx context.Context, q *db.Queries, current db.SystemSetting) (string, string, error) {
		if current.SsoIssuer != "" && current.SsoIssuer != issuer {
			// Another provider can give the same ID to someone else.
			if err := endCompanySessions(ctx, q, actor(c).ID, session); err != nil {
				return "", "", err
			}
			if err := q.DisconnectCompanyAccounts(ctx); err != nil {
				return "", "", err
			}
		}
		return "sso_on", issuer, q.SaveSSO(ctx, db.SaveSSOParams{SsoIssuer: issuer, SsoClientID: id, SsoClientSecret: encrypted})
	})
}

// endCompanySessions signs out everyone who used the company account, because the provider can no longer do it. The
// person who saves keeps this session, and must have a password to come back.
func endCompanySessions(ctx context.Context, q *db.Queries, user, session string) error {
	hasPassword, err := q.HasPassword(ctx, user)
	if err != nil {
		return err
	}
	if !hasPassword {
		return problem(409, "adminNeedsPassword", "Your account has no password, so you could not sign in again")
	}
	if err := q.DeletePendingSSOLogins(ctx); err != nil {
		return err
	}
	if err := q.DeleteOtherSSOSessions(ctx, session); err != nil {
		return err
	}
	return q.ForgetSessionSSO(ctx, session)
}

// checkSSO reads the provider's configuration and tries the client with a code that cannot exist: a provider that knows
// the client complains about the code. Some look at the code before the secret, so a refresh token that cannot exist
// follows: there the only wrong answer is that the client is unknown.
func (a *App) checkSSO(ctx context.Context, issuer, id, value, origin string) error {
	provider, err := a.discoverSSO(ctx, issuer, id, value, origin)
	if err != nil {
		slog.Warn("the SSO check failed", "error", err)
		return problem(422, "ssoCheckFailed", "No company sign-in service answered at this address")
	}
	_, err = provider.oauth.Exchange(ssoContext(ctx), "planee-check", oauth2.VerifierOption(oauth2.GenerateVerifier()))
	var refused *oauth2.RetrieveError
	if !errors.As(err, &refused) || refused.Response == nil {
		slog.Warn("the SSO check got no usable answer from the token address")
		return problem(422, "ssoCheckFailed", "No company sign-in service answered at this address")
	}
	if refused.ErrorCode == "invalid_client" || refused.ErrorCode == "unauthorized_client" || refused.Response.StatusCode == 401 {
		return problem(422, "ssoClientRefused", "The company sign-in service refused the client ID or secret")
	}
	if refused.ErrorCode == "" || refused.Response.StatusCode != 400 {
		slog.Warn("the SSO check got an unexpected answer", "status", refused.Response.StatusCode)
		return problem(422, "ssoCheckFailed", "No company sign-in service answered at this address")
	}
	_, err = provider.oauth.TokenSource(ssoContext(ctx), &oauth2.Token{RefreshToken: "planee-check"}).Token()
	if errors.As(err, &refused) && (refused.ErrorCode == "invalid_client" || refused.Response.StatusCode == 401) {
		return problem(422, "ssoClientRefused", "The company sign-in service refused the client ID or secret")
	}
	return nil
}

// ResetSettings is called by the operator CLI when saved settings keep people out. The SSO details stay for later.
func (a *App) ResetSettings(ctx context.Context) error {
	return a.tx(ctx, func(q *db.Queries) error {
		if _, err := q.LockSystemSettings(ctx); err != nil {
			return err
		}
		if err := q.ResetSystemSettings(ctx); err != nil {
			return err
		}
		if err := q.DeletePendingSSOLogins(ctx); err != nil {
			return err
		}
		if err := q.DeleteOtherSSOSessions(ctx, ""); err != nil {
			return err
		}
		if err := q.AuditSystemSettings(ctx, db.AuditSystemSettingsParams{Action: "settings_reset", Subject: a.config.Origin}); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "session")
	})
}

// tlsAllowed tells Caddy for which name it may create a certificate. Caddy does not forward this path from outside.
func (a *App) tlsAllowed(c fiber.Ctx) error {
	settings, err := a.settings(c.Context())
	if err != nil {
		return err
	}
	address, err := url.Parse(settings.PublicAddress)
	if err != nil || address.Hostname() == "" || address.Hostname() != c.Query("domain") {
		return problem(404, "notFound", "Not found")
	}
	return c.SendStatus(200)
}
