package daemon

import (
	"AutoAnimeDownloader/src/internal/anilist"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/logger"
	"AutoAnimeDownloader/src/internal/nyaa"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// dropStats counts what the search filters discarded in one call.
//
// It exists because "the list came back empty" has three different causes and only the counter tells
// them apart: the last verification's report must be able to say "eight candidates, all above 3 GB"
// instead of "no torrent found" — which is true too, and is the least actionable answer of the three.
// Input is how many came in, BEFORE any filter.
type dropStats struct {
	Input     int
	BySize    int
	BySeeders int
}

type nyaaSearchFunc func(title string) ([]nyaa.TorrentResult, error)

type nyaaSearcher struct {
	searchAnime         func(titles anilist.Title, synonyms []string, episodes []int) []nyaa.TorrentResult
	searchSingleEpisode func(ep anilist.AiringNode, titles anilist.Title, synonyms []string, relations anilist.MediaRelations, format anilist.MediaFormat, totalEpisodes int) []nyaa.TorrentResult
	searchMovie         func(titles anilist.Title, isFormatMovie bool) []nyaa.TorrentResult
	// packRange reads a pack's REAL range from the Nyaa detail page. Separate from the searches
	// because it isn't one: it runs after the filter and the sorting, only for the pack the name
	// doesn't resolve, and only for the few the choice actually considers (see packSet).
	// totalEpisodes is the AniList entry total (isolated total+1 extras, decisions/113).
	packRange func(tr nyaa.TorrentResult, totalEpisodes int) (nyaa.BatchInfo, bool)
	// misses holds the per-episode searches that came back empty, so a dead episode isn't asked
	// again every check_interval (see searchMisses). nil = search every episode every time: the
	// manual download and the tests.
	misses *searchMisses
}

func defaultNyaaSearcher() nyaaSearcher {
	return nyaaSearcher{
		searchAnime:         searchNyaaForAnime,
		searchSingleEpisode: searchNyaaForSingleEpisode,
		searchMovie:         searchNyaaForMovie,
		packRange: func(tr nyaa.TorrentResult, total int) (nyaa.BatchInfo, bool) {
			return nyaa.PackFileRange(tr.DetailURL, total)
		},
		misses: episodeMisses,
	}
}

const (
	missFirstWait = time.Hour
	missMaxWait   = 24 * time.Hour
)

// searchMisses remembers, per episode, when its per-episode search may run again after coming back
// empty. The wait doubles on each miss (1h, 2h, 4h ... up to 24h): a swarm that's dead now is dead
// ten minutes from now too, and asking again every check_interval was most of the pass's traffic
// against Nyaa (decisions/100). The anime search still runs every pass, so a pack or a live
// episode that shows up is caught there without waiting.
//
// Package state in memory, like stalledTorrents: a restart forgets the misses, and the price is
// one full search per episode.
type searchMisses struct {
	mu    sync.Mutex
	byKey map[files.EpisodeKey]searchMiss
}

type searchMiss struct {
	count   int
	retryAt time.Time
	// stats is what the last real search cut, so a skipped episode keeps the same report row.
	stats dropStats
}

var episodeMisses = &searchMisses{byKey: map[files.EpisodeKey]searchMiss{}}

// packDetail binds the AniList entry total into packRange. Nil when tests leave packRange unset,
// so packSet spends no detail budget.
func packDetail(searcher nyaaSearcher, totalEpisodes int) func(nyaa.TorrentResult) (nyaa.BatchInfo, bool) {
	if searcher.packRange == nil {
		return nil
	}
	return func(tr nyaa.TorrentResult) (nyaa.BatchInfo, bool) {
		return searcher.packRange(tr, totalEpisodes)
	}
}

// due reports whether the episode may be searched now, and the stats of its last miss.
func (m *searchMisses) due(key files.EpisodeKey, now time.Time) (bool, dropStats) {
	m.mu.Lock()
	defer m.mu.Unlock()
	miss, ok := m.byKey[key]
	return !ok || !now.Before(miss.retryAt), miss.stats
}

func (m *searchMisses) record(key files.EpisodeKey, now time.Time, stats dropStats) {
	m.mu.Lock()
	defer m.mu.Unlock()
	miss := m.byKey[key]
	miss.count++
	wait := missMaxWait
	if miss.count <= 5 {
		wait = min(missFirstWait<<(miss.count-1), missMaxWait)
	}
	miss.retryAt = now.Add(wait)
	miss.stats = stats
	m.byKey[key] = miss
}

func (m *searchMisses) clear(key files.EpisodeKey) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.byKey, key)
}

