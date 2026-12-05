# Removing a torrent or a record after a library path change leaves its files behind

Found on 2026-12-01 while tracing 23 orphaned torrents on the homelab (incident of 2026-10-25, decisions/137). Not
started. Delete this file when it is fixed or dropped.

## Symptom

The pass of 2026-10-25 logged 61 "Removed torrent (seeding copy)". 26 of those folders are still on
the HDD: 5 were downloaded again later and have a record, 21 have none. "Magic Repo Man" E01 and E02
were orphaned in the library too.

## Cause

- **Torrent half:** the session is opened at the configured path, then `backend.Remove` deletes the
  data under THAT path. With the session at `~/Animes/.torrents` and the data on the HDD there was
  nothing to delete, no error came back, and the log said removed.
- **Library half:** `RemoveFromLibrary` treats a missing file as success. E01 and E02 were organized
  while the path was wrong, so that is where their `LibraryPaths` must have pointed (deduced from the
  log order, the records are gone). Deleting them three days later did not touch the HDD files.

A legitimate library folder change goes through the same code.

## What to check

- Whether `Remove` can tell that the torrent's folder was not there, and keep the record or warn.
- Whether the record should store the download root it was added under.
- Whether `completed_anime_path` should warn when the new folder does not hold the old data.
