---
name: finish
description: Run /simplify, /code-review (simple fixes applied, decisions asked), the decision-checker, tests and docs over a change in AutoAnimeDownloader — the uncommitted work, or commits already made but not pushed — then commit what that changed to the current branch. Only when the user invokes it (/finish, or "roda o simplify e a review, arruma tudo e commita"). Optional arguments: the code-review level (low|medium|high|xhigh; without one, code-review reuses the last level) and/or a git ref or range to review (e.g. HEAD~3, 38bf2dd..HEAD).
disable-model-invocation: true
---

# Finish a change

The point of this skill is the review: simplify, code-review and decision-checker over a change,
with the fixes applied. The commit at the end only records what those steps changed. It is not
permission to push (CLAUDE.md rule 5).

Run the steps in order, without stopping between them unless a step says to ask. Each step works on
the result of the one before: simplify rewrites code, so the review must see the rewritten version.

## 0. Scope

The argument may carry a review level (`low|medium|high|xhigh`), a git ref or range, or words
that point at one ("os commits de hoje", "o que fizemos"). Pick the **base** the change starts from:

1. A ref or range in the argument → that is the base (`HEAD~3`; for `A..B`, `A` is the base and
   `B` must be `HEAD`). Words that clearly point at commits from this conversation → the commit
   before the first of them.
2. Otherwise, uncommitted changes exist → the base is `HEAD` (only the working tree).
3. Otherwise → the commits not pushed yet: the base is `@{upstream}` (`origin/master` on master).
4. Nothing between the base and the working tree → say so and stop.

The scope is `git diff <base>`: the commits after the base **plus** anything uncommitted. Show
`git log --oneline <base>..HEAD` and `git diff <base> --stat`. Each step below works on this scope.
When the base is not `HEAD`, tell each tool what it is: simplify and code-review get "review
`git diff <base>`" (the range plus the working tree), and so does the decision-checker.

Classify the change: **code** (any `.go` or anything under `src/internal/frontend/` except docs) or
**docs-only**. A docs-only change skips steps 1–3.

## 1. `/simplify`

Invoke the `simplify` skill, with the scope from step 0 as its argument when the base is not
`HEAD`. It applies its fixes itself, in the working tree.

## 2. `/code-review`

Invoke the `code-review` skill with `args` = `"<level>"`, where `<level>` is the level from this
skill's argument if the user gave one; otherwise no level. When the base is not `HEAD`, add the
scope as the target (the review must see the commits and the simplify fixes on top of them). No `--fix`: sort the findings first, then act. Never pass
`max` or `ultra` unless the user named it.

- **Simple fix** — one obvious correct change that does not alter intended behavior (a missed nil
  check, a wrong variable, an off-by-one, a leaked resource, a stale comment) → fix it yourself.
- **Needs a decision** — more than one reasonable fix, the fix changes behavior the user may have
  wanted, it touches a recorded decision, or you are not sure the finding is real → **stop and ask**
  before going on, one or two lines per finding with `file:line` and the options. Apply the simple
  fixes first so the question is about the rest only; continue with step 3 after the answer.

A finding marked **pre-existing** (a bug the change did not add) falls under CLAUDE.md "Bad code in
the way": do not fix it silently — collect it and ask the user fix / backlog / ignore in the final
report, and leave it out of this commit. Code that the reviewed commits added is **not**
pre-existing: it is part of the change, even though it is already committed.

## 3. decision-checker

Run the `decision-checker` subagent on the scope (`git diff <base>`), with one line on what the
change is meant to do (not why it is fine). For each finding:

- **stale entry / missing entry** → fix it (amend the entry, or add one with `record-decision`);
- **contradiction / silent removal** → stop and ask the user before committing: either the diff or
  the decision has to change, and that is their call.

## 4. Tests and checks

- `go test ./...` (and `go vet ./...`) when Go changed.
- `cd src/internal/frontend && bun run check && bun run test:unit` when the frontend changed.

A failure → fix it and rerun. If the fix is not obvious or would change behavior, stop and report.

## 5. Docs

CLAUDE.md "After any change", step 2: endpoints, config fields, env vars, patterns, added/removed
files → the matching doc in `docs/agents/`. A new API endpoint or web-app action → CLI parity (step
3). Translate any Portuguese you came across (CLAUDE.md "Everything in English").

## 6. Commit

- Nothing left uncommitted (the scope was only commits, and no step changed a file) → no commit;
  say so in the report.
- Stage the files of this change by name (`git add <paths>`, never `git add -A`); leave out anything
  that was already modified before the change started and is unrelated — ask if unsure.
- One **new** commit on the **current branch**, whatever it is (do not switch or create one). The
  reviewed commits stay as they are: no amend, no rebase, no squash. Message per CLAUDE.md "Commit
  style": `type: lowercase imperative`, subject only, no body, no trailer, the behavior rather than
  the file. When it only holds fixes to the reviewed commits, the subject says what the fix makes
  true, not "address review".
- Do not push.

## 7. Report (in Portuguese, short)

- the scope reviewed (base and the commits it covered);
- the commit hash and subject, or that nothing needed a commit;
- what simplify and code-review changed, one line each;
- decision-checker result (which entries it read, anything amended);
- test result;
- pre-existing findings awaiting fix / backlog / ignore, with `file:line`.
