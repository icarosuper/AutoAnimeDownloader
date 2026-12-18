# CLAUDE.md

Guidance for coding agents in this repo (`AGENTS.md` points here).

## Project Overview

AutoAnimeDownloader = Go daemon. Auto-downloads anime episodes. Integrates Anilist and MyAnimeList (watch lists), Nyaa (torrent scraper), and an embedded BitTorrent client (github.com/cenkalti/rain/v2 — no external qBittorrent). Has embedded Svelte web UI + REST API.

## Working for an outside contributor

The rest of this file is written for the maintainer, `icarosuper`. If the person you work for is
someone else — `git config user.name` / `gh api user -q .login` is another name, or `origin` is a
fork — the work ends in a pull request, and these rules override the ones below:

- **One PR, one concern.** Do what the task asks and nothing else. If describing the PR takes an
  "and also", it is two PRs. Small PRs get merged; a PR that bundles unrelated changes gets closed,
  even when every part of it is good.
- **A new feature or a behavior change starts with an issue the maintainer agreed to.** No agreed
  issue → stop and tell your user to open one first. A bug fix with clear repro steps can go straight
  to a PR.
- **Anything you notice in passing is reported, not changed.** Bad code, Portuguese text, stale docs,
  a refactor you'd like, a dependency bump: list it under "Noticed, not changed" in the PR
  description. This replaces "Bad code in the way" and the "translate it right away" rule below — for
  you, the only allowed option is to report. Don't create `docs/backlog/` files either; the maintainer
  decides what goes there.
- **No drive-by edits**: no reformatting, renaming, reordering or comment rewording outside the lines
  the change needs.
- **Still applies**: tests, docs for what you changed, decisions (read the ones you touch, don't
  "fix" them), CLI parity, English, commit style.
- **Work on a branch, never `master`.** Don't run `/finish` or `/release` — they are the maintainer's.
- **Before opening the PR**, show your user `git diff --stat master...` and point out every file
  that the task doesn't obviously need. Drop those changes or explain them in the PR description.

## Important — After Any Change

1. **Run tests**: `go test ./...` — the Stop hook in `.claude/settings.json` also runs `go vet` + `go test` when Go, docs or golden-set files changed and sends a failure back to you; `.claude/hooks/` also asks before `git push` and flags Portuguese you just wrote
2. **Update docs**: if you changed endpoints, config fields, env vars, patterns, or added/removed files → update the relevant doc in `docs/agents/`; if you introduced a non-obvious or unusual pattern → add a file to `docs/agents/decisions/`
   - `architecture.md` documents only what **the code can't answer by itself** — never a symbol list; its opening note says what belongs there
   - Before proposing a commit that changes Go or frontend code, run the `decision-checker` subagent
     ([.claude/agents/decision-checker.md](.claude/agents/decision-checker.md)) on the diff: it reads
     the decisions the change touches and reports contradictions and stale entries. Give it the
     scope and one line on the intent, not your argument for why the change is fine
   - New decision → use the [record-decision](.claude/skills/record-decision/SKILL.md) skill (next number, file, format, regenerated index). One decision per file, `docs/agents/decisions/NNN-<slug>.md`; the filename never changes once created, even when the title does. Cite it as `decisions/043` in code comments and as a link to the file in docs: `[decisions/043](decisions/043-an-animes-identity-is-mediaid-status-is-a-per.md)` from `docs/agents/`
3. **CLI parity**: a new API endpoint, or a web-app action that hits the API, ships with its CLI command in the **same change** (client method, nested command, `--help`, `docs/guides/cli.md`). Checklist in [conventions.md](docs/agents/conventions.md). Frontend-only work (layout, i18n, presets that live in the frontend, WebSocket) does not. A new `config.json` field is already settable through `config set`.
4. **Seeing it in the browser**: to check a change in the running app, use `make sandbox` (scratch data dir, mock AniList/Nyaa, port 8092) — never a plain `go run ./src/cmd/daemon`, which uses the user's real `~/.autoAnimeDownloader`. Details in [testing.md](docs/agents/testing.md#seeing-the-real-app)
5. **NEVER PUSH WITHOUT PERMISSION**: committing doesn't need permission, pushing always does — ask and wait for an explicit yes (the `guard-git-push.sh` hook also prompts on every `git push`)

## Important — Everything in English

Since 2026-10-12, everything in the repo is in **English**: code (identifiers, comments, log and
error messages), file and directory names, documentation, specs, TODO and commit messages. The only
exception is the Portuguese **i18n translation** of the web UI, which stays.

