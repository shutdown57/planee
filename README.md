# Planee

Planee is an invitation-based project manager. Each project has Kanban, Gantt, List, and Chat. My Tasks shows assignments in the selected workspace. All my tasks combines assignments across workspaces.

## Run locally

You need Docker with Compose. From the repository root:

```sh
make dev
docker compose exec -T api planee bootstrap \
  -workspace "My workspace" -owner "owner@example.test"
```

Open the printed link to create the first account. The app is served at [http://127.0.0.1:4300](http://127.0.0.1:4300). Use the exact origin configured in `PUBLIC_ORIGIN`.

Create a project, invite a teammate to the workspace, and have them accept. Then open the project's **People** tab and send that teammate a project invitation. The local stack logs invitation and reset links when SMTP is unset. Keep development mode and its logs on your machine.

```sh
make logs    # API and proxy logs
make stop    # stop services and preserve PostgreSQL data
```

## Manage all workspaces as a Platform Admin

After the account has accepted an invitation and set its password, grant access from the Planee host:

```sh
docker compose exec -T api planee platform-admin grant --email "admin@example.com"
```

The account uses its existing password. Reload Planee to see the **Platform Admin** label and all workspaces in the workspace switcher. Use **Workspace settings** to manage the workspace, members, ownership, and access history. Private projects still require a project invitation, and direct messages are limited to their participants.

To revoke the global grant, run the same command with `revoke` in place of `grant`. It takes effect on the next API request. Existing workspace and project memberships keep their local permissions. The CLI records grant and revoke changes in the platform audit table.

## Sign in with a company account

A Platform Admin can add sign-in through an OpenID Connect provider: open the account menu and select **System settings**. The client secret is stored encrypted with `SETTINGS_KEY`, so keep that key when you move or restore a database. The same page holds the public address and trusted proxies. If a setting keeps people out, `planee settings reset` returns to the address in `PUBLIC_ORIGIN` without company sign-in or proxies. Passwords keep working beside it. See [company sign-in](docs/offline.md#company-sign-in) for the addresses to register and how accounts are connected.

## Connect coding agents

Use the [Planee agent setup guide](docs/agents.md) to connect Codex and Claude Code, link a repository to a project, and install the [Planee skill](skills/planee/SKILL.md).

## Components and data

- `api/` contains the Go Fiber app, Casbin policies, Goose SQL migrations, and sqlc queries. Its HTTP contract is in [OpenAPI](api/openapi.json).
- `web/` contains the Nuxt, shadcn-vue, and Tailwind client. Nuxt generates static assets, which Caddy serves alongside the API. DHTMLX Gantt Community Edition renders the timeline in the browser.
- PostgreSQL stores sessions, invitations, project memberships, tasks, notifications, and chat history. Valkey Pub/Sub wakes API instances when the PostgreSQL outbox is ready. A database reconciliation loop recovers unread events and messages if the broker is interrupted.
- Project dates are inclusive calendar dates. A finish-to-start conflict is flagged when a successor starts on or before its predecessor's finish. Edit the dates to resolve it. Kanban, Gantt, List, and My Tasks share task data.
- Aging work lists a project's in-progress and blocked tasks by elapsed time since the start of their current active period. Tasks already active when tracking began show an unknown age until they start a new period.

The same-origin browser API uses a secure session cookie under HTTPS. The notification stream is `GET /api/v1/events`. Load the inbox first, then pass its cursor as `after`. Reconnects send `Last-Event-ID`. The event types are `ready`, `notification`, `cursor`, `reset`, `limit`, and `session-ended`.

Chat connects to `/api/v1/chat/ws`. Send a `subscribe` frame with `conversation_id` and `after`. Send a `send` frame with `conversation_id`, `client_id`, and `body`. The server confirms subscription with `subscribed`, streams ordered `messages`, and returns an `ack` after commit. Reuse the same `client_id` on retry. Load history or recover a gap through `GET /api/v1/workspaces/{workspace}/chats/{chat}/messages` with `before` or `after`.

## Personal settings and language support

Open **Settings** from the account menu in the sidebar to choose Light, Dark or System and switch between English and Persian. Appearance starts in Light and your selections are saved in this browser. The language menu is also available in the workspace header and on sign-in, invitation and reset pages. The browser language sets the initial preference. A cookie remembers manual selections on that browser, and switching languages preserves the current URL. [Nuxt i18n language switching](https://i18n.nuxtjs.org/docs/guide/lang-switcher)

Persian uses right-to-left navigation, a bundled Vazirmatn font, Persian numerals, and the Solar Hijri calendar. Task and milestone forms convert the entered date to the same Gregorian ISO date used by the API. Invitation and password reset emails include both languages so recipients can use them before selecting a preference. [W3C guidance on right-to-left interfaces](https://www.w3.org/International/questions/qa-html-dir.html) · [DHTMLX Gantt RTL mode](https://docs.dhtmlx.com/gantt/guides/rtl-mode/)

Keep the English and Persian catalogs in [web/i18n/locales](web/i18n/locales) synchronized when adding UI copy. Use the API problem code for translated errors. The browser suite checks message keys and interpolation parameters in both catalogs.

Use the local shadcn-vue primitives for buttons, form controls, menus, dialogs, cards, feedback, and chat bubbles. The Kanban layout and drag operations, DHTMLX Gantt timeline, and Solar Hijri date conversion are application features composed with those primitives.

## In-app help

After signing in, open **Help** in Planee or visit `/help` on your instance. The English and Persian guides and their downloads require a valid session. See the [help coverage inventory](docs/help-coverage.md) when changing a user-facing workflow, role, or agent tool.

## Verify changes

```sh
cd web && npm ci && cd ..
make check
```

Run `make verify` for the full audit. It requires Docker Compose, Go, Node/npm, curl, sqlc, and govulncheck. The target installs the locked Chromium revision and uses an isolated Compose stack with disposable PostgreSQL databases for the fresh-install and migration-upgrade tests. It provisions the browser invitations, checks dependency advisories and production asset budgets, and fails if any Go or browser test is skipped. Browser failure traces are retained in `web/test-results/`. Set `PLANEE_VERIFY_PORT` to use a specific free loopback port.

For API integration tests, set `PLANEE_TEST_DATABASE_URL` to a disposable PostgreSQL 19 database that has already run the migrations, then run `cd api && go test -race ./...`. The test creates its own workspace data.
Set `PLANEE_TEST_UPGRADE_DATABASE_URL` to a second, empty disposable database to include the migration-upgrade test. Use fresh databases for each full run.

For the browser test, start the local stack, install Chromium with `cd web && npx playwright install chromium`, and run:

```sh
PLANEE_TEST_OWNER_LINK=$(docker compose exec -T api planee bootstrap \
  -workspace "Browser test" -owner "browser-test-$(date +%s)@example.test") \
  npm --prefix web run test:e2e
```

`PLANEE_TEST_ORIGIN` defaults to `http://127.0.0.1:4300`. Set it if using a different origin. Use a fresh owner invitation for every run. Set `PLANEE_TEST_FA_OWNER_LINK` to a second fresh owner invitation to include the Persian scheduling and RTL workflow. Set `PLANEE_TEST_AGENT_OWNER_LINK` to another fresh owner invitation to include the agent provisioning and project access workflow. Set `PLANEE_TEST_HELP_OWNER_LINK` to a fresh owner invitation to include signed-in Help Center and session revocation checks.

Set `PLANEE_TEST_AGING_OWNER_LINK` to a fresh owner invitation to test Aging work in English and Persian.

To test workspace settings for every role, set `PLANEE_TEST_ADMIN_OWNER_LINK` and `PLANEE_TEST_PLATFORM_ADMIN_LINK` to fresh owner invitations in two workspaces. Set `PLANEE_TEST_PLATFORM_ADMIN_EMAIL` to the second invitation's address and `PLANEE_TEST_PLATFORM_ADMIN_COMMAND` to `docker compose exec -T api planee platform-admin`.

To verify My Tasks across workspaces, set `PLANEE_TEST_TASKS_HALLMARK_LINK` and `PLANEE_TEST_TASKS_WORKSPACE_LINK` to fresh owner invitations for the same email address in workspaces named **Hallmark visual baseline** and **My workspace**.

## Offline deployment

`make bundle` builds one `dist/planee-VERSION.tar` with everything a server needs to install or update Planee without internet access. See [the offline deployment guide](docs/offline.md).

## Pilot deployment

Set `PLANEE_DEV=0`, configure the public HTTPS origin and SMTP with STARTTLS, and set a managed database password. The local Compose profile binds to loopback. For a public server, point the domain's DNS records at it, open ports 80 and 443, and start the production profile:

```sh
docker compose -f compose.yaml -f deployments/compose.production.yaml up --build -d
```

Set `SETTINGS_KEY` to the output of `openssl rand -hex 32` first. Caddy gets and renews the certificate for `PUBLIC_ORIGIN` and keeps it in the `caddy-data` volume. The migration runs before the API starts.

Sign-in, reset and invitation limits count each visitor by the address Caddy sees: 20 failed attempts a minute per IPv4 address or IPv6 /64 network. After 20 failed passwords in 15 minutes, an account's password checks pause until the window ends or its password is reset. Keep the API port unpublished. If you put a CDN or another proxy in front of Caddy, enter its address ranges under **System settings** → **Proxy in front of Planee**, or its visitors will share one limit. The counts are kept in API memory, so a restart clears them and each API instance counts separately.

The API exposes internal `/healthz`, `/readyz`, and `/metrics` endpoints. The reverse proxy forwards the health endpoints. Keep metrics on the internal network. Monitor SSE and chat connections, rejected connections, blocked sign-in attempts (`planee_auth_blocked_total`), and the age and depth of the outbox. Back up PostgreSQL and verify a restore in an isolated database before inviting pilot users. Set up SMTP and test real delivery before the pilot. Without SMTP, the person who sends an invitation gets its link to share, and `planee password-reset --email` prints reset links.

When upgrading to migration 00004, stop the old API before migrating and start the updated API afterward. The migration takes a snapshot for work-item history, and the updated API records subsequent transitions.