// filterBySize discards torrents above maxGB (GiB). maxGB <= 0 turns the filter off.
//
// It runs AFTER the priority sort and keeps the order, so the chosen one is still the best among
// those that fit. Size == 0 passes: it's nyaa.parseSize's value when Nyaa changes the column format,
// and discarding an unknown size would trade "sometimes downloads a big torrent" for "downloads
// nothing" — a parsing bug would become a silent standstill.
func filterBySize(results []nyaa.TorrentResult, maxGB float64) ([]nyaa.TorrentResult, int) {
	if maxGB <= 0 || len(results) == 0 {
		return results, 0
	}
	maxBytes := int64(maxGB * 1024 * 1024 * 1024)
	filtered := make([]nyaa.TorrentResult, 0, len(results))
	for _, tr := range results {
		if tr.Size == 0 {
			logger.Logger.Debug().Str("torrent", tr.Name).Msg("Size filter: unknown size, passing without check")
			filtered = append(filtered, tr)
			continue
		}
		if tr.Size > maxBytes {
			logger.Logger.Debug().
				Str("torrent", tr.Name).
				Int64("size_bytes", tr.Size).
				Int64("max_bytes", maxBytes).
				Msg("Size filter: discarding torrent above the size ceiling")
			continue
		}
		filtered = append(filtered, tr)
	}
	return filtered, len(results) - len(filtered)
}

// filterBySeeders discards torrents with fewer than minSeeders. minSeeders <= 0 turns the filter off.
//
// Same contract as filterBySize (runs after the sort, keeps the order). Here, unlike the size, an
// unreadable seeders count counts as 0 and is DISCARDED with the default of 1: Nyaa's seeders column
// is the only sign that someone is seeding, and a torrent without a seeder never downloads — letting
// it pass trades "doesn't pick this one" for "locks the episode on a dead torrent", which is exactly
// what happened with the only candidate for Naruto Shippuuden episode 3 (0 peers).
func filterBySeeders(results []nyaa.TorrentResult, minSeeders int) ([]nyaa.TorrentResult, int) {
	if minSeeders <= 0 || len(results) == 0 {
		return results, 0
	}
	filtered := make([]nyaa.TorrentResult, 0, len(results))
	for _, tr := range results {
		if seeders := nyaa.ParseSeeders(tr.Seeders); seeders < minSeeders {
			logger.Logger.Debug().
				Str("torrent", tr.Name).
				Int("seeders", seeders).
				Int("min_seeders", minSeeders).
				Msg("Seeders filter: discarding torrent below the seeders floor")
			continue
		}
		filtered = append(filtered, tr)
	}
	return filtered, len(results) - len(filtered)
}

// filterSearchResults applies the two search filters (size ceiling + seeders floor) in the order the
// four search points need them, and returns what each one cut.
func filterSearchResults(results []nyaa.TorrentResult, maxGB float64, minSeeders int) ([]nyaa.TorrentResult, dropStats) {
	bySize, sizeDropped := filterBySize(results, maxGB)
	final, seedersDropped := filterBySeeders(bySize, minSeeders)
	return final, dropStats{Input: len(results), BySize: sizeDropped, BySeeders: seedersDropped}
}

func buildTitleVariants(titles anilist.Title) []string {
	var romaji, english string
	if titles.Romaji != nil {
		romaji = *titles.Romaji
	}
	if titles.English != nil {
		english = *titles.English
	}
	return nyaa.GenerateSearchTitleVariants(romaji, english)
}

func searchNyaaWithVariants(titles anilist.Title, searchFn nyaaSearchFunc, logLabel string) []nyaa.TorrentResult {
	variants := buildTitleVariants(titles)

	for i, variant := range variants {
		logger.Logger.Debug().
			Str("title", variant).
			Int("attempt", i+1).
			Int("total_attempts", len(variants)).
			Msgf("Attempting %s search with title variant", logLabel)

		result, err := searchFn(variant)
		if err != nil {
			logger.Logger.Debug().
				Err(err).
				Str("title", variant).
				Int("attempt", i+1).
				Msgf("Error searching Nyaa for %s", logLabel)
			continue
		}
		if result != nil {
			logger.Logger.Info().
				Str("title", variant).
				Int("torrents_found", len(result)).
				Int("attempt", i+1).
				Msgf("Found %s torrents on Nyaa", logLabel)
			return result
		}
	}

	return nil
}

