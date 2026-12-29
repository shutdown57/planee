package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
	"unicode/utf8"

	"planee/api/internal/db"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
)

const (
	sessionCookie  = "planee_session"
	sessionSeconds = 7 * 24 * 60 * 60
)

func secret() string {
	var random [32]byte
	rand.Read(random[:])
	return base64.RawURLEncoding.EncodeToString(random[:])
}

func newID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || strings.HasSuffix(email, "@agents.invalid") || strings.ContainsAny(email, "\r\n") {
		return "", problem(422, "invalidEmail", "Enter a valid email address")
	}
	return email, nil
}

func passwordHash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)
}

func encodePassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < 12 || len(password) > 512 {
		return "", problem(422, "passwordLength", "Use a password of at least 12 characters and at most 512 bytes")
	}
	salt := make([]byte, 16)
	rand.Read(salt)
	hash := passwordHash(password, salt)
	return base64.RawStdEncoding.EncodeToString(append(salt, hash...)), nil
}

func passwordMatches(password, encoded string) bool {
	data, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil || len(data) != 48 || len(password) > 512 {
		return false
	}
	return subtle.ConstantTimeCompare(data[16:], passwordHash(password, data[:16])) == 1
}

func (a *App) passwordWork(ctx context.Context) (func(), error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	select {
	case a.passwordSlots <- struct{}{}:
		return func() { <-a.passwordSlots }, nil
	case <-ctx.Done():
		a.authBlocked.Add(1)
		return nil, problem(429, "loginRateLimited", "Too many sign-in attempts. Try again shortly.")
	}
}

// checkedPassword counts failures by email, known or not, so guesses spread over many addresses are limited too.
func (a *App) checkedPassword(ctx context.Context, email, password, encoded string) (bool, error) {
	if !a.passwordFailures.take(email) {
		a.authBlocked.Add(1)
		return false, problem(429, "signInPaused", "Too many failed attempts for this account. Try again in 15 minutes or reset your password.")
	}
	release, err := a.passwordWork(ctx)
	if err != nil {
		a.passwordFailures.refund(email)
		return false, err
	}
	defer release()
	if encoded == "" {
		if len(password) <= 512 {
			passwordHash(password, make([]byte, 16))
		}
		return false, nil
	}
	matches := passwordMatches(password, encoded)
	if matches {
		a.passwordFailures.refund(email)
	}
	return matches, nil
}

