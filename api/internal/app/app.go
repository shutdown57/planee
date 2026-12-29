package app

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"planee/api/internal/agentapi"
	"planee/api/internal/authz"
	"planee/api/internal/db"

	"github.com/casbin/casbin/v3"
	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/valkey-io/valkey-go"
	"github.com/valyala/fasthttp"
)

type Config struct {
	DatabaseURL, ValkeyAddress, Origin, Listen    string
	SMTPAddress, SMTPUser, SMTPPassword, MailFrom string
	SettingsKey                                   []byte // Encrypts secrets that are saved in the web app.
	Development                                   bool
}

// showLinks reports whether invitation links go to the person who created them, because no mail server delivers them.
func (c Config) showLinks() bool { return c.Development || c.SMTPAddress == "" }

func ConfigFromEnv() (Config, error) {
	c := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"), ValkeyAddress: os.Getenv("VALKEY_ADDRESS"),
		Origin: strings.TrimRight(os.Getenv("PUBLIC_ORIGIN"), "/"), Listen: os.Getenv("LISTEN_ADDRESS"),
		SMTPAddress: os.Getenv("SMTP_ADDRESS"), SMTPUser: os.Getenv("SMTP_USER"),
		SMTPPassword: os.Getenv("SMTP_PASSWORD"), MailFrom: os.Getenv("MAIL_FROM"),
		Development: os.Getenv("PLANEE_DEV") == "1",
	}
	// Planee also works without the key. Only company sign-in needs it.
	if key, err := hex.DecodeString(os.Getenv("SETTINGS_KEY")); err == nil && len(key) == 32 {
		c.SettingsKey = key
	}
	if c.Listen == "" {
		c.Listen = ":8080"
	}
	if c.ValkeyAddress == "" {
		c.ValkeyAddress = "127.0.0.1:6379"
	}
	origin, err := url.Parse(c.Origin)
	if c.DatabaseURL == "" || err != nil || origin.Host == "" || origin.Path != "" ||
		origin.RawQuery != "" || origin.Fragment != "" || origin.User != nil ||
		(origin.Scheme != "https" && !(c.Development && origin.Scheme == "http")) {
		return c, errors.New("set DATABASE_URL and PUBLIC_ORIGIN to a full origin; HTTPS is required outside development")
	}
	if c.SMTPAddress != "" && c.MailFrom == "" {
		return c, errors.New("MAIL_FROM is required with SMTP_ADDRESS")
	}
	return c, nil
}

type App struct {
	config            Config
	pool              *pgxpool.Pool
	q                 *db.Queries
	policy            *casbin.SyncedEnforcer
	valkey            valkey.Client
	brokerMu          sync.RWMutex
	closed            bool
	connections       map[string]int
	connectionMu      sync.Mutex
	streamCount       atomic.Int64
	chatCount         atomic.Int64
	connectionRejects atomic.Int64
	wake              *signal
	lifecycle         context.Context
	passwordSlots     chan struct{}
	passwordFailures  *attemptLimit
	resetEmails       *attemptLimit
	authBlocked       atomic.Int64
	system            atomic.Pointer[systemSettings]
	systemMu          sync.Mutex
	sso               atomic.Pointer[ssoProvider]
	logoutTokens      *attemptLimit
}

func Open(ctx context.Context, cfg Config, useValkey bool) (*App, error) {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	policy, err := authz.New()
	if err != nil {
		pool.Close()
		return nil, err
	}
	a := &App{config: cfg, pool: pool, q: db.New(pool), policy: policy, wake: newSignal(), lifecycle: ctx, connections: make(map[string]int), passwordSlots: make(chan struct{}, 4),
		passwordFailures: newAttemptLimit(20, 15*time.Minute), resetEmails: newAttemptLimit(3, 15*time.Minute),
		logoutTokens: newAttemptLimit(1, 15*time.Minute)}
	if useValkey {
		go a.runOutbox(ctx)
		go a.receiveWakeups(ctx)
	}
	return a, nil
}

func (a *App) Close() {
	a.brokerMu.Lock()
	a.closed = true
	if a.valkey != nil {
		a.valkey.Close()
	}
	a.brokerMu.Unlock()
	a.pool.Close()
}

