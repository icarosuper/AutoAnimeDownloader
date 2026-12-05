# An incomplete anime list deletes the episodes of whatever is missing from it

Found on 2026-12-01 while tracing 23 orphaned torrents on the homelab (incident of 2026-10-25, decisions/137). Not
started. Delete this file when it is fixed or dropped.

## Symptom

On 2026-10-25 a pass ran on a config recreated with the defaults: no accounts, 1 standalone anime.
It read "not in this pass" as "the user dropped it" and removed 61 torrents and their records. All
23 orphans whose removal is in the log come from that pass.

## Cause

`handleSavedEpisodes` (`src/internal/daemon/episodes.go`) deletes everything
`identifyEpisodesNotInWatching` returns: every saved episode the pass did not check and that is not
`ManuallyManaged`. It is gated only by `delete_watched_episodes` (on by default) and has no check
that the list is complete and no ceiling. Status deletion does have one: an account whose fetch
failed vetoes (`allAccountsAgreeOnDelete`).

An unreadable config no longer gets here (decisions/137). Still open, read in the code, not run:

- **One account fails, another answers.** `searchAnilist` logs, skips the failed account and errors
  only when the merged list is empty. The failed account's animes look unlisted.
- **`LoadStandaloneAnimes` fails.** The pass goes on with no standalone animes ("doesn't abort").
- **A standalone or MAL anime fails to hydrate** while AniList refuses requests: it is left out.
- **The accounts are removed from a valid config**, by hand or through the API.

This got worse with the root swap change of decisions/034: a kept record keeps its `LibraryPaths`,
so this cleanup deletes the real library file. In the incident the cleared paths are what saved it.

## What to check

- Skip the unlisted cleanup for the whole pass unless every source answered. `passLists.allRecordedSince`
  (used for `listsComplete`) already answers that for accounts; a cached list counts as an answer
  only if that is acceptable for a deletion. Standalone needs its own signal.
- What to do with no accounts at all, which is a valid setup (decisions/049).
- Whether a pass about to delete most of the library should also stop and notify.
