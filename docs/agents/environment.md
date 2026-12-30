# Environment Variables

## Application

| Variable | Default | Where | Description |
|----------|---------|-------|-------------|
| `ENVIRONMENT` | `"dev"` | `cmd/daemon/main.go` | Set to `dev` for formatted console logs. Any other value = production JSON logs |
| `PORT` | `":8091"` | `cmd/daemon/main.go`, `daemon/helpers.go` | HTTP listen address. Prefix `:` auto-added if missing |
| `AAD_DISABLE_DHT` | — | `torrents/sessionmanager.go` (`NewSessionManager`) | `1` = the embedded torrent client runs without DHT. DHT binds the fixed `7246/udp`, so two daemons on one machine fight over it and the second loses its torrent session. Set by `make sandbox`, never needed in production — without DHT a magnet whose trackers are down finds no peers. Any other value leaves DHT on |
| `AAD_DISABLE_TRAY` | — | `cmd/daemon/main.go` | `1` = no tray icon, on any system. Set by `make sandbox`; useful on a Mac without a graphical session (SSH) |
| `DISPLAY` | — | `cmd/daemon/main.go` | Linux only. System tray icon shown only when non-empty (graphical session) |

## Service Overrides

These override values from `config.json`. Useful for Docker/CI:

| Variable | Default | Where | Description |
|----------|---------|-------|-------------|
| `NYAA_URL` | `"https://nyaa.si"` | `nyaa/nyaa.go` | Override Nyaa base URL |
| `ANILIST_API_URL` | `"https://graphql.anilist.co"` | `anilist/anilist.go` | Override Anilist GraphQL endpoint |
| `GITHUB_API_URL` | `"https://api.github.com"` | `updates/updates.go` | Override the GitHub API base the update check asks for the latest release (the sandbox points it at `tests/mocks/github`) |

> The former `QBITTORRENT_URL` override was removed along with the external qBittorrent dependency — the BitTorrent client is now embedded (`github.com/cenkalti/rain/v2`).

> `docker/entrypoint.sh` no longer reads a `SAVE_PATH` env var to template the initial `config.json` — the download directory is derived from `COMPLETED_ANIME_PATH` (see `docs/agents/config.md` — Download Path). If `SAVE_PATH` is still set in a Docker Compose file or `.env`, the entrypoint simply ignores it; it no longer appears in the generated config.

## Docker entrypoint (initial `config.json`)

Read **only** by `docker/entrypoint.sh`, which templates the first `config.json` on container
start. They are not read by the Go code, and they do nothing after the file exists unless
`FORCE_CONFIG_UPDATE` is set (which rewrites the whole file — see the caveat below).

| Variable | Default | Config key written | Notes |
|----------|---------|--------------------|-------|
| `COMPLETED_ANIME_PATH` | `/app/downloads/completed` | `completed_anime_path` | The library folder. Point it at a mounted volume — the image only creates `/app/data` |
| `ANILIST_USERNAMES` | `""` | `anilist_usernames` (array) | Comma-separated; `"a, b"` → `["a","b"]`, empty → `[]` |
| `ANILIST_USERNAME` | `""` | — | **Legacy**, accepted as a fallback for `ANILIST_USERNAMES`. Still writes the plural key |
| `MAL_USERNAMES` | `""` | `mal_usernames` (array) | Comma-separated, same conversion as `ANILIST_USERNAMES` |
| `EXCLUDED_LISTS` | `""` | `excluded_lists` (array) | Comma-separated, same conversion |
| `EXCLUDED_LIST` | `""` | — | **Legacy** fallback for `EXCLUDED_LISTS`, same as above |
| `CHECK_INTERVAL` | `10` | `check_interval` | |
| `MAX_EPISODES_PER_ANIME` | `12` | `max_episodes_per_anime` | |
| `EPISODE_RETRY_LIMIT` | `5` | `episode_retry_limit` | |
| `DELETE_WATCHED_EPISODES` | `true` | `delete_watched_episodes` | `true`/`1` → `true`, anything else → `false` |
| `FORCE_CONFIG_UPDATE` | — (unset) | — | When non-empty, overwrites an existing `config.json` |

> The generated file carries **8 of the ~25 fields** in `Config`. That is safe on creation —
> `LoadConfigs` unmarshals over `DefaultConfig()`, so the absent fields keep their defaults —
> but `FORCE_CONFIG_UPDATE` rewrites the *whole* file, discarding everything the user set
> through the UI or CLI.

## OS / Path

| Variable | Where | Description |
|----------|-------|-------------|
| `HOME` | `datadir/datadir.go` | Linux/macOS: base for `~/.autoAnimeDownloader/` |
| `APPDATA` | `datadir/datadir.go` | Windows: base for `%APPDATA%\.autoAnimeDownloader\` |
| `XPC_SERVICE_NAME` | `diagnostics/environment.go` | macOS: read only to say in a bug report that the daemon runs under launchd |
| `INVOCATION_ID`, `XDG_CURRENT_DESKTOP`, `XDG_SESSION_TYPE` | `diagnostics/environment.go` | Read only to describe the machine in a bug report (running under systemd, desktop, session). They change no behavior |

## Test-Only

| Variable | Default | Where | Description |
|----------|---------|-------|-------------|
| `DAEMON_URL` | — (unset = skip) | `tests/integration/integration_test.go` | Daemon base URL for integration tests. **Must be set explicitly or every integration test skips** — the suite overwrites the config of whatever daemon answers, so it must never find a developer's daemon by accident. Set to `http://daemon:8091` by `docker-compose.test.yml`. When set but empty/unreachable, tests also skip. The `http://localhost:8091` fallback is only used to build the URL once the gate has passed |
| `TEST_COMPLETED_PATH` | `~/aad-test/library` | `tests/integration/integration_test.go` | `completed_anime_path` the integration tests write. Docker overrides it to `/app/data/aad-test/library` |
| `SCENARIO` | — | `tests/mocks/anilist/`, `tests/mocks/nyaa/` | `"empty"` = mock returns empty data; `"down"` = the AniList mock answers 503 (anilist only), so the daemon reads its `anilist_cache` |
| `PORT` | `8080`/`8081`/`8082` | `tests/mocks/*/mock_server.go` | Listen port for each mock server (Anilist, Nyaa, GitHub) |
| `LATEST_TAG` | `v99.0.0` | `tests/mocks/github/` | The release tag the GitHub mock answers |
| `SANDBOX_PORT`, `SANDBOX_ANILIST_PORT`, `SANDBOX_NYAA_PORT`, `SANDBOX_GITHUB_PORT` | `8092`, `18080`, `18081`, `18082` | `scripts/sandbox.sh` | Ports for the `make sandbox` daemon and its three mocks. The default `8092` lets it run next to a real daemon on `8091` |
| `SANDBOX_VERSION` | `0.0.1` | `scripts/sandbox.sh` | Version the sandbox daemon is built as. Not `dev`: a dev build never runs the update check, and the sandbox wants the badge |
| `SANDBOX_SKIP_FRONTEND` | — | `scripts/sandbox.sh` | `1` = don't rebuild the frontend, embed the last `dist/` |
| `TEST_LOGGER_INIT` | — | `logger/logger_test.go` | When empty, auto-inits logger for tests |
