# `make dev` starts the installed daemon instead of the one it built

Found on 2026-12-29 while testing the macOS package. Not started. Delete this file when it is fixed
or dropped.

## Symptom

With the app installed, `make dev` builds `build/autoanimedownloader-daemon` and then runs the
installed one, without saying so. `/api/v1/status` answers the release version instead of `dev`, and
code changes do not show up.

## Cause

`scripts/dev.sh` ends in `autoanimedownloader start`, and `Start` (`src/internal/cli/process.go`)
prefers the systemd unit or the launchd agent over the daemon binary it was given. Seen on macOS; on
Linux it follows from the same code, not tested.

## What to check

- `make dev` should run the binary it just built. Both daemons use port 8091 and
  `~/.autoAnimeDownloader`, so the installed one has to be stopped first, and the user told so
- `autoanimedownloader stop` has to stop the dev daemon afterwards, and `start` go back to the
  installed one
- `make sandbox` is not affected: it starts its own binary on another port and data dir
