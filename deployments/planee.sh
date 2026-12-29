#!/usr/bin/env bash
# Installs, updates and recovers Planee on a server without internet access. Shipped in the offline bundle.
set -euo pipefail
umask 077

here=$(cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")" && pwd)
root=/opt/planee
env_file=$root/.env
journal=$root/unfinished # names the backup to return to if a change was interrupted
previous=$root/previous  # names the backup that `rollback` returns to

stopped=0

# Functions that change data check every step themselves: Bash ignores `set -e` inside conditions.
# They also return an explicit status, because a plain `return` in the exit handler repeats the earlier failure.
say() { printf '%s\n' "$*" || true; } # a lost SSH connection must not stop an update
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

usage() {
    cat <<'EOF'
Usage: sudo ./planee.sh COMMAND

  deploy [ADDRESS]     Install Planee, or update it to the version in this bundle.
                       The address people open, an IPv4 address or a domain name without
                       https://, is required the first time. Pass a new one to change it.
  backup               Save the database and the certificate authority.
  rollback [BACKUP]    Return to the version and data from before the last update,
                       or to a backup directory you name.
  status               Show the version and the state of each service.
  logs [SERVICE]       Follow the logs.
  admin ARGUMENTS      Run an administration command, for example:
                         admin bootstrap -workspace "My team" -owner me@example.com
                         admin password-reset --email person@example.com
                         admin platform-admin grant --email me@example.com
                         admin settings reset
EOF
}

# compose RELEASE ARGUMENTS...
compose() {
    local release=$1
    shift
    env -u PLANEE_IP -u POSTGRES_PASSWORD -u COMPOSE_FILE -u COMPOSE_PROFILES -u SMTP_ADDRESS -u SMTP_USER -u SMTP_PASSWORD -u MAIL_FROM \
        -u SETTINGS_KEY \
        PLANEE_VERSION="$(<"$release/VERSION")" docker compose --project-name planee --env-file "$env_file" \
        --project-directory "$release" -f "$release/compose.yaml" -f "$release/compose.offline.yaml" "$@"
}

current() { readlink -f "$root/current"; }
setting() { sed -n "s/^$1=//p" "$env_file"; }
postgres_major() { sed -n 's/^ *image: postgres:\([0-9]*\).*/\1/p' "$1/compose.yaml"; }

