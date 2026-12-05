# Library videos no record names are invisible

Found on 2026-12-01 while tracing 23 orphaned torrents on the homelab (incident of 2026-10-25, decisions/137). Not started. Delete this file when it is fixed or dropped.

The download folder and the torrent session are covered by the `untracked_files` alert
([decisions/140](../agents/decisions/140-files-nothing-owns-are-reported-never-deleted-and.md)).
What is left:

## Symptom

A video in the library folder that no record's `LibraryPaths` names, with no torrent folder behind
it, shows up nowhere. On the homelab: Magic Repo Man E01–E02 (2.6 GiB), found only because the
anime was in Jellyfin and not in the app.

## Cause

The library is the user's folder (hand-placed videos, Jellyfin's `.nfo`), so the alert leaves it
out on purpose: there is no marker of "the daemon made this".

## What to check

- A read-only report (endpoint, CLI command and screen, see CLI parity) instead of an alert: the
  user reads it when they want, so hand-placed files are not noise.
- Adopting an orphan back instead of deleting it: 13 Strawberry Marshmallow episodes were never
  watched. A torrent folder's hash is enough to add the torrent again.
- How the Dark Summoner E01 torrent (`b1ef1497…`) lost its record after being organized at
  02:39:04 is still not known.
