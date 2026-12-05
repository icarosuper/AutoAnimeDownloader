# Files and torrents without a record are invisible

Found on 2026-12-01 while tracing 23 orphaned torrents on the homelab (incident of 2026-10-25, decisions/137). Not
started. Delete this file when it is fixed or dropped.

**Designed:** [untracked-files-alert](../superpowers/specs/2026-12-05-untracked-files-alert-design.md)
covers the download folder and the session. Library-only files stay out (see the spec's "Known
limit").

## Symptom

About 23 GiB sat orphaned for over a month and no screen showed it. It surfaced only because an
anime was in Jellyfin and not in the app:

- videos in the library that no record's `LibraryPaths` names;
- folders in `.torrents` named after a hash that no record and no torrent in the session has;
- a torrent seeding in the session with no record (`b1ef1497…`, "Dark Summoner" E01). It was
  organized at 02:39:04, so it had a record then. How it lost the record is NOT known.

## What to check

- A read-only report (endpoint, CLI command and screen, see CLI parity) listing the three kinds.
  Nothing deletes by itself: decisions/029 says the disk belongs to the user, and the library folder
  can hold videos the daemon never put there.
- Same inode means same file: a library video can be the hardlink of an orphan torrent folder, so
  sizes must not be added twice.
- Adopting an orphan back instead of deleting it: 13 Strawberry Marshmallow episodes were never
  watched. The folder's hash is enough to add the torrent again.