func (a *App) HTTP() *fiber.App {
	server := fiber.New(fiber.Config{
		AppName: "Planee", BodyLimit: 128 << 10,
		ReadTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second,
		ErrorHandler: problemResponse,
		// Only Caddy on the internal network may say who the visitor is. See visitorAddress.
		TrustProxy: true, TrustProxyConfig: fiber.TrustProxyConfig{Private: true, Loopback: true},
	})
	// Bodies are read before any handler runs. Only uploads may be large, and Caddy checks the sign-in before it sends one.
	server.Server().HeaderReceived = func(header *fasthttp.RequestHeader) fasthttp.RequestConfig {
		path, _, _ := bytes.Cut(header.RequestURI(), []byte("?"))
		if header.IsPost() && bytes.HasSuffix(path, []byte("/attachments")) {
			return fasthttp.RequestConfig{MaxRequestBodySize: agentapi.MaxUpload, ReadTimeout: 2 * time.Minute}
		}
		return fasthttp.RequestConfig{}
	}
	server.Get("/metrics", a.metrics)
	server.Get("/healthz", func(c fiber.Ctx) error { return c.SendStatus(200) })
	server.Get("/readyz", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		if err := a.pool.Ping(ctx); err != nil {
			return problem(503, "databaseUnavailable", "Database unavailable")
		}
		return c.SendStatus(200)
	})
	server.Get("/tls-allowed", a.tlsAllowed)
	a.agentRoutes(server)
	// The provider sends browsers to the first and calls the second from its server, without an Origin. Many people can
	// sign out at once.
	server.Get(ssoCallbackPath, a.visitorLimit(200, false), a.ssoCallback)
	server.Post(ssoLogoutPath, a.visitorLimit(1000, false), a.ssoBackchannelLogout)
	api := server.Group("/api/v1", a.httpGuard)
	auth := api.Group("/auth")
	// Successful attempts are free so people sharing an address can sign in. The ceiling still bounds password work.
	ceiling, failures := a.visitorLimit(200, false), a.visitorLimit(20, true)
	auth.Post("/login", ceiling, failures, a.login)
	auth.Post("/forgot-password", a.visitorLimit(20, false), a.forgot)
	auth.Post("/reset-password", ceiling, failures, a.reset)
	auth.Post("/invite", ceiling, failures, a.inviteInfo)
	auth.Post("/accept-invite", ceiling, failures, a.acceptInvite)
	auth.Get("/sso", a.ssoStatus)
	auth.Post("/sso/login", ceiling, a.ssoStart)
	auth.Post("/sso/connect", ceiling, a.authenticate, a.ssoStart)
	auth.Get("/me", a.authenticate, a.me)
	auth.Post("/logout", a.authenticate, a.logout)

	secured := api.Group("", a.authenticate)
	secured.Get("/workspaces", a.workspaces)
	secured.Post("/workspaces", a.createWorkspace)
	secured.Put("/default-workspace", a.setDefaultWorkspace)
	secured.Get("/my-tasks", a.myTasks)
	secured.Get("/notifications", a.notifications)
	secured.Post("/notifications/:sequence/read", a.readNotification)
	secured.Get("/events", a.events())
	secured.Get("/chat/ws", a.chatSocket())

	users := secured.Group("/admin", a.requirePlatformAdmin)
	users.Get("/users", a.users)
	users.Put("/users/:user/suspension", a.suspendUser)
	users.Delete("/users/:user/suspension", a.reactivateUser)
	users.Post("/users/:user/sign-out", a.signOutUser)
	users.Post("/users/:user/password-reset", a.resetUserPassword)
	users.Post("/workspaces", a.createWorkspaceFor)
	users.Get("/audit", a.platformAudit)
	users.Get("/system-settings", a.systemSettings)
	users.Put("/system-settings/address", a.savePublicAddress)
	users.Put("/system-settings/sso", a.saveSSO)
	users.Put("/system-settings/proxies", a.saveTrustedProxies)

	w := secured.Group("/workspaces/:workspace")
	w.Get("/my-tasks", a.workspaceMyTasks)
	w.Get("/my-activity", a.workspaceActivity)
	w.Get("/activity", a.visibleWorkspaceActivity)
	w.Get("/people", a.workspacePeople)
	w.Put("/people/:person", a.updateWorkspaceMember)
	w.Delete("/people/:person", a.removeWorkspaceMember)
	w.Post("/transfer", a.transferWorkspace)
	w.Patch("/", a.updateWorkspace)
	w.Delete("/", a.deleteWorkspace)
	w.Get("/audit", a.workspaceAudit)
	w.Get("/invites", a.listInvitations)
	w.Post("/invites", a.invite)
	w.Post("/invites/:invite/resend", a.resendInvite)
	w.Delete("/invites/:invite", a.revokeInvite)
	w.Get("/recovery", a.recoveryProjects)
	w.Post("/recovery/:project", a.recoverProject)
	w.Get("/agents", a.workspaceAgents)
	w.Post("/agents", a.createAgent)
	w.Patch("/agents/:agent", a.updateAgent)
	w.Post("/agents/:agent/token", a.rotateAgentToken)
	w.Delete("/agents/:agent/token", a.revokeAgentToken)
	w.Get("/projects", a.projects)
	w.Post("/projects", a.createProject)
	w.Get("/search", a.search)
	w.Get("/chats", a.conversations)
	w.Post("/chats/direct", a.directChat)
	w.Get("/chats/:chat/messages", a.history)
	w.Post("/chats/:chat/read", a.readChat)

	p := w.Group("/projects/:project")
	p.Get("/", a.project)
	p.Patch("/", a.updateProject)
	p.Get("/people", a.projectPeople)
	p.Get("/agents", a.availableProjectAgents)
	p.Post("/agents/:agent", a.grantProjectAgent)
	p.Put("/agents/:agent/grants", a.saveAgentProjectGrants)
	p.Get("/revision", a.projectRevision)
	p.Put("/lead", a.setProjectLead)
	p.Put("/people/:person", a.updateProjectMember)
	p.Delete("/people/:person", a.removeProjectMember)
	p.Get("/invites", a.listInvitations)
	p.Post("/invites", a.invite)
	p.Post("/invites/:invite/resend", a.resendInvite)
	p.Delete("/invites/:invite", a.revokeInvite)
	p.Get("/audit", a.projectAudit)
	p.Get("/aging-work", a.agingWork)
	p.Get("/tasks", a.tasks)
	p.Post("/tasks", a.createTask)
	p.Get("/tasks/:task", a.task)
	p.Put("/tasks/:task", a.updateTask)
	p.Delete("/tasks/:task", a.deleteTask)
	p.Post("/tasks/:task/move", a.moveTask)
	p.Post("/tasks/:task/comments", a.addComment)
	p.Post("/tasks/:task/attachments", a.uploadAttachment)
	p.Get("/tasks/:task/attachments/:attachment", a.openAttachment)
	p.Delete("/tasks/:task/attachments/:attachment", a.deleteAttachment)
	p.Post("/dependencies", a.addDependency)
	p.Delete("/dependencies/:predecessor/:successor", a.removeDependency)
	p.Post("/milestones", a.createMilestone)
	p.Put("/milestones/:milestone", a.updateMilestone)
	p.Delete("/milestones/:milestone", a.removeMilestone)
	return server
}