func (a *App) newPassword(ctx context.Context, password string) (string, error) {
	release, err := a.passwordWork(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return encodePassword(password)
}

func (a *App) authenticate(c fiber.Ctx) error {
	raw := c.Cookies(a.cookieName(sessionCookie))
	if len(raw) != 43 {
		return problem(401, "signInRequired", "Sign in to continue")
	}
	token := digest(raw)
	user, err := a.q.SessionUser(c.Context(), token)
	if errors.Is(err, pgx.ErrNoRows) {
		return problem(401, "sessionEnded", "Your session has ended. Sign in again.")
	}
	if err != nil {
		return err
	}
	c.Locals("actor", user)
	c.Locals("session", token)
	return c.Next()
}

// cookieName adds the prefix that stops other sites under the same domain from setting this cookie. It needs HTTPS.
func (a *App) cookieName(name string) string {
	if a.config.Development {
		return name
	}
	return "__Host-" + name
}

func (a *App) setCookie(c fiber.Ctx, value string, maxAge int) {
	a.putCookie(c, sessionCookie, value, maxAge)
}

func (a *App) putCookie(c fiber.Ctx, name, value string, maxAge int) {
	c.Cookie(&fiber.Cookie{
		Name: a.cookieName(name), Value: value, Path: "/", Secure: !a.config.Development,
		HTTPOnly: true, SameSite: "Lax", MaxAge: maxAge,
	})
}

// accountSuspended is only returned after the correct password, so it does not reveal which accounts exist.
func accountSuspended() error {
	return problem(403, "accountSuspended", "This account is suspended. Contact your Planee administrator.")
}

func (a *App) login(c fiber.Ctx) error {
	var form struct{ Email, Password string }
	if err := input(c, &form); err != nil {
		return err
	}
	email, err := normalizeEmail(form.Email)
	if err != nil {
		return problem(401, "invalidCredentials", "Email or password is incorrect")
	}
	ctx := c.Context()
	user, err := a.q.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	matches, err := a.checkedPassword(ctx, email, form.Password, user.PasswordHash)
	if err != nil {
		return err
	}
	if !matches {
		return problem(401, "invalidCredentials", "Email or password is incorrect")
	}
	value := secret()
	token := digest(value)
	var signedIn db.SessionUserRow
	err = a.tx(ctx, func(q *db.Queries) error {
		current, err := q.LockUserByEmail(ctx, email)
		if err != nil {
			return err
		}
		if current.PasswordHash != user.PasswordHash {
			return problem(401, "retrySignIn", "Try signing in again")
		}
		if current.SuspendedAt.Valid {
			return accountSuspended()
		}
		if err := q.CreateSession(ctx, db.CreateSessionParams{TokenHash: token, UserID: user.ID}); err != nil {
			return err
		}
		signedIn, err = q.SessionUser(ctx, token)
		return err
	})
	if err != nil {
		return err
	}
	a.setCookie(c, value, sessionSeconds)
	return c.JSON(signedIn)
}

func (a *App) me(c fiber.Ctx) error { return c.JSON(actor(c)) }

func (a *App) logout(c fiber.Ctx) error {
	var ended db.EndSessionRow
	err := a.tx(c.Context(), func(q *db.Queries) error {
		var err error
		if ended, err = q.EndSession(c.Context(), c.Locals("session").(string)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return q.EnqueueEvent(c.Context(), "session")
	})
	if err != nil {
		return err
	}
	a.wake.notify()
	a.setCookie(c, "", -1)
	if target := a.ssoLogoutURL(c.Context(), ended.SsoIDToken); target != "" {
		return c.JSON(fiber.Map{"url": target})
	}
	return c.SendStatus(204)
}

func (a *App) forgot(c fiber.Ctx) error {
	if a.config.SMTPAddress == "" && !a.config.Development {
		return problem(503, "emailNotConfigured", "Password reset email is not set up. Ask your Planee administrator for a reset link.")
	}
	var form struct{ Email string }
	if err := input(c, &form); err != nil {
		return err
	}
	email, err := normalizeEmail(form.Email)
	if err != nil {
		return err
	}
	if !a.resetEmails.take(email) {
		a.authBlocked.Add(1)
		return c.SendStatus(204)
	}
	user, err := a.q.UserByEmail(c.Context(), email)
	// People who only use the company account stay without a password, so losing that account ends their access.
	ssoOnly := user.SsoSubject != nil && user.PasswordHash == ""
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (user.SuspendedAt.Valid || ssoOnly)) {
		return c.SendStatus(204)
	}
	if err != nil {
		return err
	}
	value := secret()
	if err := a.q.CreatePasswordReset(c.Context(), db.CreatePasswordResetParams{TokenHash: digest(value), UserID: user.ID}); err != nil {
		return err
	}
	if err := a.sendResetMail(c.Context(), user.Email, value); err != nil {
		slog.Warn("reset email could not be sent", "error", err)
	}
	return c.SendStatus(204)
}

func (a *App) sendResetMail(ctx context.Context, email, token string) error {
	return a.sendMail(ctx, email, "Reset your Planee password", "بازنشانی گذرواژهٔ Planee", "/reset#"+token)
}

// PasswordResetLink is called by the operator CLI, for people who cannot receive a reset email.
func (a *App) PasswordResetLink(ctx context.Context, email string) (string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	user, err := a.q.UserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("no account found for that email")
	}
	if err != nil {
		return "", err
	}
	if user.SuspendedAt.Valid {
		return "", errors.New("this account is suspended; reactivate it first")
	}
	value := secret()
	if err := a.q.CreatePasswordReset(ctx, db.CreatePasswordResetParams{TokenHash: digest(value), UserID: user.ID}); err != nil {
		return "", err
	}
	return a.origin(ctx) + "/reset#" + value, nil
}

