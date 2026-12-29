#!/usr/bin/env bash
# Runs a throwaway daemon for poking at the real web UI (by hand or with a browser agent) without
# touching the real installation:
#   - HOME points at .sandbox/home, so ~/.autoAnimeDownloader is a scratch copy, wiped on
#     every start (config, state, torrents, daemon.log all live there). .sandbox/reports/ is the
#     one thing kept: the screenshots and videos a browser check leaves for the developer
#   - its own port (SANDBOX_PORT, default 8092), so it runs next to a real daemon on 8091
#   - AniList and Nyaa are the mocks in src/tests/mocks — no real network for the watch list or
#     the search, and the mock magnet is not a real torrent, so nothing is ever downloaded
#   - DISPLAY/WAYLAND_DISPLAY unset and AAD_DISABLE_TRAY=1 (macOS has no DISPLAY): no
#     tray icon, and no browser tab opened on the desktop
#   - AAD_DISABLE_DHT=1: the torrent client's DHT binds the fixed 7246/udp, so with it on a sandbox
#     and the user's real daemon fought over the port and the second one lost its torrent session
#   - a config.json is written before boot, so the first-boot onboarding is skipped
#   - SANDBOX_SEED=<dir> replays a real installation's shape instead (scripts/data-snapshot.py), and
#     SANDBOX_DAEMON_BIN=<file> runs that binary instead of building one (an older release, say),
#     and SANDBOX_ANILIST_SCENARIO=down makes the mock fail so the pass reads the seed's anilist_cache
#   - GitHub is a mock too (src/tests/mocks/github, latest = v99.0.0), and the daemon is built as
#     SANDBOX_VERSION (default 0.0.1) instead of "dev", which never checks: the update badge shows
#     up about two minutes after boot, when the first update check runs
# Runs in the foreground; Ctrl+C — or `kill "$(cat .sandbox/sandbox.pid)"` from another shell —
# stops the daemon and both mocks. From another shell it has to be TERM, not INT: a script started
# in the background with `&` inherits SIGINT as ignored, and a non-interactive bash can't trap it.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SANDBOX="$ROOT/.sandbox"
PORT="${SANDBOX_PORT:-8092}"
ANILIST_PORT="${SANDBOX_ANILIST_PORT:-18080}"
NYAA_PORT="${SANDBOX_NYAA_PORT:-18081}"
GITHUB_PORT="${SANDBOX_GITHUB_PORT:-18082}"
VERSION="${SANDBOX_VERSION:-0.0.1}"

for p in "$PORT" "$ANILIST_PORT" "$NYAA_PORT" "$GITHUB_PORT"; do
  if (exec 3<>"/dev/tcp/127.0.0.1/$p") 2>/dev/null; then
    echo "port $p is already in use — stop whatever holds it or set SANDBOX_PORT/SANDBOX_ANILIST_PORT/SANDBOX_NYAA_PORT/SANDBOX_GITHUB_PORT" >&2
    exit 1
  fi
done

mkdir -p "$SANDBOX"
find "$SANDBOX" -mindepth 1 -maxdepth 1 ! -name reports -exec rm -rf {} +
mkdir -p "$SANDBOX/bin" "$SANDBOX/home/.autoAnimeDownloader" "$SANDBOX/library"

if [[ "${SANDBOX_SKIP_FRONTEND:-}" != "1" ]]; then
  echo "==> Building frontend..."
  (cd "$ROOT/src/internal/frontend" && bun install --frozen-lockfile >/dev/null && bun run build >/dev/null)
fi

echo "==> Building daemon and mocks..."
if [[ -n "${SANDBOX_DAEMON_BIN:-}" ]]; then
  cp "$SANDBOX_DAEMON_BIN" "$SANDBOX/bin/daemon"
else
  (cd "$ROOT" && go build -ldflags "-X AutoAnimeDownloader/src/internal/version.Version=$VERSION" -o "$SANDBOX/bin/daemon" ./src/cmd/daemon)
fi
(cd "$ROOT/src/tests/mocks/anilist" && go build -o "$SANDBOX/bin/mock-anilist" .)
(cd "$ROOT/src/tests/mocks/nyaa" && go build -o "$SANDBOX/bin/mock-nyaa" .)
(cd "$ROOT/src/tests/mocks/github" && go build -o "$SANDBOX/bin/mock-github" .)

cat > "$SANDBOX/home/.autoAnimeDownloader/config.json" <<EOF
{
  "anilist_usernames": ["sandbox"],
  "completed_anime_path": "$SANDBOX/library",
  "min_free_disk_gb": 0,
  "min_seeders": 0
}
EOF

# A seed (scripts/data-snapshot.py rebuild) replaces the data dir and the library, config included.
# cp -a keeps the hardlinks between the library and .torrents, and the files stay sparse.
if [[ -n "${SANDBOX_SEED:-}" ]]; then
  cp -a "$SANDBOX_SEED/home/." "$SANDBOX/home/"
  cp -a "$SANDBOX_SEED/library/." "$SANDBOX/library/"
  echo "==> Seeded from $SANDBOX_SEED"
fi

pids=()
cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  wait 2>/dev/null || true
  rm -f "$SANDBOX/sandbox.pid"
}
trap cleanup EXIT INT TERM
echo $$ > "$SANDBOX/sandbox.pid"

SCENARIO="${SANDBOX_ANILIST_SCENARIO:-}" PORT="$ANILIST_PORT" "$SANDBOX/bin/mock-anilist" >"$SANDBOX/mock-anilist.log" 2>&1 &
pids+=($!)
PORT="$NYAA_PORT" "$SANDBOX/bin/mock-nyaa" >"$SANDBOX/mock-nyaa.log" 2>&1 &
pids+=($!)
PORT="$GITHUB_PORT" "$SANDBOX/bin/mock-github" >"$SANDBOX/mock-github.log" 2>&1 &
pids+=($!)

env -u DISPLAY -u WAYLAND_DISPLAY \
  HOME="$SANDBOX/home" \
  PORT=":$PORT" \
  ENVIRONMENT=dev \
  AAD_DISABLE_DHT=1 \
  AAD_DISABLE_TRAY=1 \
  ANILIST_API_URL="http://127.0.0.1:$ANILIST_PORT" \
  NYAA_URL="http://127.0.0.1:$NYAA_PORT" \
  GITHUB_API_URL="http://127.0.0.1:$GITHUB_PORT" \
  "$SANDBOX/bin/daemon" >"$SANDBOX/daemon.out" 2>&1 &
pids+=($!)

for _ in $(seq 1 50); do
  if (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then break; fi
  if ! kill -0 "${pids[3]}" 2>/dev/null; then
    echo "daemon exited during startup — see $SANDBOX/daemon.out" >&2
    exit 1
  fi
  sleep 0.2
done

cat <<EOF

Sandbox up: http://localhost:$PORT
  data dir   $SANDBOX/home/.autoAnimeDownloader
  logs       $SANDBOX/daemon.out, mock-anilist.log, mock-nyaa.log, mock-github.log
  CLI        AAD_API_ENDPOINT=http://localhost:$PORT go run ./src/cmd/cli <command>
Ctrl+C to stop.
EOF

wait "${pids[3]}"
