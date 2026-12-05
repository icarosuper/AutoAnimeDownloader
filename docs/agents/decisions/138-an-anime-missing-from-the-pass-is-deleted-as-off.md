# 138. An anime missing from the pass is deleted as off-list only when every list was read in full

**Location:** `internal/daemon/episodes.go` — `keepAbsentUnlessListsComplete`, called by
`handleSavedEpisodes` on what `identifyEpisodesNotInWatching` returns;
`internal/daemon/verification.go` — `listsComplete` (every configured account recorded in
`passLists` this pass, and `LoadStandaloneAnimes` succeeded) and the MAL loop that does not record a
partial list; `internal/anilist/mal.go` — `ErrPartialList`. Pinned by
`TestKeepAbsentUnlessListsComplete`, `TestHandleSavedEpisodes_IncompleteListsKeepAbsentAnimes`,
`TestHandleSavedEpisodes_StandaloneMissingFromPassIsKept`,
`TestAnimeVerification_FailedAccountKeepsAbsentAnimes` (`offlist_test.go`) and
`TestGetMALList_PartialHydrationKeepsWhatCameBack`.

**What it looks like:** a pass that keeps the files of animes nobody is watching any more, because
"some account failed". And a filter applied after `identifyEpisodesNotInWatching` instead of inside
it, with two maps that seem to say the same thing.

**Why it's right:** `identifyEpisodesNotInWatching` reads "not checked this pass" as "the user is done
with it". For an anime the pass **did** see, that is a decision made from data the pass has (the
episode is watched and outside the window). For an anime the pass **never** saw, it is a guess that
holds only if every list was read. It did not hold on 2026-10-25: one pass ran with no accounts
([#137](137-an-unreadable-configjson-stops-the-daemons-work-it.md)) and removed 61 torrents and
their records; 21 folders were orphaned on disk. The same shape was still open with a valid config:
`searchAnilist` skips a failed account and aborts only when the merged list is empty, so one account
failing next to another that answered made every anime of the first look dropped. Status deletion
already had the veto (`allAccountsAgreeOnDelete`); the off-list path had none.

So an anime missing from the pass is deleted only when the pass is complete:

- every configured account answered, fresh or from the cache. A cached list counts, the same choice
  status deletion makes with `ErrFromCache`: it is the account's last full answer;
- a MAL list where AniList refused to load some entries and had no stale copy of them
  (`ErrPartialList`, joined with `ErrFromCache` so the download side keeps using it) is **not** an
  answer. Like a failed account, it also keeps its previous answer for the webhook source filter
  ([#126](126-a-webhooks-anime-filter-is-resolved-when-it-fires.md));
- the standalone file was read. An anime in it that is missing from the pass failed to load from
  AniList (or AniList no longer knows the id); the user never took it off anything, so it is never
  an off-list candidate, complete pass or not.

The same `listsComplete` feeds the leftover digest, which had the same blind spot for standalones.

Accepted: while an account keeps failing, an anime really dropped from the lists stays on disk until
a pass reads everything. Two narrower partial MAL paths still count as a full answer: some ids served
stale and others with no copy at all (`GetMediaByIDs` returns plain `ErrFromCache`), and MAL ids that
could not be mapped to AniList and had no stale mapping (`GetMALEntries`). An anime with files on
disk was hydrated and mapped before, and both caches survive restarts in the snapshot, so neither
should miss one; mark them `ErrPartialList` too if one ever does. Not covered: a config whose accounts were removed on purpose is complete
with zero accounts (a standalone-only install is valid, [#49](049-standalone-anime-tracked-by-the-list-is-the.md)),
and the pass deletes every list anime's files. Checked on 2026-12-05 for an unintended way there and
none found, so there is no mass-delete brake: an unreadable config stops the daemon (#137); a failed
account makes the pass incomplete; a renamed or unknown AniList user gets an error (HTTP 500,
measured), not an empty list; a private list errors too; and an empty MAL list is already a failure
(`anilist.ErrMALEmpty`). An AniList account that answers with an **empty** list counts as an answer:
that is also what an account whose user moved everything out of `download_statuses` returns, and
treating it as a failure (as MAL does) would keep those files forever.

**Don't "fix" by:**
- Moving the check into `identifyEpisodesNotInWatching`: it is also the watched-episode pruning of
  animes the pass saw, which must keep working when an unrelated account fails.
- Recording a partial MAL list "because it was mostly there": what is missing from it is exactly what
  the cleanup would delete.
- Treating "no accounts configured" as incomplete: it is a valid setup, and the pass would never
  clean anything.
- Treating an empty AniList list as a failed account, like `ErrMALEmpty`: an account emptied on
  purpose would never be cleaned.
