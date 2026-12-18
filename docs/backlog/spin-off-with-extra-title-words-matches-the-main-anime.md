# A spin-off whose name adds words to the anime's title matches as the anime itself

Found on 2026-12-18 while looking at the torrent picker for Nia Liston: The Merciless Maiden
(AniList 206949). Not started. Delete this file when it is fixed or dropped.

## Symptom

The picker offered `[CenturyZeta] Kyouran Reijou Nia Liston Short Story Lynokis wa Mita - 01-04
(1080p)` as the recommended pack for the main series. It is a different work: YouTube shorts
that the fansub translates weekly. Nothing in the pipeline tells it apart from the anime.

## Cause

`titleMatchesQuery` (`nyaa/nyaa_match.go`) only checks that the query's words are in the torrent
name. Extra words after the title ("Short Story Lynokis wa Mita") never count against a row.
Checked in isolation: `titleMatchesQuery(name, "kyouran reijou nia liston")` is `true`, and
`ExtractBatchInfo` reads the range as 1–4.

## Impact

- **Picker:** the pack shows up as a candidate, and when it's the only one it is "Recommended".
  For a `RELEASING` anime the picker no longer opens (decisions/108, rule 6), but `FINISHED` and
  `HIATUS` titles can still hit this.
- **Daemon packs:** with more than one episode pending, `pickBatches` takes any pack that covers
  the window. If this pack is on a page the search fetched, episodes 1–4 would come from the
  shorts. In the 2026-12-18 debug run (`make debug-anime ID=206949`) the pack was not on page 1
  (sorted by seeders, it has 7), so the daemon picked the SubsPlease singles.
- **Daemon singles:** a single like `… Short Story Lynokis wa Mita - 05` would also match
  episode 5. It loses on health to the real release (SubsPlease has hundreds of seeders). It
  would only win if the real episode were missing or had almost no seeders.

## What to check

- How to reject a row that has a subtitle after the title without breaking real names that add
  words (e.g. `S01E05 Episode Title`, `(Kyouran Reijou Nia Liston, Multi-Subs)`, a season name,
  `The Merciless Maiden`). The words sit in the same spot as the anime's own synonyms.
- Whether AniList relations (the short has its own entry? `SPIN_OFF`/`SIDE_STORY`) could give a
  list of known spin-off titles to exclude, the way the sequel handling uses relations.
- Pin it with the name above in a `titleMatchesQuery` test before changing anything.
