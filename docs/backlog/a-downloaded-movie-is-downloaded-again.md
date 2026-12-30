# A movie that is already downloaded is downloaded again

Found on 2026-12-29 while testing the macOS launchd agent. Not started. Delete this file when it is
fixed or dropped.

## Symptom

A pass over a movie with nothing pending still adds a torrent for it. When the best search result is
the torrent the movie already has, `Session.Add` reuses it and nobody notices. When it is another one,
the daemon downloads the movie a second time and the saved record moves to the new hash. The old files
stay on disk, reported as "Untracked files: no record and no torrent own this".

Seen with a standalone movie added with a hand-picked magnet (`POST /api/v1/standalone-animes`): the
download had finished and was in the library, and the first pass after a restart replaced it with the
top Nyaa result. The log shows "Created fake episode for movie download" right before.

## Cause

`resolveMovie` (`src/internal/daemon/episodes.go`) makes up episode 1 when the pending list is empty.
That is meant for a movie without an episode list, but the list is also empty when `selectEpisodes`
skipped the only episode, because it is already downloaded. `resolveMovie` can't tell the two apart.

## What to check

- Make up the episode only when AniList gives the movie no episode at all, not when its episode was
  skipped
- From reading the code, not reproduced: a watched or a blacklisted movie also leaves the pending list
  empty, so it should be downloaded again too. A watched one may be cut before `selectEpisodes`
  (`firstEpisodeToConsider`), so an empty `episodes` alone does not mean "no episode at all"
- `make debug-anime` does not show the bug: `debug.go` returns before `resolveMovie` when nothing is
  pending. It has to keep mirroring the real pass (decisions/058)
- A regression test: a movie with a saved record and its torrent in the session, and a search whose top
  result has another hash, must add nothing
