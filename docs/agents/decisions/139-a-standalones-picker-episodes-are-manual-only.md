# 139. A standalone's picker episodes are manual only until a list adopts the anime

**Location:** `internal/files/filemanager.go` — `EpisodeStruct.ManualUntilListed`,
`ReleaseUntilListed`, `UnmanageEpisode`; `internal/daemon/standalone.go` — `magnetEpisodeRecord`
(sets it), `DownloadStandaloneAnimeWithMagnet` (saves through the merge) and `appendStandaloneAnimes`
(releases on adoption, skips a blacklisted one); `internal/daemon/verification.go` — `searchAnilist`
(passes `excluded_lists`); `internal/daemon/episodes.go` —
`mergeSavedEpisode`; `internal/api/endpoint_standalone_animes.go` — stop tracking without deleting
clears it. Pinned by `TestSearchAnilist_AdoptionReleasesThePickerRecords`,
`TestSearchAnilist_StandaloneNotAdoptedKeepsThePickerRecordsManual`,
`TestMergeSavedEpisode_ManualUntilListed`, `TestReleaseUntilListed`,
`TestUnmanageEpisode_ClearsManualUntilListed`,
`TestAppendStandaloneAnimes_BlacklistedAdoptionKeepsThePickerRecords`,
`TestDownloadStandaloneAnimeWithMagnet_KeepsAnExistingUserLock` and
`TestStandaloneRemove_KeepEpisodesMarksThemManuallyManaged`.

**What it looks like:** a second boolean next to `ManuallyManaged` that only changes what happens
once, at adoption. "Manual is manual" — why would the daemon ever turn it off by itself?

**Why it's right:** `ManuallyManaged` meant one thing — the user locked this episode — and the
standalone picker borrowed it for another: no list tracks the anime, so nothing may prune what the
user picked. The first reason lasts; the second ends when a list adopts the anime
([#49](049-standalone-anime-tracked-by-the-list-is-the.md) (b), (f)), but the flag stayed. Real case,
homelab, 2026-12: Bocchi the Rock! (130003) was added through the picker as a standalone, a list
adopted it on 2026-11-03, and when it went `COMPLETED` none of its 12 episodes could ever be cleaned,
by status or by progress. The detail screen showed every episode as a manual download, which the user
never made. The flag says which reason the lock has, so adoption can end exactly that one.

Rules:
- Not when the adopting entry is blacklisted (`excluded_lists`). That adoption means "keep what I
  downloaded, download nothing else" — the other Bocchi case, recorded in
  [#121](121-the-blacklist-deletes-what-the-daemon-downloaded.md) — and released records would be
  deleted by the blacklist. They stay manual; the standalone record is consumed either way.
- Only `magnetEpisodeRecord` sets it. A per-episode download on a standalone's detail screen is a
  user action like on any anime ([#121](121-the-blacklist-deletes-what-the-daemon-downloaded.md)) and
  stays locked.
- Stopping tracking without deleting files (`DELETE /standalone-animes/{id}`) turns the lock into the
  user's: the flag is cleared, so a list adopting the anime later does not release it.
- A merge keeps it only if no side carries a user lock (`mergeSavedEpisode`). The picker saves
  through that merge, not a bare `UpsertEpisodes`, so an episode the user had locked before the
  standalone add keeps its lock ([#27](027-saveepisodestofile-merges-by-hand-it-uses-neither.md)).
- Releasing an episode by hand (`/release`) clears both.

Accepted: records written before this field have no flag and stay locked after adoption. Telling a
picker record from a hand download after the fact would be a guess on the name and dates. Release
them with `animes release <id> <episode>`. A blacklisted adoption keeps the records manual for good:
the standalone record is consumed, so nothing releases them if the anime later leaves the blacklist —
that is not a missed release; release them by hand.

**Don't "fix" by:**
- Clearing `ManuallyManaged` on every record of an adopted anime: hand downloads would lose their
  lock, which #121 keeps on purpose.
- Not setting `ManuallyManaged` on picker records at all: while the anime is a standalone, the
  watched pruning would delete what the user just picked.
- Backfilling the flag on old records by heuristics: a wrong guess deletes a file the user kept.
