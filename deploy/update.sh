#!/usr/bin/env bash
# Put Callback on a server that runs Fold's deploy, or update it there, in one command from your own computer:
#   CALLBACK_HOST=jobs.example.com bash deploy/update.sh ubuntu@server      (SSH_KEY=~/.ssh/key picks the key)
# CALLBACK_SCAN_SINCE=2024-12-01 on the first run sets how far back Gmail is read (it's also in the app's Settings).
# It builds the committed code here (the web app, then one Linux binary), because compiling on a 1 GB server is slow
# and can run out of memory. The server only wraps the binary in a tiny image. Data stays in the "callback_data"
# volume; the files it replaced stay in ~/callback.old. Fold's Caddy serves the site: this adds a file to
# /srv/caddy-sites and reloads it.
set -euo pipefail
target="${1:?usage: CALLBACK_HOST=jobs.example.com bash deploy/update.sh user@host}"
host="${CALLBACK_HOST:?set CALLBACK_HOST to the address the app is opened at, like jobs.example.com}"
scan="${CALLBACK_SCAN_SINCE:-}"
ssh_opts=(-o BatchMode=yes)
if [ -n "${SSH_KEY:-}" ]; then ssh_opts+=(-i "$SSH_KEY"); fi

cd "$(dirname "$0")/.."
rev="$(git rev-parse --short HEAD)"
if [ -n "$(git status --porcelain)" ]; then
  echo "note: uncommitted changes stay here; only commit $rev is built"
fi

arch="$(ssh "${ssh_opts[@]}" "$target" uname -m)"
case "$arch" in
  x86_64) goarch=amd64 ;;
  aarch64 | arm64) goarch=arm64 ;;
  *) echo "unknown server CPU: $arch"; exit 1 ;;
esac

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
git archive --format=tar HEAD | tar -x -C "$work"
echo "building $rev for linux/$goarch"
(cd "$work/web" && npm ci --no-audit --no-fund --loglevel=error && npm run build >/dev/null)
mkdir -p "$work/ship/out/data"
(cd "$work/server" && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -trimpath -ldflags "-s -w" \
  -o "$work/ship/out/callback" ./cmd/callback)
cp deploy/Dockerfile deploy/compose.yml "$work/ship/"
echo "$rev" > "$work/ship/REVISION"
cat > "$work/ship/callback.caddy" <<SITE
# Callback (written by its deploy/update.sh)
$host {
	encode zstd gzip
	header Strict-Transport-Security "max-age=31536000"
	reverse_proxy callback:8080
}
SITE

echo "sending to $target"
tar -c -C "$work/ship" . | ssh "${ssh_opts[@]}" "$target" 'rm -rf ~/callback.new && mkdir ~/callback.new && tar -x -C ~/callback.new'

# the steps below go over as one string, not on stdin: a command that reads stdin would eat them
ssh "${ssh_opts[@]}" "$target" "REV=$rev HOST=$host SCAN=$scan bash -c $(printf '%q' "$(cat <<'REMOTE'
set -euo pipefail
cd ~
test -f fold/deploy/compose.yml || { echo "no ~/fold/deploy: Callback uses Fold's Caddy, so deploy Fold first"; exit 1; }
sudo docker network inspect edge >/dev/null 2>&1 || { echo "no 'edge' network: update Fold first (its deploy makes it)"; exit 1; }
chmod 755 callback.new/out/callback
if [ -f callback/.env ]; then
  cp -p callback/.env callback.new/.env
else
  printf 'CALLBACK_HOST=%s\n' "$HOST" > callback.new/.env
  chmod 600 callback.new/.env
fi
if [ -n "$SCAN" ] && ! grep -q '^CALLBACK_SCAN_SINCE=' callback.new/.env; then
  printf 'CALLBACK_SCAN_SINCE=%s\n' "$SCAN" >> callback.new/.env
fi

sudo rm -rf callback.old
if [ -d callback ]; then mv callback callback.old; fi
mv callback.new callback
cd callback
echo "starting"
sudo docker compose up -d --build

sudo install -d -m 755 /srv/caddy-sites
sudo cp callback.caddy /srv/caddy-sites/callback.caddy
(cd ~/fold/deploy && sudo docker compose exec -T caddy caddy reload --config /etc/caddy/Caddyfile --adapter caddyfile </dev/null)

app="$(sudo docker compose ps -q callback)"
for _ in $(seq 1 45); do
  if [ "$(sudo docker inspect -f '{{.State.Health.Status}}' "$app")" = healthy ]; then
    sudo docker image prune -f >/dev/null
    echo "Callback $REV is running at https://$HOST"
    code="$(sudo docker compose logs callback 2>/dev/null | grep -o 'code=[A-Za-z0-9_-]*' | tail -1 | cut -d= -f2 || true)"
    if [ -n "$code" ]; then echo "no passkey yet: open the site and use the set-up code $code"; fi
    exit 0
  fi
  sleep 2
done
echo "not healthy after 90 seconds: cd ~/callback && sudo docker compose logs (the old files are in ~/callback.old)"
exit 1
REMOTE
)")"