func privateResponse(c fiber.Ctx) {
	c.Set("Cache-Control", "no-store")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set("Referrer-Policy", "no-referrer")
}

func (a *App) httpGuard(c fiber.Ctx) error {
	privateResponse(c)
	switch c.Method() {
	case fiber.MethodGet, fiber.MethodHead:
	default:
		if !a.ownOrigin(c.Context(), c.Get("Origin")) {
			return problem(403, "invalidOrigin", "Request origin does not match Planee")
		}
	}
	return c.Next()
}

type codedProblem struct {
	code  string
	cause *fiber.Error
}

func (p *codedProblem) Error() string { return p.cause.Error() }
func (p *codedProblem) Unwrap() error { return p.cause }

func problem(status int, code, message string) error {
	return &codedProblem{code: code, cause: fiber.NewError(status, message)}
}

func problemResponse(c fiber.Ctx, err error) error {
	status, title, code := 500, "Something went wrong", "generic"
	var coded *codedProblem
	var httpErr *fiber.Error
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &coded):
		status, title, code = coded.cause.Code, coded.cause.Message, coded.code
	case errors.As(err, &httpErr):
		status, title = httpErr.Code, httpErr.Message
		switch status {
		case 400:
			code = "invalidBody"
		case 401:
			code = "signInRequired"
		case 403:
			code = "forbidden"
		case 404:
			code = "notFound"
		case 413:
			code = "requestTooLarge"
		case 415:
			code = "jsonRequired"
		case 429:
			code = "rateLimited"
		}
	case errors.Is(err, pgx.ErrNoRows):
		status, title, code = 404, "Not found", "notFound"
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		status, title, code = 409, "A record already exists", "duplicate"
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		status, title, code = 409, "A related record changed. Refresh and try again.", "relatedChanged"
	default:
		slog.Error("request failed", "method", c.Method(), "route", c.Route().Path, "error", err)
	}
	return c.Status(status).JSON(fiber.Map{"type": "about:blank", "title": title, "status": status, "code": code}, "application/problem+json")
}