// totalEpisodes goes to nyaa only to decide the query's zero-padding (0 = unknown).
func searchNyaaForSingleEpisode(ep anilist.AiringNode, titles anilist.Title, synonyms []string, relations anilist.MediaRelations, format anilist.MediaFormat, totalEpisodes int) []nyaa.TorrentResult {
	season, part := ExtractAnimeSeasonPart(titles, synonyms)

	results := searchNyaaWithVariants(titles, func(title string) ([]nyaa.TorrentResult, error) {
		return nyaa.ScrapNyaa(title, ep.Episode, season, part, totalEpisodes)
	}, "single episode")

	if len(results) > 0 {
		return results
	}

	// Offset fallback: converts relative progress into the absolute number for fansubs with
	// continuous numbering. Only applies when part >= 2 (mandatory gate).
	if offset := ComputeEpisodeOffset(format, relations, part); offset > 0 {
		results = searchNyaaWithVariants(titles, func(title string) ([]nyaa.TorrentResult, error) {
			return nyaa.ScrapNyaa(title, ep.Episode+offset, season, nil, totalEpisodes)
		}, "single episode (offset fallback)")
	}
	if len(results) > 0 {
		return results
	}

	// Split-entry fallback: AniList cut one show into "<Base> - 1st STAGE" and "<Base> - 2nd & 3rd
	// STAGE", groups release it as "<Base> - NN" counting on from the first entry
	// (decisions/131). No season or part: the base title has neither.
	if base, offset, ok := splitEntryContinuation(titles, relations); ok {
		results = searchNyaaWithVariants(anilist.Title{Romaji: &base}, func(title string) ([]nyaa.TorrentResult, error) {
			return nyaa.ScrapNyaa(title, ep.Episode+offset, nil, nil, totalEpisodes)
		}, "single episode (split-entry fallback)")
	}

	return results
}

// splitEntryContinuation finds the PREQUEL whose romaji title is this entry's with another " - "
// suffix ("<Base> - 1st STAGE" vs "<Base> - 2nd & 3rd STAGE"), and returns the shared base and the
// episodes of every same-base entry before this one. An ONA prequel counts whatever the entry's own
// format (ComputeEpisodeOffset counts one only under an ONA entry) — the shared base, not the format,
// is the evidence that both entries are one show — but a movie never does: it is not an episode of
// the count.
//
// Both suffixes must carry an ordinal, the entry's later than the prequel's, and the chain must
// reach the ordinal-1 entry (decisions/131). A suffix without one ("Arc A-hen" / "Arc B-hen") names
// an arc that groups may number per entry, and shifting it would grab another season's episode.
// When the prequel is not the first ("2nd & 3rd STAGE" before "4th-6th STAGE"), the relation nodes
// carry no relations of their own, so the prequel is fetched by id and the walk goes on through
// same-base prequels, summing, until the ordinal-1 one. Steel Ball Run 4th-6th STAGE (220622) gets
// 11 + 1 = 12, where Erai's count stopped. A chain that does not get there gives no offset: only the
// direct prequel's episodes would land on that prequel's own finale.
func splitEntryContinuation(titles anilist.Title, relations anilist.MediaRelations) (string, int, bool) {
	if titles.Romaji == nil {
		return "", 0, false
	}
	base, suffix, ok := nyaa.CutTitleSuffix(*titles.Romaji)
	if !ok {
		return "", 0, false
	}
	ordinal, ok := suffixOrdinal(suffix)
	if !ok || ordinal < 2 {
		return "", 0, false
	}
	offset := 0
	for range maxSplitChain {
		node, n, ok := sameBasePrequel(relations, base, ordinal)
		if !ok {
			return "", 0, false
		}
		offset += *node.Episodes
		if n == 1 {
			return base, offset, true
		}
		relations, ok = fetchPrequelRelations(node.Id)
		if !ok {
			return "", 0, false
		}
		ordinal = n
	}
	return "", 0, false
}

