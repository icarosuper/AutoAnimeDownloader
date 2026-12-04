# A split entry whose prequel is not the first stage is never found

Found on 2026-12-04 while checking whether Steel Ball Run 4th-6th STAGE (AniList 220622) would hit
the same miss as 2nd & 3rd STAGE (210482). Not started. Delete this file when it is fixed or dropped.

Deadline: episode 1 airs around 2027-06-25 (AniList `airingAt` 1813910400). Move this to TODO.md
before then.

## Symptom

`JoJo no Kimyou na Bouken: Steel Ball Run - 4th-6th STAGE` will fail every cycle with "No torrent
found", the same way 2nd & 3rd STAGE did before decisions/131.

## Cause

The groups count straight through every stage. On Nyaa today, Erai-raws ended the previous entry
at `JoJo no Kimyou na Bouken: Steel Ball Run - 12` (1st STAGE = 1 ep, 2nd & 3rd STAGE = 11 eps).
Episode 1 of 4th-6th STAGE will almost certainly be `Steel Ball Run - 13`. The TVDB-style rows
(`S06E..`) are rejected by the season filter, as they should be.

None of the three searches in `searchNyaaForSingleEpisode` (`src/internal/daemon/search.go`) gets
there:

- the normal query and the offset fallback contain "4th 6th stage" and have no season or part;
- `splitEntryContinuation` requires the prequel's suffix ordinal to be 1. Here the PREQUEL is
  `- 2nd & 3rd STAGE` (ordinal 2), so it returns `ok=false` (checked against the real AniList
  response for 220622).

Relaxing the ordinal check alone is wrong. The offset would be only the direct prequel's 11
episodes, so episode 1 would search `- 12`, the previous entry's finale (listed under "Don't fix by" in
[decisions/131](../agents/decisions/131-a-split-anilist-entry-is-searched-by-its-shared.md)).

## What to check

- Sum the whole chain of same-base entries back to the ordinal-1 one (1 + 11 = 12). The list query's
  relation nodes carry no relations of their own, so this needs either one more relation level in
  the AniList query or a lookup only when the prequel's ordinal is ≥ 2 (cache it, AniList is
  rate-limited).
- Amend decisions/131 (record-decision skill): the "prequel must be ordinal 1" rule becomes
  "the chain must reach ordinal 1".
- Pin it with a test built from the real 220622 titles and relations, and a golden-set case once
  episodes are out.
- The pack path is still left out (decisions/131, organize offset), so a fully pending entry
  downloads one by one.
