# Testing Patterns

## Running Tests

```bash
go test ./...                                    # all unit tests
go test -v ./src/tests/unit/                     # verbose unit tests
go test -v -run TestName ./src/tests/unit/       # single test

# integration (requires Docker)
make test-backend-integration
# or directly — `--exit-code-from test` is NOT optional: with --abort-on-container-exit
# alone, compose returns 0 even when the suite fails.
docker compose -f docker/docker-compose.test.yml up --build \
    --abort-on-container-exit --exit-code-from test
```

**Always run `go test ./...` after any code change.**

`go test ./...` **skips** the integration suite: it only runs when `DAEMON_URL` is set explicitly. That gate is deliberate — see [Decisions #23](decisions/023-integration-tests-skip-unless-daemon-url-is-set.md). Do not "fix" the skip by removing the gate; run the tests through Docker instead.

Same gate, same reason, for the smoke test against the real AniList:

```bash
AAD_LIVE_ANILIST=1 go test ./src/internal/anilist/ -run Live -v
```

`live_smoke_test.go` measures what no mock proves: the size of the `airingSchedule` WINDOW AniList returns (One Piece starts at episode 1123; an old anime comes back with an empty schedule) — the premise of `EpisodeList`, see [Decisions #52](decisions/052-the-episode-list-is-synthesized-and-an-episodes.md). Run it when you touch `anilist/episodes.go`.

Same gate, against the real Nyaa:

```bash
AAD_LIVE_NYAA=1 go test ./src/internal/nyaa/ -run Live -v -timeout 25m
```

`live_pack_measure_test.go` **is not a regression test — it's a measuring instrument**: it never
fails, it only prints. For each real pack in a sample of searches it shows the range in the name,
the one `PackFileRange` reads from the file list, the folder tree with each folder's count and
range, and the size per episode. It's what produced the numbers in [Decisions #84](decisions/084-a-pack-without-a-range-in-its-name-gets-its.md)
and in the "Detail page" section of [sources.md](sources.md). Run it before reopening any decision
about pack coverage or the pack ceiling — it takes ~2min and makes ~70 requests to nyaa.si, 1.5s
apart. `AAD_LIVE_QUERIES="a batch|b batch"` replaces the neutral sample.

`live_extras_measure_test.go` is a third sample (extras vs next-cour files). Same gate,
same politeness delay. Run `-run TestLive_ExtrasVsNextCour`. Offline pins:
`TestExtrasBuckets_KnownPackFiles`. The production rule is
[decisions/113](decisions/113-packfilerange-min-max-skips-extrasova-an-isolated.md).

## Test Structure

- `src/tests/unit/` — unit tests (`package unit`)
- `src/tests/integration/` — Docker-based end-to-end HTTP tests. Gated on `DAEMON_URL`; the
  library path it writes into the daemon's config comes from
  `TEST_COMPLETED_PATH` (default `~/aad-test/library`)
- `src/tests/mocks/` — standalone mock HTTP servers (Docker images, **not** Go test imports)
- `src/internal/api/*_test.go` — handler-level tests; `client_test.go` is the HTTP client the CLI uses
- `src/cmd/cli/*_test.go` — CLI tests live next to `cmd/cli`

## Mock Patterns

### 1. Package-Level Var Swap (Anilist, Nyaa)

Production code has a swappable package var. Tests replace it and defer restore:

```go
// In production (anilist/anilist.go):
var httpDo = func(req *http.Request) (*http.Response, error) { ... }

// Mock function returns a restore closure:
func MockAniListDo(fn func(*http.Request) (*http.Response, error)) (restore func()) { ... }

// In test:
restore := anilist.MockAniListDo(func(req *http.Request) (*http.Response, error) {
    return &http.Response{
        StatusCode: 200,
        Body:       io.NopCloser(strings.NewReader(jsonFixture)),
    }, nil
})
defer restore()
```

Same pattern for Nyaa: `nyaa.MockNyaaHttpGet(fn) (restore func())`.

`MockAniListDo` also clears **all** of `anilist`'s package state at both ends — the five caches,
the health, the budget reading and the disk persistence. Persistence is on that list because the
snapshot write is **scheduled** (`persistDebounce`, 5s): without turning it off, a flush that fires
after the test ends would write into another test's `t.TempDir()`. A test that wants to exercise
the snapshot calls `EnablePersistence` **after** installing the mock, and forces the write with
`flushCache()` instead of waiting for the debounce (see `anilist/persist_test.go`).

### 2. Interface Injection (Torrent backend)

Torrent logic sits behind the `torrents.TorrentBackend` interface. Production uses the rain-backed `SessionManager`/`Session`; tests use the in-memory `torrents.FakeBackend` instead of a mock qBittorrent HTTP server:

```go
type TorrentBackend interface {
    Ensure(savePath string) (bool, error)
    Add(magnet string) (string, error)
    List() []TorrentInfo
    Get(hash string) (TorrentInfo, bool)
    Remove(hash string, keepData bool) error
    SetCallbacks(onComplete func(hash string), onFailed func(hash string, err error))
    Close() error
}

// Test:
backend := torrents.NewFakeBackend()
backend.AddCompleted("abcd...hash", "/save/abcd")   // seed a completed torrent
// or drive callbacks:
backend.CompleteTorrent("abcd...hash", "/save/abcd") // fires onComplete
backend.FailTorrent("abcd...hash", err)              // fires onFailed
```

`FakeBackend.Remove` on an unknown hash is a **no-op returning `nil`**, deliberately mirroring rain's `RemoveTorrent` (which returns `(nil, nil)` for an id absent from its map). Don't assert an error there — the fake used to return one, and since `removeEpisodesAndLinks` and `HandleTorrentFailure` both log a `Warn` when `Remove` fails, that made tests observe warnings production never emits.

Library hardlinking is likewise tested through the `files.Librarian` interface (`NewLibrarian`) backed by a `MockFileSystem`, so `Organize`/`ProbePath` can be exercised without touching a real disk. Two cases need a **real** disk instead (`t.TempDir()` + `OSFileSystem`), because they turn on file identity and link counts that an in-memory fake cannot model: `Organize`'s same-inode vs. different-inode branch (decision 28), and "deleting an episode removes both links" (`TestRemoveEpisodesAndLinks_RealHardlinks`).

### 3. In-Memory FileSystem

`files.FileSystem` interface abstracts disk I/O. Tests use `MockFileSystem` with in-memory maps:

```go
mockFS := NewMockFileSystem()
mockFS.SetFile("/config.json", []byte(`{"anilist_username":"test"}`))
manager := files.NewManager(mockFS, "/config.json", "/episodes", "/blocked", "/settings", "/standalone")
```

For tests needing real disk: `withTempManager` creates a temp dir with real `OSFileSystem`:

```go
func withTempManager(t *testing.T, fn func(*files.FileManager)) {
    tmp, _ := os.MkdirTemp("", "aad_test_home_")
    defer os.RemoveAll(tmp)
    // ... setup paths ...
    manager := files.NewManager(files.NewOSFileSystem(), configPath, episodesPath, blockedPath, settingsPath, standalonePath)
    fn(manager)
}
```

### 4. API Handler Tests

Use `httptest.NewRecorder` + `http.NewRequest` with a `mockFileManager`:

```go
mockFM := &mockFileManager{
    episodes: []files.EpisodeStruct{...},
}
server := &Server{State: daemon.NewState(), FileManager: mockFM}
handler := handleAnimes(server)

req := httptest.NewRequest("GET", "/api/v1/animes", nil)
rec := httptest.NewRecorder()
handler(rec, req)

// assert rec.Code, decode rec.Body
```

### 5. Logger Capture

Use the `captureLogs` helper (`src/tests/unit/logcapture_test.go`) rather than swapping `logger.Logger` by hand:

```go
logBuf := captureLogs(t, zerolog.ErrorLevel)
// ... run code ...
assert(strings.Contains(logBuf.String(), "expected message"))
```

It writes into a **mutex-guarded** buffer and restores the previous logger from `t.Cleanup`. Both matter, and a plain `zerolog.New(&bytes.Buffer{})` gets both wrong:

- `AnimeVerification` fans out into goroutines that all log through the package-level logger, so an unsynchronized `bytes.Buffer` is a real data race. `-race` reports it from inside zerolog's writer, several frames away from the test that caused it.
- Restoring the logger on the last line of the test body is skipped by any `t.Fatal` above it, leaving the global logger writing into a dead test's buffer — which silently swallows the output every later test in the package asserts on.

### 6. Real rain Sessions (`torrents` package)

`SessionManager`'s own tests open **real** rain sessions, with DHT turned off via the unexported `sessionOptions{disableDHT: true}` seam (`newTestManager` sets it; production's `NewSession` always leaves DHT on).

Creating a session is the only thing that binds a **fixed** port — rain's `DefaultConfig.DHTPort`, 7246/udp — so with DHT on, the whole package failed with `address already in use` whenever the user's daemon was running, and every test run started chatting with the public DHT bootstrap routers. Turning it off makes the package hermetic and cut its runtime from ~0.5s to ~0.02s. Peer ports (20000–30000) are only bound when a torrent is actually added, which these tests never do.

Run this package with `-race`: `TestSessionManagerConcurrentEnsureAndDelegation` exists specifically to exercise the window where `Ensure`/`Close` could swap the session out from under a delegated call.

### 7. `nyaaSearcher` Injection (`processAnimeEpisodes`)

`nyaaSearcher` (`daemon/search.go`) has three search fields: `searchAnime`, `searchSingleEpisode`, `searchMovie` — no `searchBatch`/`searchMultiple` anymore — plus `packRange` (the detail page, below) and `misses` (the per-episode miss backoff, decisions/100). A fake searcher leaves `misses` nil, which turns the backoff off: every uncovered episode is searched on every call. A test of the backoff itself sets `misses: &searchMisses{byKey: map[files.EpisodeKey]searchMiss{}}` and moves `retryAt` into the past to end the wait (`TestEmptyEpisodeSearchWaitsAndStopsTheLaterOnes`). `searchAnime` alone returns **both** packs and episodes in one list (mirroring `nyaa.ScrapNyaaForAnime`); production splits them with `daemon.partitionSearchResults`.

`searcherFor` (`daemon/limits_test.go`) builds a fake searcher from separate `batch`/`multiple`/`single`/`movie` slices for test readability, then combines `batch` (tagged `IsBatch: true`) and `multiple` into the one list `searchAnime` returns:

```go
func searcherFor(batch, multiple, single, movie []nyaa.TorrentResult) nyaaSearcher {
    anime := make([]nyaa.TorrentResult, 0, len(batch)+len(multiple))
    for _, tr := range batch {
        tr.IsBatch = true
        anime = append(anime, tr)
    }
    anime = append(anime, multiple...)

    return nyaaSearcher{
        searchAnime: func(anilist.Title, []string, []int) []nyaa.TorrentResult { return anime },
        searchSingleEpisode: func(anilist.AiringNode, anilist.Title, []string, anilist.MediaRelations, int) []nyaa.TorrentResult {
            return single
        },
        searchMovie: func(anilist.Title, bool) []nyaa.TorrentResult { return movie },
    }
}
```

**A pack fixture needs a realistic name** (`"[X] Anime 001-100 [1080p]"`), not a bare `"batch"` string — `newPackSet` reads the episode range from the **name** (`nyaa.ExtractBatchInfo`) first, and a name with no parseable range sends it to the Nyaa detail page, which changes which episodes the pack ends up covering in the test. To exercise the detail path, set `searcher.packRange` (or pass a `detail` func to `newPackSet`) instead of mocking HTTP: `func(nyaa.TorrentResult) (nyaa.BatchInfo, bool)`. `newPackSet(results, nil)` = range from the name only, which is what most pack tests want.

## A New Log Key Must Be Classified

`diagnostics/keys_test.go` (`TestEveryLogKeyIsClassified`) fails when a zerolog field with a
literal key (`.Str("foo", …)`, `.Int(…)`, `.Interface(…)`…) appears anywhere under `src/` (minus
`src/tests` and `_test.go` files) and `foo` isn't in `keyClasses` in `diagnostics/redact.go`. The
fix is one line in that table, picking by what the **value** can hold:

- `keep` — counts, flags, durations, status words, error codes: nothing about the user
- `title` — anything that can name an anime or a file: titles, torrent names, hashes, paths,
  URLs, AniList/MAL ids. Hidden when the user unticks "include titles"
- `pseudonymize` — account names (AniList/MAL usernames) → `user1`, `user2`…
- `drop` — never useful in a report and identifying (`remote_addr`)

When in doubt, `title`. See [decisions/103](decisions/103-log-redaction-is-by-key-and-a-test-forces-every.md).

## Docs Are Tested Too

`src/tests/unit/docs_test.go` fails `go test ./...` (and so CI and the Stop hook) when a doc
pointer stops resolving:

- `decision.sh check` fails — an entry's heading does not match its filename, `index.md` is stale
  (run `decision.sh index`), or a link to an entry is broken;
- code cites `decisions/NNN` with no such entry, or cites a decision any other way (`decision #29`):
  only `decisions/NNN` is found by `decision.sh refs`;
- a relative Markdown link points at a missing file, or its `#fragment` matches no heading in the
  target (GitHub's slug: lowercase, punctuation dropped, spaces → `-`). A heading whose slug is
  unwieldy can carry a stable `<a id="…"></a>` right above it.

Fenced code blocks and inline code are skipped — an example is not a link.

## Architecture Rules Are Tested

`src/tests/unit/architecture_test.go` turns the import rules the docs state into failures. These
are the edges the compiler accepts, because they make no cycle, but that break a documented design:

- `TestImportRules`: `datadir` imports no internal package, `files` and `nyaa` never import
  `anilist`, `torrents` never imports `files`. Each rule carries the doc or decision that states
  it, and a rule whose package no longer exists fails too;
- `TestDataDirPathIsComputedOnce`: the string literals `.autoAnimeDownloader` and `APPDATA` appear
  only in `datadir`, so nothing builds the data dir path beside `datadir.Path()`.

Imports are read with `go/parser` from every non-test file, nested packages included (a rule on
`nyaa` also binds `nyaa/<sub>`) and regardless of build tags, so a
windows-only file is checked too. A new rule needs a sentence in `architecture.md` or a decision
that states it; add both in the same change.

## The Search/Match Golden Set

`src/internal/daemon/golden_test.go` replays real cases offline through `RunAnimeDebug` — the same
pass `make debug-anime` runs, so the whole pipeline (title variants, filters, pack range from the
file list, ranking) is under test, not one function. One folder per case in
`src/internal/daemon/testdata/golden/<slug>/`:

- `case.json` — the anime, a `note` saying what went wrong and what the case pins (mandatory), and
  `searched`: the torrent each searched episode must pick, consecutive episodes collapsed
  (`"1-11"`); `"picked": ""` means it must find nothing
- `http.json` — every AniList and Nyaa response the pass got, trimmed to what the parsers read

```bash
make golden-record ID=<mediaId> NAME=<slug>   # live AniList/Nyaa, read-only; writes the folder
go test ./src/internal/daemon -run TestGoldenSet
GOLDEN_UPDATE=1 go test ./src/internal/daemon -run TestGoldenSet   # rewrite every case.json
```

Recording runs on `files.DefaultConfig()` with no accounts, never the recorder's config — the
outcome must not depend on who recorded it, and no username ends up in the repo. A new `case.json`
comes out with what the pipeline does **now**: for a bug, change `picked` to the right torrent,
watch the case fail, then fix. Re-recording an existing case rewrites only `http.json` and keeps
`searched`, so a hand-set pick is not lost; the run logs where the fresh outcome differs, and
`GOLDEN_UPDATE=1` is how to accept it.

A case fails on a moved pick (printed as runs: `episodes 1-12: want … got …`) and on a request the
recording doesn't have — the pipeline now asks something new (another title variant, a page more, a
detail page); re-record that case rather than hand-editing `http.json`. Update mode is for a change
that moves picks on purpose: read why each one moved before running it, and `git diff
testdata/golden` is the review.

## Never Let Background Work Outlive Its Test

Two entry points start work in a goroutine and return immediately: `handleCheck` (POST `/check`) and `daemon.StartLoop`. **A test that triggers either must wait for it to finish before returning.**

| Entry point | How to wait |
|---|---|
| `handleCheck` | `defer server.waitForChecks()` (backed by `Server.checks`, a `sync.WaitGroup`) |
| `daemon.StartLoop` | `stopLoop(t, loopControl, state, done)` — cancels and waits |

A leaked goroutine keeps running `AnimeVerification` for the rest of the package's execution: real AniList HTTP calls, real disk writes under the configured paths, and reads of package-level globals (`logger.Logger`, anilist's `httpDo`, `nyaa`'s active priorities) that later tests are busy replacing. The symptoms land far from the cause:

- `-race` blames whichever unrelated test happened to swap a global at that moment.
- The `nyaa` sorting and `priorities` tests fail under `-count=5` because a phantom verification loop called `nyaa.SetPriorities` in the middle of them — `ActivePriorities().Fansubs[0]` even panicked on an empty slice.

Pass `daemon.LoopControl.Done` read **before** any `UpdateInterval` call: the field is a snapshot taken at construction, and `UpdateInterval` starts a fresh goroutine with a fresh channel while the field still points at the original.

Any test that lets `AnimeVerification` run to completion must also stub AniList — `t.Cleanup(anilist.MockAniListDo(...))`, registered **before** the goroutine's own cleanup so it is undone last — and point `CompletedAnimePath` at `t.TempDir()` (the download path is derived from it). Otherwise the pass hits the live API and creates the configured folders on the developer's real disk.

## Seeing the Real App

The suites above never show front and back running together — the smoke tests mock the API with
hand-written fixtures. To click through the real UI on top of the real daemon (by hand, or with a
browser agent such as `agent-browser`), run `make sandbox` and open `http://localhost:8092`.
**Never** start the daemon without it for this: a plain `go run ./src/cmd/daemon` uses the
developer's real data dir and the real AniList/Nyaa. What the sandbox isolates and what its mock
data does not cover: [commands.md](commands.md#running-the-daemon).

## Docker Mock Servers

`src/tests/mocks/` contains standalone HTTP servers for integration tests:

| Mock | Default Port | Env Control |
|------|-------------|-------------|
| `anilist/mock_server.go` | 8080 | `SCENARIO=empty` → empty media list; `SCENARIO=down` → 503, so the daemon reads its `anilist_cache` (replays, [commands.md](commands.md#replaying-a-real-installation)) |
| `nyaa/mock_server.go` | 8081 | `SCENARIO=empty` → no results |

There is no qBittorrent mock server anymore — `src/tests/mocks/` contains the Anilist and Nyaa mocks only (the torrent client is embedded). `docker-compose.test.yml` wires daemon env vars `ANILIST_API_URL` and `NYAA_URL` to point at these mocks.

## Frontend Tests

Frontend tests live in `src/internal/frontend/tests/`:

| Layer | Dir | Tool | Command |
|---|---|---|---|
| Unit | `tests/unit/` | Vitest + jsdom | `bun run test:unit` |
| Component | `tests/component/` | Vitest + @testing-library/svelte | `bun run test:component` |
| Smoke | `tests/smoke/` | Playwright (Chromium) | `bun run test:smoke` |

All layers mock the backend — no daemon needed. Config: `vitest.config.ts`, `playwright.config.ts`.

Run `bun install` in `src/internal/frontend/` and `bunx playwright install chromium` before first use.

**Asserting on a captured request body:** wait for the *route handler*, not for `page.waitForRequest`. The latter resolves on the request event, which can land before the handler that records the body — with the suite on parallel workers that read `undefined` intermittently. `config.spec.ts`'s `captureSave()` exposes a `whenSaved` promise resolved inside the handler; `await saved.whenSaved` before touching `saved.body`.

### Layout regressions (`tests/smoke/layout.spec.ts`)

Separate from the per-screen specs, which assert **content**. A broken layout does not fail those: the element is still in the DOM and still "visible" to Playwright — it is just off-screen. `layout.spec.ts` asserts geometry instead:

| Assertion | Guards against |
|---|---|
| `documentElement.scrollWidth <= clientWidth` on every screen at 768/1024/1280/1440px | any fixed-track grid whose columns no longer fit — the tables in `Status`/`Downloads`/`AnimeDetail` all switch to stacked cards below `lg` for exactly this reason |
| the active-downloads strip has `scrollWidth > clientWidth` | the strip degrading from "scrolls" back to "stretches its card", which is what a missing `min-w-0` on the grid item does |
| the nav rail's `boundingBox().y` is `0` before and after scrolling to the bottom | the rail losing `sticky top-0` and scrolling off with the page |
| `elementFromPoint` over a MoreMenu item returns the menu, not page content (on `#/priorities`, whose cards were `position: relative` via daisyUI's `.card` — daisyUI is gone, but the rail's `z-30` still guards the general case) | the rail losing `z-30`: `position: sticky` creates a stacking context, so the panel's `z-50` only orders things *inside* the rail |
| `elementFromPoint` over the delete dialog returns the dialog | the counterpart — something (Modal/Toasts at root `z-50`) ending up *below* the rail's `z-30` |
| the Downloads header subtitle wraps into ≤2 line boxes at 375–1280px | the title block going back to `min-w-0 flex-1`: with flex-basis 0 and no min-width floor, `flex-wrap` never moves the speed box to its own line and the subtitle collapses to one word per line |
| all four Downloads filter pills pass `toBeInViewport({ ratio: 1 })` and their row has `scrollWidth <= clientWidth` at 375/414/640px | the pill row going back to `overflow-x-auto`, which hid "Seeding"/"Problems" behind a horizontal scroll |
| every config group and exit link passes `toBeInViewport({ ratio: 1 })` and the index has `scrollWidth <= clientWidth` at 375/390/414px | the Config side index going back to `overflow-x-auto`, which hid "Torrent search" and both exit links (decision 39) |
| all five Logs level pills pass `toBeInViewport({ ratio: 1 })` and their row has `scrollWidth <= clientWidth` at 320/375/414px **in pt-BR** | the pill row going back to `overflow-x-auto`, which cut "Info" in half and hid "Debug" |
| the three Status daemon actions pass `toBeInViewport({ ratio: 1 })` and the page does not scroll horizontally at 320/375/390/414px **in both `en` and `pt-BR`** | the action row going back to `flex shrink-0` with no `flex-wrap`, which pinned it to the sum of its buttons and pushed "Parar Daemon" off-screen |

**Width tests must run in `pt-BR`, not only the default `en`.** Set it before navigating: `page.addInitScript(() => localStorage.setItem('PARAGLIDE_LOCALE', 'pt-BR'))`. pt-BR labels are the longer of the two — measured, the Status daemon-action row is 358px in `en` and 438px in pt-BR. That 80px is the difference between a bug that reproduces below 320px (outside every width these tests use) and one that reproduces at 414px, on a phone. A width test that runs only in `en` measures the easy case; this exact gap let the Status header bug ship. Only parametrize by locale where **label length drives geometry** — for stacking, sticky and scroll-container assertions it is pure runtime.

Two things make these tests worth their runtime: they need **volume** (the fixtures build 24 torrents and 30 animes — with the two-row fixtures the other specs use, nothing overflows and every assertion passes vacuously), and the rail test asserts `window.scrollY > 200` first, so it cannot pass on a page that never scrolled.

Two techniques recur here and are worth reusing:

- **Line counting** — `range.selectNodeContents(el)` + `getClientRects().length` gives one rect per line box, i.e. the real wrap count. Asserting `clientHeight` in px would need a hardcoded line-height.
- **Stacking** — `document.elementFromPoint` at an element's center, then `el.contains(top)`. A `locator.click()` timeout would also catch it, but 30s later and without naming the covering element. When the covering element is the one that *should* intercept (the MoreMenu backdrop), drive the click with `page.mouse.click(x, y)` — `locator.click()` refuses a covered target, which is the behaviour under test.
- The Priorities screen needs **two** mocks the shared `baseConfig` doesn't provide: `config.priorities` and `GET /config/priorities/defaults`. Without them `load()` throws, no card renders, and any stacking assertion passes vacuously.

When adding a fixed-px column to any of the three grids, re-check the arithmetic in the comment above that grid's constant — usable width is `viewport − 92px rail − main padding`.
