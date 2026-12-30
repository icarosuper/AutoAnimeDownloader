#!/usr/bin/env bash
set -e

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FRONTEND_DIR="$ROOT/src/internal/frontend"
BUILD_DIR="$ROOT/build"

echo "==> Building frontend..."
cd "$FRONTEND_DIR"
bun install --frozen-lockfile
bun run build

echo "==> Building binaries..."
cd "$ROOT"
go build -o "$BUILD_DIR/autoanimedownloader-daemon" ./src/cmd/daemon
go build -o "$BUILD_DIR/autoanimedownloader" ./src/cmd/cli

# Not `autoanimedownloader start`: it prefers the installed service over the binary just built. That
# one has to stop first, because both use the same port and data dir.
echo "==> Stopping the daemon that is running, if any..."
"$BUILD_DIR/autoanimedownloader" stop 2>/dev/null || true

PORT="${PORT:-8091}"
if (exec 3<>"/dev/tcp/127.0.0.1/${PORT#:}") 2>/dev/null; then
  echo "port ${PORT#:} is still in use — stop whatever holds it and try again" >&2
  exit 1
fi

echo "==> Starting the daemon just built (Ctrl+C stops it)"
echo "    The installed one stays stopped: 'autoanimedownloader start' brings it back."
exec "$BUILD_DIR/autoanimedownloader-daemon"
