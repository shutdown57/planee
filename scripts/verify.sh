#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

scratch=$(mktemp -d)
project="planee-verify-$$-${scratch##*.}"
project=${project,,}
started=0
compose=(docker compose --env-file /dev/null --project-name "$project" -f compose.yaml -f "$scratch/compose.yaml")
cleanup() {
    if (( started )); then
        "${compose[@]}" down --volumes --rmi local >/dev/null || true
        docker image rm "$project-api" >/dev/null 2>&1 || true
    fi
    rm -rf -- "$scratch"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

for tool in docker go sqlc govulncheck npm node curl; do
    command -v "$tool" >/dev/null || { printf 'Missing verification tool: %s\n' "$tool" >&2; exit 1; }
done

# Use a separate loopback port, Compose project, database volume and API image tag.
export PLANEE_PORT=${PLANEE_VERIFY_PORT:-$(node -e '
    const server = require("node:net").createServer();
    server.listen(0, "127.0.0.1", () => { console.log(server.address().port); server.close() });
')}
export PUBLIC_ORIGIN="http://127.0.0.1:$PLANEE_PORT" PLANEE_DEV=1
export POSTGRES_PASSWORD="verify-$$-${scratch##*.}"
export SMTP_ADDRESS= SMTP_USER= SMTP_PASSWORD= MAIL_FROM=
unset SETTINGS_KEY
unset NO_COLOR PLANEE_TEST_CHROMIUM
cat > "$scratch/compose.yaml" <<EOF
services:
  postgres:
    ports:
      - "127.0.0.1::5432"
  api:
    image: $project-api
  migrate:
    image: $project-api
EOF

check_warnings() {
    local log=$1
    shift
    "$@" 2>&1 | tee "$log"
    if grep -Ei '(^|[[:space:]])warn([[:space:]]|$)|\[warn\]|\(node:[0-9]+\) .*warning:' "$log"; then
        printf 'Unexpected warnings from %s.\n' "$*" >&2
        exit 1
    fi
}

check_warnings "$scratch/install.log" npm --prefix web ci --no-audit --no-fund
npm --prefix web exec -- playwright install --only-shell chromium
npm --prefix web run typecheck
npm --prefix web run test:help
check_warnings "$scratch/build.log" npm --prefix web run build
npm --prefix web run test:help -- --build
npm --prefix web audit

(
    cd api
    sqlc diff
    go vet ./...
    govulncheck ./...
)

started=1
"${compose[@]}" up --build --detach
for attempt in {1..60}; do
    if curl -fsS --max-time 2 "$PUBLIC_ORIGIN/readyz" >/dev/null 2>&1; then break; fi
    if (( attempt == 60 )); then
        "${compose[@]}" ps --all
        printf 'The disposable test stack did not become ready.\n' >&2
        exit 1
    fi
    sleep 1
done
"${compose[@]}" exec -T web caddy validate --config /etc/caddy/Caddyfile
"${compose[@]}" exec -T postgres createdb --username planee planee_upgrade
db_host=$("${compose[@]}" port postgres 5432)
export PLANEE_TEST_DATABASE_URL="postgres://planee:$POSTGRES_PASSWORD@$db_host/planee?sslmode=disable"
export PLANEE_TEST_UPGRADE_DATABASE_URL="postgres://planee:$POSTGRES_PASSWORD@$db_host/planee_upgrade?sslmode=disable"
(
    cd api
    go test -race -count=1 -v ./...
) 2>&1 | sed '/ INFO development email /d' | tee "$scratch/go-tests.log"
if grep -F -- '--- SKIP:' "$scratch/go-tests.log"; then
    printf 'The full Go suite must run without skips.\n' >&2
    exit 1
fi

invite() {
    local variable=$1 workspace=$2 email=$3 link
    if ! link=$("${compose[@]}" exec -T api planee bootstrap -workspace "$workspace" -owner "$email" 2>"$scratch/bootstrap.log"); then
        printf 'Could not create an invitation for %s.\n' "$variable" >&2
        exit 1
    fi
    if [[ $link != "$PUBLIC_ORIGIN/invite#"?* ]]; then
        printf 'Missing or invalid invitation for %s.\n' "$variable" >&2
        exit 1
    fi
    export "$variable=$link"
}
invite PLANEE_TEST_OWNER_LINK 'Browser test' browser@example.test
invite PLANEE_TEST_FA_OWNER_LINK 'Persian browser test' persian@example.test
invite PLANEE_TEST_AGENT_OWNER_LINK 'Agent browser test' agent@example.test
invite PLANEE_TEST_HELP_OWNER_LINK 'Help browser test' help@example.test
invite PLANEE_TEST_AGING_OWNER_LINK 'Aging browser test' aging@example.test
invite PLANEE_TEST_TASKS_HALLMARK_LINK 'Hallmark visual baseline' assignments@example.test
invite PLANEE_TEST_TASKS_WORKSPACE_LINK 'My workspace' assignments@example.test
invite PLANEE_TEST_ADMIN_OWNER_LINK 'Admin browser test' admin-owner@example.test
invite PLANEE_TEST_PLATFORM_ADMIN_LINK 'Platform admin browser test' platform-admin@example.test
invite PLANEE_TEST_ATTACHMENTS_LINK 'Attachments browser test' attachments@example.test
invite PLANEE_TEST_USERS_ADMIN_LINK 'User management test' users-admin@example.test
export PLANEE_TEST_USERS_ADMIN_EMAIL=users-admin@example.test
export PLANEE_TEST_PLATFORM_ADMIN_EMAIL=platform-admin@example.test
export PLANEE_TEST_PLATFORM_ADMIN_COMMAND="${compose[*]} exec -T api planee platform-admin"

export PLANEE_TEST_ORIGIN=$PUBLIC_ORIGIN
export PLANEE_TEST_VERIFY_ASSETS=1
export PLAYWRIGHT_JSON_OUTPUT_FILE="$scratch/browser-results.json"
npm --prefix web run test:e2e -- --reporter=list,json
node -e '
    const { stats } = require(process.argv[1]);
    if (stats.skipped || stats.flaky || !stats.expected) {
        console.error("The full browser suite must run without skips or flaky results.", stats);
        process.exit(1);
    }
' "$PLAYWRIGHT_JSON_OUTPUT_FILE"

# A visitor cannot escape the sign-in limit with a forged address, and another visitor is not affected by it.
sign_in='{"email":"limit@example.test","password":"wrong password for limit"}'
for attempt in {1..21}; do
    limited=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' -H "Origin: $PUBLIC_ORIGIN" -H 'Content-Type: application/json' \
        -H "X-Forwarded-For: 203.0.113.$attempt" -d "${sign_in/limit@/limit$attempt@}" "$PUBLIC_ORIGIN/api/v1/auth/login")
done
other=$("${compose[@]}" exec -T valkey bash -c 'exec 3<>/dev/tcp/web/8080; printf "POST /api/v1/auth/login HTTP/1.1\r\nHost: web\r\nOrigin: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s" "$1" "${#2}" "$2" >&3; head -n 1 <&3' _ "$PUBLIC_ORIGIN" "$sign_in")
if [[ $limited != 429 || $other != *' 401 '* ]]; then
    printf 'Unexpected sign-in limits: repeated visitor got %s, another visitor got %s.\n' "$limited" "$other" >&2
    exit 1
fi

# Caddy checks the sign-in before it passes on a large upload, and keeps the small limit for everything else.
head -c 9000000 /dev/zero > "$scratch/upload"
project_path="$PUBLIC_ORIGIN/api/v1/workspaces/w/projects/p/tasks"
agent_path="$PUBLIC_ORIGIN/api/v1/agent/workspaces/w/projects/p/tasks"
check_upload() {
    local status
    status=$(curl -sS --max-time 20 -o /dev/null -w '%{http_code}' -H "Origin: $PUBLIC_ORIGIN" --data-binary "@$scratch/upload" "$1")
    if [[ $status != "$2" ]]; then
        printf 'Unexpected status for a large request to %s: got %s, want %s.\n' "$1" "$status" "$2" >&2
        exit 1
    fi
}
check_upload "$project_path/t/attachments" 401
check_upload "$agent_path/t/attachments" 401
check_upload "$project_path" 413

# With the API down, pages must still load and API calls must return the error format the app reads.
"${compose[@]}" stop api
check_outage() {
    local path=$1 status=$2 text=$3
    if [[ $(curl -sS --max-time 10 -o "$scratch/outage" -w '%{http_code}' "$PUBLIC_ORIGIN$path") != "$status" ]] || ! grep -qF -- "$text" "$scratch/outage"; then
        printf 'Unexpected response from %s while the API is down.\n' "$path" >&2
        exit 1
    fi
}
check_outage /login 200 '<div id="__nuxt">'
check_outage /api/v1/auth/me 502 '"code":"serviceUnavailable"'
check_outage /help 502 '<div id="__nuxt">'

# Browsers send no server name for an IP address. An installation on one must open even while the API is down.
"${compose[@]}" run --rm --detach --no-deps --name "$project-ip" --publish 127.0.0.1::443 -e SITE_ADDRESS=https://192.0.2.1 \
    -e CADDY_GLOBAL_OPTIONS=$'default_sni 192.0.2.1\nlocal_certs' web >/dev/null
address=$(docker port "$project-ip" 443/tcp)
if ! curl -kfsS --retry 10 --retry-delay 1 --retry-all-errors --max-time 10 -o /dev/null "https://$address/login"; then
    docker logs "$project-ip" >&2
    docker stop --time 2 "$project-ip" >/dev/null
    printf 'The installation address does not open over HTTPS.\n' >&2
    exit 1
fi
docker stop --time 2 "$project-ip" >/dev/null