func input(c fiber.Ctx, dst any) error {
	if c.Locals(agentMutationKey) != nil {
		return agentInput(c, dst)
	}
	if !c.Is("json") {
		return problem(415, "jsonRequired", "Send a JSON request")
	}
	if err := c.Bind().JSON(dst); err != nil {
		return problem(400, "invalidBody", "Invalid request body")
	}
	return nil
}

func (a *App) tx(ctx context.Context, work func(*db.Queries) error) error {
	for attempt := 0; ; attempt++ {
		err := a.txOnce(ctx, work)
		var pgErr *pgconn.PgError
		if attempt >= 2 || !errors.As(err, &pgErr) || (pgErr.Code != "40001" && pgErr.Code != "40P01") {
			return err
		}
	}
}

func (a *App) txOnce(ctx context.Context, work func(*db.Queries) error) error {
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if err := work(a.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func workspace(c fiber.Ctx) string        { return c.Params("workspace") }
func projectID(c fiber.Ctx) string        { return c.Params("project") }
func actor(c fiber.Ctx) db.SessionUserRow { return c.Locals("actor").(db.SessionUserRow) }

func (a *App) role(ctx context.Context, q *db.Queries, uid, wid, pid, action string) (string, error) {
	if pid == "" {
		access, err := q.WorkspaceAccess(ctx, db.WorkspaceAccessParams{WorkspaceID: wid, UserID: uid})
		if err != nil {
			return "", err
		}
		if access.Role != nil {
			ok, err := a.policy.Enforce(*access.Role, "workspace", action)
			if err != nil || ok {
				return *access.Role, err
			}
		}
		if access.PlatformAdmin {
			return a.enforceRole("platform_admin", "workspace", action)
		}
		if access.Role == nil {
			return "", pgx.ErrNoRows
		}
		return "", problem(403, "forbidden", "You do not have permission for this action")
	}
	_, role, err := a.projectAccess(ctx, q, uid, wid, pid, action)
	return role, err
}

func (a *App) projectAccess(ctx context.Context, q *db.Queries, uid, wid, pid, action string) (db.Project, string, error) {
	access, err := q.ProjectAccess(ctx, db.ProjectAccessParams{ProjectID: pid, WorkspaceID: wid, UserID: uid})
	if err != nil {
		return db.Project{}, "", err
	}
	role, err := a.enforceRole(access.Role, "project", action)
	return access.Project, role, err
}

func (a *App) enforceRole(role, scope, action string) (string, error) {
	ok, err := a.policy.Enforce(role, scope, action)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", problem(403, "forbidden", "You do not have permission for this action")
	}
	return role, nil
}

func (a *App) require(c fiber.Ctx, action string) (string, error) {
	return a.role(c.Context(), a.q, actor(c).ID, workspace(c), projectID(c), action)
}

func ptr[T any](value T) *T { return &value }
func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func projectURL(wid, pid string) string { return fmt.Sprintf("/w/%s/projects/%s", wid, pid) }

func changed(rows int64, err error) error {
	if err != nil {
		return err
	}
	if rows == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