func (a *App) reset(c fiber.Ctx) error {
	var form struct{ Token, Password string }
	if err := input(c, &form); err != nil {
		return err
	}
	ctx := c.Context()
	hash, err := a.newPassword(ctx, form.Password)
	if err != nil {
		return err
	}
	var email string
	err = a.tx(ctx, func(q *db.Queries) error {
		user, err := q.ConsumePasswordReset(ctx, digest(form.Token))
		if errors.Is(err, pgx.ErrNoRows) {
			return problem(410, "resetExpired", "This reset link has expired or was already used")
		}
		if err != nil {
			return err
		}
		email, err = q.SetPassword(ctx, db.SetPasswordParams{ID: user, PasswordHash: hash})
		if err != nil {
			return err
		}
		if err := q.DeleteUserResets(ctx, user); err != nil {
			return err
		}
		if err := q.DeleteUserSessions(ctx, user); err != nil {
			return err
		}
		return q.EnqueueEvent(ctx, "session")
	})
	if err != nil {
		return err
	}
	a.passwordFailures.clear(email)
	a.wake.notify()
	a.setCookie(c, "", -1)
	return c.SendStatus(204)
}

func (a *App) sendMail(ctx context.Context, to, subject, persianSubject, path string) error {
	if a.config.SMTPAddress == "" {
		// Links are credentials, so production never logs them. Callers show them instead.
		if a.config.Development {
			slog.Info("development email", "to", to, "subject", subject, "url", a.origin(ctx)+path)
		}
		return nil
	}
	from, err := normalizeEmail(a.config.MailFrom)
	if err != nil {
		return errors.New("invalid MAIL_FROM")
	}
	host, _, err := net.SplitHostPort(a.config.SMTPAddress)
	if err != nil {
		return err
	}
	connection, err := net.DialTimeout("tcp", a.config.SMTPAddress, 4*time.Second)
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		return err
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	} else if !a.config.Development {
		return errors.New("SMTP server must support STARTTLS")
	}
	if a.config.SMTPUser != "" {
		if err := client.Auth(smtp.PlainAuth("", a.config.SMTPUser, a.config.SMTPPassword, host)); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	// Recipients may receive this message before choosing a language in Planee.
	encodedSubject := mime.BEncoding.Encode("UTF-8", subject+" / "+persianSubject)
	if _, err := fmt.Fprintf(data, "From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", from, to, encodedSubject); err != nil {
		return err
	}
	body := quotedprintable.NewWriter(data)
	if _, err := fmt.Fprintf(body, "Open this link to continue in Planee.\r\nبرای ادامه در Planee، این پیوند را باز کنید.\r\n\r\n%s\r\n", a.origin(ctx)+path); err != nil {
		return err
	}
	if err := body.Close(); err != nil {
		return err
	}
	if err := data.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func (a *App) Bootstrap(ctx context.Context, name, email string) (string, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return "", err
	}
	name, err = normalizeWorkspaceName(name)
	if err != nil {
		return "", err
	}
	wid, token := newID(), secret()
	err = a.tx(ctx, func(q *db.Queries) error {
		if err := q.CreateWorkspace(ctx, db.CreateWorkspaceParams{ID: wid, Name: name}); err != nil {
			return err
		}
		return q.CreateInvite(ctx, db.CreateInviteParams{ID: newID(), WorkspaceID: wid, Email: email, Role: "owner", TokenHash: digest(token)})
	})
	if err != nil {
		return "", err
	}
	path := "/invite#" + token
	err = a.sendMail(ctx, email, "Set up your Planee workspace", "راه‌اندازی فضای کاری Planee", path)
	if !a.config.showLinks() {
		return "", err
	}
	return a.origin(ctx) + path, err
}
