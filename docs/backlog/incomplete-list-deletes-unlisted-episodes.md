# A config without its accounts deletes the episodes of every list anime

Found on 2026-12-01 while tracing 23 orphaned torrents on the homelab (incident of 2026-10-25, decisions/137). Not started. Delete this file when it is fixed or dropped.

The rest of this file's original problem is fixed: an anime missing from the pass is deleted only
when every list was read in full, and a standalone never is
([decisions/138](../agents/decisions/138-an-anime-missing-from-the-pass-is-deleted-as-off.md)).

## Symptom

Removing every AniList and MAL account from a valid config, by hand or through the API, leaves a
pass that is complete with zero accounts. Every list anime is then "off the lists", and with
`delete_watched_episodes` on (the default) the next pass deletes all their files and records.

## Cause

Zero accounts is a valid setup (a standalone-only install, decisions/049), so it can't be read as
"incomplete". Nothing tells "the user never had accounts" from "the user just removed them".

## What to check

- A brake when one pass is about to delete most of the library: stop and notify, or ask for a
  confirmation in the UI. Decide which.
- Whether `PUT /config` removing the last account should warn about what the next pass will delete.