// maxSplitChain bounds the walk: one hop per entry before this one. Steel Ball Run needs two.
const maxSplitChain = 4

// sameBasePrequel is the episode-counting PREQUEL with the same base title and the highest ordinal
// below the entry's, plus that ordinal: the direct predecessor, so a relation list that also names an
// earlier stage does not make the walk skip the stage in between, whatever the edge order.
func sameBasePrequel(relations anilist.MediaRelations, base string, below int) (anilist.MediaRelationNode, int, bool) {
	var best anilist.MediaRelationNode
	bestN := 0
	for _, edge := range relations.Edges {
		node := edge.Node
		if edge.RelationType != "PREQUEL" || node.Episodes == nil || *node.Episodes <= 0 || node.Title.Romaji == nil ||
			!slices.Contains([]anilist.MediaFormat{anilist.MediaFormatTV, anilist.MediaFormatTVShort, anilist.MediaFormatONA}, node.Format) {
			continue
		}
		prequelBase, prequelSuffix, ok := nyaa.CutTitleSuffix(*node.Title.Romaji)
		if !ok || !strings.EqualFold(prequelBase, base) {
			continue
		}
		if n, ok := suffixOrdinal(prequelSuffix); ok && n < below && n > bestN {
			best, bestN = node, n
		}
	}
	return best, bestN, bestN > 0
}

// fetchPrequelRelations reads a prequel's own relations. A var so the tests feed the chain without
// AniList. GetMediaByID caches per id; Critical because it runs inside the pass's search.
var fetchPrequelRelations = func(id int) (anilist.MediaRelations, bool) {
	if id == 0 { // a node from a query that does not ask for the id
		return anilist.MediaRelations{}, false
	}
	ml, err := anilist.GetMediaByID(id, anilist.PriorityCritical)
	if err != nil && !errors.Is(err, anilist.ErrFromCache) {
		logger.Logger.Warn().Err(err).Int("media_id", id).Msg("Could not fetch a split entry's prequel; no offset this time")
		return anilist.MediaRelations{}, false
	}
	if ml == nil {
		return anilist.MediaRelations{}, false
	}
	return ml.Media.Relations, true
}

// reSuffixOrdinal reads the first ordinal of a title suffix: "2nd & 3rd STAGE" → 2, "Part 1" → 1,
// "First Season" → 1. A bare number is not one ("Arc 2-hen" could be anything).
var reSuffixOrdinal = regexp.MustCompile(`(?i)\b(?:(\d{1,2})(?:st|nd|rd|th)|(first|second|third)|(?:stage|part|season|cour)\s*(\d{1,2}))\b`)

func suffixOrdinal(suffix string) (int, bool) {
	m := reSuffixOrdinal.FindStringSubmatch(suffix)
	if m == nil {
		return 0, false
	}
	switch {
	case m[1] != "":
		n, err := strconv.Atoi(m[1])
		return n, err == nil
	case m[2] != "":
		return map[string]int{"first": 1, "second": 2, "third": 3}[strings.ToLower(m[2])], true
	default:
		n, err := strconv.Atoi(m[3])
		return n, err == nil
	}
}

func searchNyaaForMovie(titles anilist.Title, isFormatMovie bool) []nyaa.TorrentResult {
	return searchNyaaWithVariants(titles, func(title string) ([]nyaa.TorrentResult, error) {
		return nyaa.ScrapNyaaForMovie(title, isFormatMovie)
	}, "movie")
}

// searchNyaaForAnime is the single search per anime: it returns packs and episodes in the same list
// (see nyaa.ScrapNyaaForAnime).
func searchNyaaForAnime(titles anilist.Title, synonyms []string, episodes []int) []nyaa.TorrentResult {
	season, part := ExtractAnimeSeasonPart(titles, synonyms)
	return searchNyaaWithVariants(titles, func(title string) ([]nyaa.TorrentResult, error) {
		return nyaa.ScrapNyaaForAnime(title, episodes, season, part)
	}, "anime")
}

func rankSeriesResults(results []nyaa.TorrentResult, finished bool) []nyaa.TorrentResult {
	if finished {
		return nyaa.SortFinishedSeriesResults(results)
	}
	return results
}
