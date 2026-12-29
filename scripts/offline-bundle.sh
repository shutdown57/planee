#!/usr/bin/env bash
# Builds dist/planee-VERSION.tar: everything a server without internet access needs to install or update Planee.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

platform=linux/amd64
server_os=ubuntu:24.04
codename=noble

for tool in docker git curl sha256sum gzip; do
    command -v "$tool" >/dev/null || { printf 'Missing tool: %s\n' "$tool" >&2; exit 1; }
done

version=$(date -u +%Y%m%d-%H%M%S)-$(git rev-parse --short HEAD)
if [[ -n $(git status --porcelain) ]]; then version+=-dirty; fi
name=planee-$version
mkdir -p dist
stage=$(mktemp -d dist/.bundle.XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
bundle=$stage/$name
mkdir -p "$bundle/docker"

docker build --platform "$platform" --tag "planee-api:$version" api
docker build --platform "$platform" --tag "planee-web:$version" --file deployments/web.Dockerfile .

# The server and its visitors may have no internet, so pages must not load anything from another host.
mkdir "$stage/site"
docker run --rm --platform "$platform" --network none --entrypoint tar "planee-web:$version" -cf - /srv /opt/planee | tar -C "$stage/site" -xf -
external=0
grep -rnoE --include='*.css' --include='*.html' "(url\(|@import +|(src|href)=)[\"']?(https?:)?//[^\"') ]+" "$stage/site" || external=$?
if (( external != 1 )); then
    printf 'The web app must not load the external files above.\n' >&2
    exit 1
fi

cp compose.yaml deployments/compose.offline.yaml deployments/planee.sh "$bundle/"
cp docs/offline.md "$bundle/README.md"
printf '%s\n' "$version" > "$bundle/VERSION"
chmod 755 "$bundle/planee.sh"

mapfile -t images < <(PLANEE_VERSION=$version PLANEE_IP=192.0.2.1 POSTGRES_PASSWORD=unused SETTINGS_KEY=unused \
    docker compose --env-file /dev/null -f compose.yaml -f deployments/compose.offline.yaml config --images | sort -u)
for image in "${images[@]}"; do
    case $image in
        planee-*) ;;
        *) docker pull --quiet --platform "$platform" "$image" ;;
    esac
done
printf 'Saving images: %s\n' "${images[*]}"
docker save --platform "$platform" "${images[@]}" | gzip > "$bundle/images.tar.gz"
# The bundle has them now. Docker's build cache keeps the next build fast.
docker image rm "planee-api:$version" "planee-web:$version" >/dev/null

# Docker is only installed on a new server, so packages up to 30 days old can be reused.
packages=dist/docker-$codename
if [[ -z $(find "$packages" -maxdepth 0 -mtime -30 2>/dev/null) ]]; then
    rm -rf -- "$packages"
    mkdir "$stage/packages"
    curl -fsSL "https://download.docker.com/linux/ubuntu/gpg" -o "$stage/docker.asc"
    chmod 644 "$stage/docker.asc"
    docker run --rm --platform "$platform" -v "$PWD/$stage/packages:/packages" -v "$PWD/$stage/docker.asc:/etc/apt/keyrings/docker.asc:ro" \
        -e "CODENAME=$codename" -e "OWNER=$(id -u):$(id -g)" "$server_os" bash -euc '
            export DEBIAN_FRONTEND=noninteractive
            apt-get update -qq
            apt-get install -qq -y --no-install-recommends ca-certificates >/dev/null
            echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $CODENAME stable" > /etc/apt/sources.list.d/docker.list
            apt-get update -qq
            rm -f /var/cache/apt/archives/*.deb
            apt-get install -qq -y --download-only --no-install-recommends docker-ce docker-ce-cli containerd.io docker-compose-plugin
            cp /var/cache/apt/archives/*.deb /packages/
            chown -R "$OWNER" /packages'
    mv "$stage/packages" "$packages"
fi
cp "$packages"/*.deb "$bundle/docker/"

(cd "$bundle" && find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS)
tar -C "$stage" --owner=0 --group=0 -cf "dist/$name.tar" "$name"
(cd dist && sha256sum "$name.tar" > "$name.tar.sha256")
printf "\nCreated dist/%s.tar (%s) and its .sha256 file.\n" "$name" "$(du -h "dist/$name.tar" | cut -f1)"