Found something in Portuguese while working — in a file you're touching or one next to it? **Translate
it to English right away, without asking**, and tell the user what you changed (`file:line` or file
name) at the end. This overrides the "Bad code in the way" rule below for this one case. Renaming a
file or translating a heading changes links and anchors (e.g. headings that other docs link to by anchor) — update
every reference in the same change.

## Commit style

Conventional Commits, in **English** (since 2026-10-12 — earlier history is in Portuguese and stays
as is), subject line only — no body, no `Co-Authored-By`, no trailing period.

`type: imperative verb + what changed` — all lowercase after `type:`.

Types in use: `feat`, `fix`, `docs`, `refactor`, `test`, `chore` (`!` after the type for a breaking
change, e.g. `chore!: drop save_path migration`).

The subject states the behavior, not the file: describe the rule that now holds, and when an
"instead of" explains the change, it belongs in the subject.

```
feat: pick pack by window coverage instead of part marker
fix: serve stale customLists cache when the gate refuses
docs: record that packs without a range skip the coverage check
```

## Branch

The default is to commit straight to `master` — don't create a branch on your own. Only for a larger
feature that will take several commits, **ask first** whether the user wants a branch.

## Important — Bad code in the way

Found bad code **near** what you're working on — poorly written, deprecated, unused, outdated,
unoptimized, duplicated, a comment lying about the code — **ask before acting**. Always the three
options, and the user picks:

1. **fix it now**
2. **record it in the backlog** — one file in `docs/backlog/` (see Docs); a `// TODO: see docs/backlog/<file>.md`
   next to the code only when someone editing that spot could make it worse without knowing
3. **ignore it**

Never decide on any of the three by yourself — neither "I'll fix it in passing because it's quick"
nor "I'll leave it alone because it's out of scope". Say what it is, where it is (`file:line`) and why
it's bad, in one or two lines, and ask. This applies to what you find in passing; what the user's
request already covers isn't "in passing", it's the job. (Portuguese text is the exception — see
"Everything in English".)

## Docs

- [TODO](docs/TODO.md) — what is decided and not shipped yet, grouped by release; a section is deleted when its release ships, never kept as "released in"
- [Backlog](docs/backlog/) — one file per problem or feature noticed and deferred, not tied to a
  specific release; no index, `ls` is the list. Slug filename in English, no number or date. Each
  file opens with `Found on <date> while <context>. Not started. Delete this file when it is fixed
  or dropped.`, then the sections that fit (a bug: Symptom / Cause / What to check). Done or dropped →
  the file is deleted in that same change; scheduled for a release → it moves to TODO.md and the file
  is deleted
- [v3.0.0 Serval](docs/v3.0.0.md) — working checklist for the rename release; coordinate slices across chats here; lock Open decisions before any rename diff
- [Dependency upgrades](docs/dependency-upgrades.md) — working checklist for the toolchain/library bumps: what shipped in v2.9.0, what waits for its own cycle, what is not worth doing
- [Specs](docs/superpowers/specs/README.md) — unimplemented design docs only; executed specs were deleted (git history still has them)
- [Architecture](docs/agents/architecture.md) — read when navigating code or adding features; update when a package, endpoint or invariant appears or disappears. Flow, negative facts, disambiguation and the API table — not a symbol list
- [Conventions](docs/agents/conventions.md) — read when writing Go code; error handling, handler pattern, naming, checklists for new endpoints/config fields/CLI commands
- [Config Reference](docs/agents/config.md) — read when touching `config.json` fields
- [Environment Variables](docs/agents/environment.md) — read when touching env vars or dev setup
- [Testing](docs/agents/testing.md) — read when writing or running tests; mock patterns
- [Commands](docs/agents/commands.md) — read when building or running the daemon/frontend
- [Finish](.claude/skills/finish/SKILL.md) — skill, user-invoked only; runs simplify, code-review (asks when a finding needs a decision), decision-checker, tests and docs over the uncommitted change or unpushed commits (`/finish [level] [ref]`), then commits the fixes to the current branch
- [Release](.claude/skills/release/SKILL.md) — skill; stamping a version (tag, GitHub Release, AUR), only when the user asks for a release
- [Decisions](docs/agents/decisions/index.md) — read before "fixing" unusual patterns; one self-contained file per decision. **Read the index (`index.md`) and open only the entries that matter**; for a keyword, `grep -ril "<word>" docs/agents/decisions/`. Never edit the index by hand — it is generated
- [Debug Anime](.claude/skills/debug-anime/SKILL.md) — skill; follow when animes fail to download (`make debug-anime`, `make debug-batch`, search/filter diagnosis step by step)
- [Sources](docs/agents/sources.md) — read before adding a torrent source; measured limits of Nyaa, the AnimeTosho JSON API, and why the alternatives were rejected
