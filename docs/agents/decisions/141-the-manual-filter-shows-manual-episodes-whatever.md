# 141. The Manual filter shows manual episodes whatever user is picked

**Location:** `internal/api/endpoint_animes.go` — `AnimeInfo.EpisodesManual`;
`frontend/src/lib/utils/status.ts` — `scopeToAccounts` (`keepManual`), `accountCounts`;
`frontend/src/routes/Status.svelte` — `manualCount`, the "Manual · N" chip;
`cmd/cli/animes_filter.go` — `scopeToAccounts` (`animes --manual`). Pinned by
`TestHandleAnimes_CountsManualEpisodes`, `TestAnimesManualFilterIgnoresAccount` (CLI),
`scopeToAccounts` and `accountCounts` in `status.utils.test.ts` and `Status — manual filter` in
`Status.filters.test.ts`.

**What it looks like:** every other filter narrows what the user filter kept
([#125](125-the-dashboard-user-filter-re-projects-progress.md)), and this one brings animes back. With alice picked, turning Manual on can
show an anime no list of hers has.

**Why it's right:** a manual episode is a lock on a file, and no automatic cleanup deletes it
([#121](121-the-blacklist-deletes-what-the-daemon-downloaded.md)). The files belong to the disk, not to an account. The ones worth finding are
those the user forgot, and they are typically on animes that went `DROPPED` or `COMPLETED`, which
no account has in a download status, so #125's membership hides them. Real case, homelab,
2026-12: The Ice Guy and His Cool Female Colleague (151252) was dropped on 2026-12-24 and its 12
episodes (3.8 GB) stayed, because its records predate `ManualUntilListed`
([#139](139-a-standalones-picker-episodes-are-manual-only.md)). The dashboard showed it as "Up to date" with nothing under Standalone.

- An anime a picked account does track is still projected onto that account, as in #125. Only the
  untracked ones keep the combined progress.
- The count on the button is what turning it on would show, so it ignores the user pick too. Under
  Manual, each account's count in the user menu does the same.
- Picker records still waiting for a list (`ManualUntilListed`) are counted too: until a list adopts
  the anime, nothing deletes them either.
- The chip shows without the filter: whoever forgot a download won't think of filtering for it.
- It is a toggle next to Unwatched, not a type next to Standalone: standalone is where the anime
  comes from, manual is a lock on each episode ([#49](049-standalone-anime-tracked-by-the-list-is-the.md) (h)). An anime on a list can have
  manual episodes, and the types are one-of.

**Don't "fix" by:**
- Applying the user filter first "like the other filters": the forgotten animes disappear.
- Reusing `is_standalone`: an adopted standalone loses it and can keep its locks.
- Showing it as a warning, or notifying about it: many locks are the user's choice.
