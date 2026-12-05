# 132. Season and part are read from the synonyms that name the anime, never from one that is the title of its manga or novel

**Location:** `internal/anilist/anilist.go` — `Media.OwnSynonyms`; in `internal/daemon`,
`seasonPartOf` and `ExtractAnimeSeasonPart` (`helpers.go`) for the season/part reads. `processAnimeEpisodes` and `RunAnimeDebug`
compute `OwnSynonyms()` once, read season and part from it once, and hand them to the anime and
episode searches, `adoptCoveredEpisodes`, `partitionSearchResults` and `newPackAxis`; the preview
reads them once with `seasonPartOf`; `ManualDownloadEpisode` (`manual_download.go`) passes `OwnSynonyms()`
and the relations to `searchNyaaForSingleEpisode`, which reads season and part from them; pinned by
`TestExtractAnimeSeasonPart_SteelBallRun_SourceTitleSynonymIsNotAPart` and
`TestOwnSynonyms_KeepsSynonymWithoutMatchingSource` in `src/tests/unit/season_part_test.go`.

**What it looks like:** a synonym silently dropped before reading season and part, while the
dashboard search (`api/endpoint_animes.go`) still uses all of them.

**Why it's right:** AniList lists the source's title among the anime's synonyms. Steel Ball Run
(210482) has the synonym `JoJo's Bizarre Adventure: Part 7–Steel Ball Run`, which is exactly the
English title of its `ADAPTATION` manga. JoJo's "Part 7" numbers the manga's story arcs, but
`ExtractPart` read it as part 7 of the anime: the hard part filter of the episode search then
rejected every release (none says "Part 7"), and the wrong part also fed the pack search and the
offset gate ([#9](009-prequel-offset-gate-requires-part-2.md)). A synonym equal to the title of a
manga, novel or one-shot relation names the source, so its numbers count the source. Anime
synonyms keep feeding season and part as before — Kaguya-sama's "Season 2" is still read. For
dashboard search the source name is a fine hit, so that path keeps every synonym.

**Don't "fix" by:**
- Dropping synonyms from season/part extraction altogether: some sequels carry their season only in
  a synonym (Kaguya-sama 112641, Attack on Titan Final Season).
- Matching a JoJo-shaped pattern ("Part N–Title") in `rePartPatterns`: the same regex reads torrent
  names, and the evidence that the number is the source's is the relation, not the punctuation.
- Filtering in `ExtractAnimeSeasonPart` itself: it takes titles and synonyms only, and the anime
  search (`nyaaSearcher.searchAnime`) has no relations to pass — filtering at the `Media` keeps the
  signatures as they are.

**Amendment (2026-12-05):** one season read from an anime's own synonym is skipped too: a synonym
with no part marker whose season EQUALS the part read from the titles or another synonym. That is
the cour under another name. BAKI-DOU Part 2 (210032) has the titles `… Part 2` and the synonym
`BAKI-DOU: The Invincible Samurai Season 2` (native `第2クール`, "2nd cour"); season 2 was a hard
filter on the pack path, and every pack (Erai `Baki-dou - 14 ~ 25`, ToonsHub `S01E14-E25`) was
dropped. Measured over 185 AniList entries found by "Part N", "Cour N" and "Final Season": the rule
changes BAKI-DOU only. BEASTARS FINAL SEASON Part 1 (136880, synonym `BEASTARS Season 3`) keeps
season 3 because 3 is not the part, and synonyms that carry both markers (`Dr.STONE Season 3
Part 2`) are untouched. Titles are never second-guessed: NieR:Automata Ver1.1a (`Cour 2` / `2nd
Season`) still reads season 2. Pinned by
`TestExtractAnimeSeasonPart_BakiDouPart2_SeasonEqualToThePartIsTheCour` and
`TestExtractAnimeSeasonPart_Beastars_SynonymSeasonIsKept`. Accepted: a real "Season 2 Part 2" whose
season is only in a part-less synonym loses its season. With a TV prequel the search is then looser
(coverage decides). Without one (an all-ONA chain) [#96](096-a-first-season-entry-rejects-later-season-packs.md)
reads the entry as certainly season 1 and drops its S02 packs, so it can come back empty. None of
the 185 had that shape: the all-ONA sequels measured (Kengan Ashura Season 2 Part 2, 169692) carry
the season in the title. Don't widen it to any synonym season when a part exists (BEASTARS Part 1 loses
the packs found through season 3), and don't solve it by letting season-less packs through when the
season came from a synonym (Kaguya-sama's season 1 pack would cover a 1-12 window).