# Accepts an IPv4 address or a lowercase domain name.
valid_address() {
    if [[ $1 =~ [a-z] ]]; then
        (( ${#1} <= 253 )) && [[ $1 =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])$ ]]
        return
    fi
    [[ $1 =~ ^([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})\.([0-9]{1,3})$ ]] || return 1
    local part
    for part in "${BASH_REMATCH[@]:1}"; do
        [[ $part == 0 || $part != 0* ]] && (( part <= 255 )) || return 1
    done
}

install_docker() {
    if command -v docker >/dev/null; then
        docker compose version >/dev/null 2>&1 || die 'Docker is installed without the Compose plugin. Install docker-compose-plugin, or remove Docker so this script can install both.'
    else
        # shellcheck disable=SC1091
        [[ $(. /etc/os-release && printf '%s %s' "$ID" "$VERSION_ID") == 'ubuntu 24.04' ]] ||
            die 'The bundled Docker packages are for Ubuntu 24.04. Install Docker with the Compose plugin first.'
        say 'Installing Docker from the bundle...'
        # Keep any package that is already the same or newer on this server.
        DEBIAN_FRONTEND=noninteractive dpkg --install --skip-same-version --refuse-downgrade "$here"/docker/*.deb
    fi
    docker info >/dev/null 2>&1 || systemctl enable --now docker || true
    docker info >/dev/null 2>&1 || die 'Docker is not running. Check: journalctl -u docker
If this server is a Proxmox LXC container, enable "nesting" and "keyctl" under Options > Features on the Proxmox host and restart it.'
}

free_bytes() { df --output=avail -B1 "$1" | tail -n 1; }

check_space() {
    local needed docker_root database=0
    docker_root=$(docker info --format '{{.DockerRootDir}}')
    needed=$(( $(stat -c %s "$here/images.tar.gz") * 4 ))
    if [[ -e $root/current ]]; then
        database=$(compose "$(current)" exec -T postgres psql -U planee -d planee -Atc "SELECT pg_database_size('planee')" 2>/dev/null) || database=0
    fi
    (( $(free_bytes "$docker_root") > needed + database * 2 && $(free_bytes "$root") > database )) ||
        die "Not enough free disk space. Free at least $(( (needed + database * 3) / 1000000 )) MB."
}

# Starts a release and exports its root certificate. The site opens only after the API is ready.
start() {
    local release=$1 attempt ip
    ip=$(setting PLANEE_IP)
    compose "$release" up --detach --no-build --pull never --wait --wait-timeout 600 api || return 1
    for attempt in {1..60}; do
        if compose "$release" run --rm --no-deps -T --entrypoint wget web -q -T 3 -O /dev/null http://api:8080/readyz 2>/dev/null; then break; fi
        if (( attempt == 60 )); then
            compose "$release" logs --tail 40 migrate api >&2
            say 'The API did not become ready.' >&2
            return 1
        fi
        sleep 2
    done
    compose "$release" up --detach --no-build --pull never --no-deps --wait --wait-timeout 120 web || return 1
    for attempt in {1..30}; do
        if compose "$release" exec -T web test -s "/data/caddy/certificates/local/$ip/$ip.crt"; then
            compose "$release" exec -T web cat /data/caddy/pki/authorities/local/root.crt > "$root/planee-root-ca.crt" || return 1
            chmod 755 "$root" || return 1
            chmod 644 "$root/planee-root-ca.crt" || return 1
            return 0
        fi
        sleep 1
    done
    compose "$release" logs --tail 40 web >&2
    say 'Caddy did not create the HTTPS certificate.' >&2
    return 1
}

# Saves the running release's data and prints the backup directory.
save() {
    local release backup partial
    release=$(current)
    backup=$root/backups/$(date -u +%Y%m%d-%H%M%S)-$1
    partial=$backup.partial
    mkdir -p "$partial" || return 1
    compose "$release" up --detach --no-build --pull never --wait --wait-timeout 300 postgres >&2 || return 1
    compose "$release" exec -T postgres pg_dump -U planee -d planee --format=custom > "$partial/database.dump" || return 1
    compose "$release" exec -T postgres pg_restore --list < "$partial/database.dump" >/dev/null || return 1
    compose "$release" run --rm --no-deps -T --entrypoint tar web -C /data/caddy -cf - pki > "$partial/certificates.tar" || return 1
    tar -tf "$partial/certificates.tar" | grep 'root\.key$' >/dev/null || return 1
    cp "$env_file" "$partial/env" || return 1
    cp "$release/VERSION" "$partial/VERSION" || return 1
    sync -f "$partial" || return 1
    mv "$partial" "$backup" || return 1
    printf '%s\n' "$backup"
}

# Puts back the version, database and certificate authority from a backup.
restore() {
    local backup=$1 release
    release=$root/releases/$(<"$backup/VERSION")
    compose "$release" stop web api migrate || return 1
    compose "$release" up --detach --no-build --pull never --wait --wait-timeout 300 postgres || return 1
    # Restore beside the live database, so a damaged backup cannot destroy it.
    compose "$release" exec -T postgres dropdb -U planee --if-exists --force planee_restore || return 1
    compose "$release" exec -T postgres createdb -U planee planee_restore || return 1
    compose "$release" exec -T postgres pg_restore -U planee -d planee_restore --exit-on-error < "$backup/database.dump" || return 1
    compose "$release" exec -T postgres dropdb -U planee --if-exists --force planee || return 1
    compose "$release" exec -T postgres psql -U planee -d postgres -qc 'ALTER DATABASE planee_restore RENAME TO planee' || return 1
    compose "$release" run --rm --no-deps -T --entrypoint sh web -c 'rm -rf /data/caddy/pki /data/caddy/certificates/local && mkdir -p /data/caddy && tar -C /data/caddy -xf -' < "$backup/certificates.tar" || return 1
    ln -sfn "$release" "$root/current" || return 1
    start "$release"
}

# Also covers a server that lost power during a change: the next command finds the journal.
recover() {
    local backup
    backup=$(<"$journal")
    say "Restoring the previous version and data from $backup ..." >&2
    cp "$backup/env" "$env_file" || return 1
    restore "$backup" || return 1
    rm -f "$journal"
    say 'The previous version is running again.' >&2
}

on_failure() {
    local status=$?
    trap - EXIT
    if [[ -e $journal ]]; then
        say 'The change failed.' >&2
        recover || say "Automatic recovery failed. Your data is safe in $(<"$journal"). Fix the problem above and run: sudo planee recover" >&2
    elif (( stopped )); then
        say 'Nothing was changed. Starting Planee again...' >&2
        start "$(current)" || say 'Planee did not start. Check: sudo planee logs' >&2
    fi
    (( status )) || status=1
    exit "$status"
}

prune() {
    local release version keep protected='' entry
    keep=" $(<"$root/current/VERSION") "
    if [[ -e $previous ]]; then
        protected=$(<"$previous")
        keep+="$(<"$protected/VERSION") "
    fi
    find "$root/backups" -mindepth 1 -maxdepth 1 -name '*.partial' -exec rm -rf -- {} +
    find "$root/backups" -mindepth 1 -maxdepth 1 -type d | sort -r | tail -n +6 | while read -r entry; do
        [[ $entry == "$protected" ]] || rm -rf -- "$entry"
    done
    for release in "$root"/releases/*; do
        version=${release##*/}
        [[ $keep == *" $version "* ]] && continue
        docker image rm "planee-api:$version" "planee-web:$version" >/dev/null 2>&1 || true
        rm -rf -- "$release"
    done
}

settings_key_note='# Encrypts secrets saved on the System settings page. With another key, enter those secrets again.'
random_key() { od -An -v -N32 -tx1 /dev/urandom | tr -d ' \n'; }

write_env() {
    local ip=$1 password=$2 key=$3
    if [[ -e $env_file ]]; then
        sed -i "s/^PLANEE_IP=.*/PLANEE_IP=$ip/" "$env_file"
        # Installations from before the System settings page have no key yet.
        [[ -n $(setting SETTINGS_KEY) ]] || printf '\n%s\nSETTINGS_KEY=%s\n' "$settings_key_note" "$key" >> "$env_file"
        return 0
    fi
    cat > "$env_file.new" <<EOF
# The IPv4 address or domain name of this installation, which always works. To change it, run "sudo planee deploy NEW_ADDRESS".
# Platform Admins can add a public address on the System settings page.
PLANEE_IP=$ip
# Set when the database was created. Changing it here does not change the database.
POSTGRES_PASSWORD=$password
$settings_key_note
SETTINGS_KEY=$key

# Optional mail server with STARTTLS. Put values that contain $ in single quotes. Run "sudo planee deploy" after changing these.
# SMTP_ADDRESS=mail.example.com:587
# SMTP_USER=
# SMTP_PASSWORD=
# MAIL_FROM=planee@example.com
EOF
    mv "$env_file.new" "$env_file"
}

deploy() {
    local ip=${1:-} version release backup='' port
    [[ $(uname -m) == x86_64 ]] || die 'This bundle is for 64-bit Intel and AMD servers.'
    version=$(<"$here/VERSION")
    release=$root/releases/$version
    if [[ $here != "$release" ]]; then
        say 'Checking the bundle...'
        (cd "$here" && sha256sum --check --quiet --strict SHA256SUMS) || die 'The bundle is damaged. Copy it to the server again.'
    fi
    if [[ -z $ip && -e $env_file ]]; then ip=$(setting PLANEE_IP); fi
    [[ -n $ip ]] || die 'Give the address people will use: sudo ./planee.sh deploy 192.0.2.10'
    valid_address "$ip" || die "$ip is not an IPv4 address or a lowercase domain name."

    [[ $here == "$release" ]] || install_docker
    if [[ -e $root/current ]]; then
        [[ $(postgres_major "$here") == "$(postgres_major "$(current)")" ]] ||
            die 'This bundle has a different PostgreSQL major version. That upgrade needs a manual data migration.'
    else
        if [[ ! -e $env_file ]] && docker volume inspect planee_postgres-data >/dev/null 2>&1; then
            die "A Planee database already exists, but $env_file with its password is missing. Restore that file first."
        fi
        for port in 80 443; do
            [[ -z $(ss -Hltn "sport = :$port") || -n $(docker ps -q --filter name=planee-web --filter "publish=$port") ]] || die "Port $port is already in use on this server."
        done
    fi

    if [[ $here != "$release" ]]; then
        check_space
        say 'Loading images...'
        docker load --quiet --input "$here/images.tar.gz"
        docker run --rm --pull never --network none --entrypoint true "planee-web:$version" ||
            die 'Docker cannot run containers here. If this server is a Proxmox LXC container, enable "nesting" and "keyctl" under Options > Features on the Proxmox host and restart it.'
    fi
    if [[ ! -d $release ]]; then
        mkdir -p "$release.partial"
        cp "$here"/{VERSION,compose.yaml,compose.offline.yaml,planee.sh} "$release.partial/"
        chmod 700 "$release.partial/planee.sh"
        mv "$release.partial" "$release"
    fi

    trap on_failure EXIT
    if [[ -e $root/current ]]; then
        say 'Saving a backup. Planee is unavailable until the update finishes...'
        stopped=1
        compose "$(current)" stop web api
        backup=$(save update)
        printf '%s\n' "$backup" > "$journal"
    fi
    write_env "$ip" "$(random_key)" "$(random_key)"
    say "Starting Planee $version..."
    start "$release"
    if [[ -n $backup && $(<"$backup/VERSION") != "$version" ]]; then printf '%s\n' "$backup" > "$previous"; fi
    ln -sfn "$release" "$root/current"
    rm -f "$journal"
    trap - EXIT

    ln -sfn "$root/current/planee.sh" /usr/local/bin/planee
    prune
    say "Planee $version is running at https://$ip"
    say "Install $root/planee-root-ca.crt once on each device to remove the browser warning."
    [[ -n $backup ]] || say 'Create the first account: sudo planee admin bootstrap -workspace "My team" -owner me@example.com'
}

rollback() {
    local backup=${1:-} answer
    if [[ -z $backup ]]; then
        [[ -e $previous ]] || die "There is no update to undo. To return to a backup, name one from $root/backups."
        backup=$(<"$previous")
    fi
    backup=$(readlink -f "$backup")
    [[ -s $backup/database.dump && -s $backup/VERSION ]] || die "$backup is not a Planee backup."
    [[ -d $root/releases/$(<"$backup/VERSION") ]] || die "Deploy the bundle for version $(<"$backup/VERSION") first."
    say "This returns Planee to version $(<"$backup/VERSION") with the data from ${backup##*/}."
    say 'Everything added or changed since then disappears from Planee. The current data is saved as a backup first.'
    read -rp 'Type "rollback" to continue: ' answer
    [[ $answer == rollback ]] || die 'Nothing was changed.'
    trap on_failure EXIT
    stopped=1
    compose "$(current)" stop web api
    save before-rollback > "$journal.new"
    mv "$journal.new" "$journal"
    restore "$backup"
    rm -f "$journal" "$previous"
    trap - EXIT
    say "Planee $(<"$backup/VERSION") is running again."
}

command=${1:-help}
shift || true
case $command in
    deploy | backup | rollback | recover | status | logs | admin) ;;
    help | -h | --help) usage; exit ;;
    *) usage >&2; exit 2 ;;
esac
(( EUID == 0 )) || die "Run this with sudo: sudo $0 $command"
trap 'exit 130' INT
trap 'exit 143' TERM
trap '' HUP

mkdir -p "$root/releases" "$root/backups"
if [[ $command != deploy ]]; then [[ -e $root/current ]] || die 'Planee is not installed yet. Run deploy first.'; fi
case $command in
    deploy | backup | rollback | recover)
        exec 9> "$root/.lock"
        flock -n 9 || die 'Another Planee command is running.'
        if [[ -e $journal ]]; then
            say 'An earlier change did not finish.'
            recover || die "Recovery failed. Your data is safe in $(<"$journal")."
        fi
        ;;
esac
case $command in
    deploy) deploy "$@" ;;
    backup) backup=$(save manual); prune; say "Saved $backup. Copy it to another machine." ;;
    rollback) rollback "$@" ;;
    recover) say 'Nothing left to recover.' ;;
    status) say "Version $(<"$root/current/VERSION") at https://$(setting PLANEE_IP)"; compose "$(current)" ps --all ;;
    logs) compose "$(current)" logs --follow --tail 100 "$@" ;;
    admin) compose "$(current)" exec -T api planee "$@" ;;
esac
