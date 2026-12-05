package daemon

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"AutoAnimeDownloader/src/internal/anilist"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/nyaa"
	"AutoAnimeDownloader/src/internal/torrents"
)

// mockAniListRouter answers the list query with listJSON and the media-by-id query with
// mediaJSON — searchAnilist with standalones does both.
func mockAniListRouter(t *testing.T, listJSON, mediaJSON string) func() {
	t.Helper()
	return anilist.MockAniListDo(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		payload := listJSON
		switch {
		case strings.Contains(string(body), "GetMediaByIDs"):
			payload = batchMediaJSON(mediaJSON)
		case strings.Contains(string(body), "GetMediaByID"):
			payload = mediaJSON
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(payload)),
			Header:     make(http.Header),
		}, nil
	})
}

// batchMediaJSON converts a GetMediaByID fixture (single Media) into the response GetMediaByIDs
// expects (Page.media[]) — both queries ask for the same fields, so the tests don't need two
// copies of each anime. Null Media becomes an empty list, which is how id_in returns a missing id.
func batchMediaJSON(mediaJSON string) string {
	var single struct {
		Data struct {
			Media json.RawMessage `json:"Media"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(mediaJSON), &single); err != nil || string(single.Data.Media) == "null" || len(single.Data.Media) == 0 {
		return `{"data":{"Page":{"media":[]}}}`
	}
	return `{"data":{"Page":{"media":[` + string(single.Data.Media) + `]}}}`
}

// mockEmptyNyaa keeps the tests off the network: the torrent list comes back empty.
func mockEmptyNyaa() func() {
	return nyaa.MockNyaaHttpGet(func(string) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`<html><body><table class="torrent-list"><tbody></tbody></table></body></html>`)),
			Header:     make(http.Header),
		}, nil
	})
}

func standaloneTestConfig() *files.Config {
	return &files.Config{
		AnilistUsernames:      []string{"user1"},
		CompletedAnimePath:    "/tmp/completed",
		DownloadStatuses:      []string{"CURRENT"},
		DownloadMediaStatuses: []string{"RELEASING", "FINISHED"},
		MaxEpisodesPerAnime:   12,
		EpisodeRetryLimit:     5,
	}
}

const listWithAnime100 = `{"data": {"Page": {"mediaList": [
	{"id": 1, "status": "CURRENT", "progress": 7, "customLists": {}, "media": {
		"id": 100, "format": "TV", "status": "RELEASING", "episodes": 12,
		"title": {"english": "Airing Anime", "romaji": "Airing Anime"},
		"synonyms": [], "relations": {"edges": []},
		"airingSchedule": {"nodes": []}
	}}
]}}}`

const mediaForAnime100 = `{"data": {"Media": {
	"id": 100, "format": "TV", "status": "RELEASING", "episodes": 12,
	"title": {"english": "Airing Anime", "romaji": "Airing Anime"},
	"synonyms": [], "relations": {"edges": []},
	"coverImage": {"large": "", "medium": ""},
	"airingSchedule": {"nodes": []}
}}}`

const mediaForAnime500 = `{"data": {"Media": {
	"id": 500, "format": "TV", "status": "RELEASING", "episodes": 24,
	"title": {"english": "Standalone Anime", "romaji": "Standalone Anime"},
	"synonyms": [], "relations": {"edges": []},
	"coverImage": {"large": "", "medium": ""},
	"airingSchedule": {"nodes": [{"id": 900, "episode": 1, "timeUntilAiring": -100, "airingAt": 1}]}
}}}`

// TestSearchAnilist_StandaloneAppendedAfterDedupe: a standalone missing from the lists enters
// the pass's universe, otherwise it is never verified again after being added.
func TestSearchAnilist_StandaloneAppended(t *testing.T) {
	defer mockAniListRouter(t, listWithAnime100, mediaForAnime500)()

	fm := &mockFileManagerForEpisodes{standaloneAnimes: []int{500}}
	resp, err := searchAnilist(fm, standaloneTestConfig(), []int{500})
	if err != nil {
		t.Fatalf("searchAnilist: %v", err)
	}

	byMedia := map[int]anilist.MediaList{}
	for _, ml := range resp.Data.Page.MediaList {
		byMedia[ml.Media.Id] = ml
	}
	if len(byMedia) != 2 {
		t.Fatalf("want 2 animes (list + standalone), got %d", len(byMedia))
	}
	if byMedia[500].Media.Id != 500 {
		t.Fatal("standalone 500 did not enter the pass")
	}
	if len(fm.removedStandalone) != 0 {
		t.Fatalf("a standalone outside the list must not be removed from the file, removed %v", fm.removedStandalone)
	}
}

// TestSearchAnilist_StandaloneAlsoInListDoesNotDuplicateNorResetProgress locks the order: the
// append happens AFTER the dedupe. If it came first, the synthetic Progress 0 would win
// (DedupeByMedia keeps the lowest) and the daemon would re-download already-watched episodes.
func TestSearchAnilist_StandaloneAlsoInListDoesNotDuplicateNorResetProgress(t *testing.T) {
	defer mockAniListRouter(t, listWithAnime100, mediaForAnime100)()

	fm := &mockFileManagerForEpisodes{standaloneAnimes: []int{100}}
	resp, err := searchAnilist(fm, standaloneTestConfig(), []int{100})
	if err != nil {
		t.Fatalf("searchAnilist: %v", err)
	}

	if len(resp.Data.Page.MediaList) != 1 {
		t.Fatalf("a standalone that is also on the list duplicated: %d entries", len(resp.Data.Page.MediaList))
	}
	if got := resp.Data.Page.MediaList[0].Progress; got != 7 {
		t.Fatalf("the real entry must win: want Progress 7, got %d", got)
	}
}

// TestSearchAnilist_StandaloneAdoptedByListIsRemovedFromFile: adopted by a list, the
// standalone record no longer has a purpose — and the file stops growing.
func TestSearchAnilist_StandaloneAdoptedByListIsRemovedFromFile(t *testing.T) {
	defer mockAniListRouter(t, listWithAnime100, mediaForAnime100)()

	fm := &mockFileManagerForEpisodes{standaloneAnimes: []int{100}}
	if _, err := searchAnilist(fm, standaloneTestConfig(), []int{100}); err != nil {
		t.Fatalf("searchAnilist: %v", err)
	}

	if !containsID(fm.removedStandalone, 100) {
		t.Fatalf("a standalone adopted by the list must leave the file, removed: %v", fm.removedStandalone)
	}
	if len(fm.standaloneAnimes) != 0 {
		t.Fatalf("the standalones file should be empty, got %v", fm.standaloneAnimes)
	}
}

// The Bocchi case (decisions/139): the picker's records were manual only because the anime was a
// standalone. Once a list adopts it they follow the list; a lock the user set stays.
func TestSearchAnilist_AdoptionReleasesThePickerRecords(t *testing.T) {
	defer mockAniListRouter(t, listWithAnime100, mediaForAnime100)()

	fm := &mockFileManagerForEpisodes{
		standaloneAnimes: []int{100},
		savedEpisodes: []files.EpisodeStruct{
			{AnimeID: 100, EpisodeNumber: 1, ManuallyManaged: true, ManualUntilListed: true},
			{AnimeID: 100, EpisodeNumber: 2, ManuallyManaged: true}, // a hand download
			{AnimeID: 200, EpisodeNumber: 1, ManuallyManaged: true, ManualUntilListed: true},
		},
	}
	if _, err := searchAnilist(fm, standaloneTestConfig(), []int{100}); err != nil {
		t.Fatalf("searchAnilist: %v", err)
	}

	if ep := fm.savedEpisodes[0]; ep.ManuallyManaged || ep.ManualUntilListed {
		t.Errorf("the picker record of the adopted anime must turn automatic, got %+v", ep)
	}
	if !fm.savedEpisodes[1].ManuallyManaged {
		t.Error("a hand download stays manual after adoption")
	}
	if !fm.savedEpisodes[2].ManuallyManaged {
		t.Error("another standalone's picker record is not touched")
	}
}

// Still a standalone, nothing is released: the records keep protecting what the user picked.
func TestSearchAnilist_StandaloneNotAdoptedKeepsThePickerRecordsManual(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForAnime100)()

	fm := &mockFileManagerForEpisodes{standaloneAnimes: []int{100}}
	if _, err := searchAnilist(fm, standaloneTestConfig(), []int{100}); err != nil {
		t.Fatalf("searchAnilist: %v", err)
	}
	if len(fm.releasedUntilListed) != 0 {
		t.Errorf("nothing may be released while the anime is a standalone, released: %v", fm.releasedUntilListed)
	}
}

// TestSearchAnilist_StandaloneOutsideDownloadStatusesStays: an anime in PLANNING does not
// appear in the set the daemon processes, so the standalone record remains the only reason
// it is verified — and the most obvious use case of the feature.
func TestSearchAnilist_StandaloneOutsideDownloadStatusesStays(t *testing.T) {
	// The list (filtered by download_statuses server-side) comes back empty: the anime is in
	// PLANNING on AniList, but the daemon only searches CURRENT.
	defer mockAniListRouter(t, `{"data": {"Page": {"mediaList": []}}}`, mediaForAnime500)()

	fm := &mockFileManagerForEpisodes{standaloneAnimes: []int{500}}
	resp, err := searchAnilist(fm, standaloneTestConfig(), []int{500})
	if err != nil {
		t.Fatalf("searchAnilist: %v", err)
	}

	if len(resp.Data.Page.MediaList) != 1 || resp.Data.Page.MediaList[0].Media.Id != 500 {
		t.Fatalf("a standalone outside download_statuses must be processed, got %+v", resp.Data.Page.MediaList)
	}
	if len(fm.removedStandalone) != 0 {
		t.Fatalf("a standalone outside download_statuses must not leave the file, removed %v", fm.removedStandalone)
	}
}

// TestDownloadStandaloneAnime_DoesNotDeleteTheRestOfTheLibrary locks why
// DownloadStandaloneAnime does not call handleSavedEpisodes: with delete_watched_episodes on
// and only one anime's episodes in hand, identifyEpisodesNotInWatching would delete the rest.
func TestDownloadStandaloneAnime_DoesNotDeleteTheRestOfTheLibrary(t *testing.T) {
	defer mockAniListRouter(t, `{"data": {"Page": {"mediaList": []}}}`, mediaForAnime500)()

	defer mockEmptyNyaa()()

	configs := standaloneTestConfig()
	configs.DeleteWatchedEpisodes = true

	// Library with 3 animes already saved: none of them can vanish because of the add.
	fm := &mockFileManagerForEpisodes{savedEpisodes: []files.EpisodeStruct{
		{EpisodeNumber: 1, AnimeID: 10, EpisodeHash: "h1"},
		{EpisodeNumber: 2, AnimeID: 20, EpisodeHash: "h2"},
		{EpisodeNumber: 3, AnimeID: 30, EpisodeHash: "h3"},
	}}
	backend := torrents.NewFakeBackend()

	if _, err := DownloadStandaloneAnime(fm, backend, configs, 500); err != nil {
		t.Fatalf("DownloadStandaloneAnime: %v", err)
	}

	if len(fm.deletedEpisodeKeys) != 0 {
		t.Fatalf("adding a standalone must not delete any episode, deleted %v", fm.deletedEpisodeKeys)
	}
}

// TestAppendStandaloneAnimes_InjectsSavedProgress: without progress, after the first pack the
// standalone stops forever — nothing is ever "watched", pruning never runs and the rotation
// has nothing to move it.
func TestAppendStandaloneAnimes_InjectsSavedProgress(t *testing.T) {
	defer mockAniListRouter(t, `{"data": {"Page": {"mediaList": []}}}`, mediaForAnime500)()

	fm := &mockFileManagerForEpisodes{settings: map[int]files.AnimeSettings{500: {Progress: 48}}}

	merged := appendStandaloneAnimes(fm, nil, []int{500}, nil)

	if len(merged) != 1 {
		t.Fatalf("want 1 anime, got %d", len(merged))
	}
	if merged[0].Progress != 48 {
		t.Errorf("want Progress 48, got %d", merged[0].Progress)
	}
	if got := firstEpisodeToConsider(merged[0], nil); got != 49 {
		t.Errorf("the list must start at 49, got %d", got)
	}
}

// TestAppendStandaloneAnimes_NoSettingsMeansZeroProgress: with no AnimeSettings saved,
// Progress 0 — the previous behavior.
func TestAppendStandaloneAnimes_NoSettingsMeansZeroProgress(t *testing.T) {
	defer mockAniListRouter(t, `{"data": {"Page": {"mediaList": []}}}`, mediaForAnime500)()

	merged := appendStandaloneAnimes(&mockFileManagerForEpisodes{}, nil, []int{500}, nil)

	if len(merged) != 1 || merged[0].Progress != 0 {
		t.Errorf("want Progress 0, got %+v", merged)
	}
}

// TestDownloadStandaloneAnime_UnknownMedia: an id AniList does not know must not become a
// silent download.
func TestDownloadStandaloneAnime_UnknownMedia(t *testing.T) {
	defer mockAniListRouter(t, `{"data": {"Page": {"mediaList": []}}}`, `{"data": {"Media": null}}`)()

	fm := &mockFileManagerForEpisodes{}
	if _, err := DownloadStandaloneAnime(fm, torrents.NewFakeBackend(), standaloneTestConfig(), 999999); err == nil {
		t.Fatal("want an error for an unknown media id")
	}
}

const standaloneMagnet = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"

const emptyAniListPage = `{"data": {"Page": {"mediaList": []}}}`

func TestDownloadStandaloneAnimeWithMagnet_WritesOnlyCoveredEpisodes(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForFrierenSeason2)()

	fm := &mockFileManagerForEpisodes{}
	backend := torrents.NewFakeBackend()
	name := "[SubsPlease] Frieren Season 2 (01-12) [1080p]"

	n, err := DownloadStandaloneAnimeWithMagnet(fm, backend, standaloneTestConfig(), 700, standaloneMagnet, name, 0, 0)
	if err != nil {
		t.Fatalf("DownloadStandaloneAnimeWithMagnet: %v", err)
	}
	if n != 12 {
		t.Fatalf("want 12 saved episodes, got %d", n)
	}
	if !containsID(fm.standaloneAnimes, 700) {
		t.Fatalf("standalone id 700 missing, got %v", fm.standaloneAnimes)
	}
	if len(backend.List()) != 1 {
		t.Fatalf("want torrent in session, got %d", len(backend.List()))
	}
	if len(fm.savedEpisodes) != 12 {
		t.Fatalf("want 12 saved episodes on disk, got %d", len(fm.savedEpisodes))
	}
	seen := map[int]bool{}
	for _, ep := range fm.savedEpisodes {
		if ep.EpisodeNumber < 1 || ep.EpisodeNumber > 12 {
			t.Errorf("uncovered episode %d was saved", ep.EpisodeNumber)
		}
		if !ep.IsBatch || ep.BatchStart != 1 || ep.BatchEnd != 12 {
			t.Errorf("episode %d: want IsBatch 1-12, got IsBatch=%v %d-%d", ep.EpisodeNumber, ep.IsBatch, ep.BatchStart, ep.BatchEnd)
		}
		if !ep.ManuallyManaged || !ep.ManualUntilListed {
			t.Errorf("episode %d: want ManuallyManaged until a list adopts the anime", ep.EpisodeNumber)
		}
		if ep.EpisodeHash == "" {
			t.Errorf("episode %d: empty hash", ep.EpisodeNumber)
		}
		seen[ep.EpisodeNumber] = true
	}
	for i := 1; i <= 12; i++ {
		if !seen[i] {
			t.Errorf("missing covered episode %d", i)
		}
	}
}

func TestDownloadStandaloneAnimeWithMagnet_UnknownRangeWritesNoEpisodes(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForAnime500)()

	fm := &mockFileManagerForEpisodes{}
	backend := torrents.NewFakeBackend()

	n, err := DownloadStandaloneAnimeWithMagnet(fm, backend, standaloneTestConfig(), 500, standaloneMagnet, "[SubsPlease] Standalone Anime [1080p]", 0, 0)
	if err != nil {
		t.Fatalf("DownloadStandaloneAnimeWithMagnet: %v", err)
	}
	if n != 0 {
		t.Fatalf("want 0 episodes for an unknown range, got %d", n)
	}
	if !containsID(fm.standaloneAnimes, 500) {
		t.Fatalf("standalone id 500 missing, got %v", fm.standaloneAnimes)
	}
	if len(backend.List()) != 1 {
		t.Fatalf("want torrent in session, got %d", len(backend.List()))
	}
	if len(fm.savedEpisodes) != 0 {
		t.Fatalf("unknown range must write no episode records, got %v", fm.savedEpisodes)
	}
}

func TestDownloadStandaloneAnimeWithMagnet_AddFailureDoesNotWriteID(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForAnime500)()

	fm := &mockFileManagerForEpisodes{}
	backend := torrents.NewFakeBackend()
	backend.AddErr = fmt.Errorf("refused")

	n, err := DownloadStandaloneAnimeWithMagnet(fm, backend, standaloneTestConfig(), 500, standaloneMagnet, "[SubsPlease] Standalone Anime (01-12) [1080p]", 0, 0)
	if err == nil {
		t.Fatal("want an error when the torrent add is refused")
	}
	if n != 0 {
		t.Fatalf("want 0 episodes, got %d", n)
	}
	if len(fm.standaloneAnimes) != 0 {
		t.Fatalf("standalone id must stay absent, got %v", fm.standaloneAnimes)
	}
	if len(fm.savedEpisodes) != 0 {
		t.Fatalf("want no episodes, got %v", fm.savedEpisodes)
	}
	if len(backend.List()) != 0 {
		t.Fatalf("refused add must leave the session empty, got %d torrents", len(backend.List()))
	}
}

func TestDownloadStandaloneAnimeWithMagnet_SaveFailureRollsBackID(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForFrierenSeason2)()

	fm := &mockFileManagerForEpisodes{upsertErr: fmt.Errorf("disk full")}
	backend := torrents.NewFakeBackend()

	n, err := DownloadStandaloneAnimeWithMagnet(fm, backend, standaloneTestConfig(), 700, standaloneMagnet, "[SubsPlease] Frieren Season 2 (01-12) [1080p]", 0, 0)
	if err == nil {
		t.Fatal("want an error when episode save fails")
	}
	if n != 0 {
		t.Fatalf("want 0 episodes on rollback, got %d", n)
	}
	if containsID(fm.standaloneAnimes, 700) {
		t.Fatalf("save failure must remove the standalone id, still have %v", fm.standaloneAnimes)
	}
	if !containsID(fm.removedStandalone, 700) {
		t.Fatalf("want RemoveStandaloneAnime(700), got %v", fm.removedStandalone)
	}
	if len(backend.List()) != 1 {
		t.Fatalf("rollback leaves the torrent, got %d", len(backend.List()))
	}
}

func TestDownloadStandaloneAnimeWithMagnet_MovieWritesAiredRecords(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForMovie600)()

	fm := &mockFileManagerForEpisodes{}
	backend := torrents.NewFakeBackend()

	n, err := DownloadStandaloneAnimeWithMagnet(fm, backend, standaloneTestConfig(), 600, standaloneMagnet, "[SubsPlease] Standalone Movie [1080p]", 0, 0)
	if err != nil {
		t.Fatalf("DownloadStandaloneAnimeWithMagnet: %v", err)
	}
	if n != 1 {
		t.Fatalf("want 1 movie record, got %d", n)
	}
	if !containsID(fm.standaloneAnimes, 600) {
		t.Fatalf("standalone id 600 missing, got %v", fm.standaloneAnimes)
	}
	if len(backend.List()) != 1 {
		t.Fatalf("want torrent in session, got %d", len(backend.List()))
	}
	if len(fm.savedEpisodes) != 1 {
		t.Fatalf("want 1 saved episode, got %d", len(fm.savedEpisodes))
	}
	ep := fm.savedEpisodes[0]
	if ep.IsBatch || ep.BatchStart != 0 || ep.BatchEnd != 0 {
		t.Errorf("movie record must not be a pack: IsBatch=%v %d-%d", ep.IsBatch, ep.BatchStart, ep.BatchEnd)
	}
	if ep.EpisodeNumber != 1 || !ep.ManuallyManaged {
		t.Errorf("want episode 1 ManuallyManaged, got %+v", ep)
	}
}

// A one-episode SPECIAL, as AniList returns Mushoku Tensei's "Eris the Goblin Slayer" (141534).
const mediaForOneEpisodeSpecial = `{"data": {"Media": {
	"id": 141534, "format": "SPECIAL", "status": "FINISHED", "episodes": 1,
	"title": {"english": "Eris the Goblin Slayer", "romaji": "Eris no Goblin Toubatsu"},
	"synonyms": [], "relations": {"edges": []},
	"coverImage": {"large": "", "medium": ""},
	"airingSchedule": {"nodes": [{"id": 901, "episode": 1, "timeUntilAiring": -100, "airingAt": 1}]}
}}}`

// A one-episode entry whose release names no number is still covered: it can only be episode 1.
// Measured on 2026-11-07: the Erai-raws release of 141534 downloaded but never reached the library
// because no record was written for it.
func TestDownloadStandaloneAnimeWithMagnet_OneEpisodeEntryRecordsEpisodeOne(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForOneEpisodeSpecial)()

	fm := &mockFileManagerForEpisodes{}
	name := "[Erai-raws] Mushoku Tensei - Isekai Ittara Honki Dasu Part 2 - Eris the Goblin Slayer [1080p][Multiple Subtitle]"

	n, err := DownloadStandaloneAnimeWithMagnet(fm, torrents.NewFakeBackend(), standaloneTestConfig(), 141534, standaloneMagnet, name, 0, 0)
	if err != nil {
		t.Fatalf("DownloadStandaloneAnimeWithMagnet: %v", err)
	}
	if n != 1 || len(fm.savedEpisodes) != 1 {
		t.Fatalf("want 1 record, got n=%d records=%v", n, fm.savedEpisodes)
	}
	ep := fm.savedEpisodes[0]
	if ep.EpisodeNumber != 1 || ep.EpisodeHash == "" || ep.IsBatch {
		t.Errorf("want episode 1, with hash, not a batch; got %+v", ep)
	}
}

// With no name in the request the range is read from the magnet's dn — what a client that sends
// only the magnet gets.
func TestDownloadStandaloneAnimeWithMagnet_EmptyNameFallsBackToMagnetDN(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForFrierenSeason2)()

	fm := &mockFileManagerForEpisodes{}
	magnet := standaloneMagnet + "&dn=" + url.QueryEscape("[SubsPlease] Frieren Season 2 (01-12) [1080p]")

	n, err := DownloadStandaloneAnimeWithMagnet(fm, torrents.NewFakeBackend(), standaloneTestConfig(), 700, magnet, "", 0, 0)
	if err != nil {
		t.Fatalf("DownloadStandaloneAnimeWithMagnet: %v", err)
	}
	if n != 12 {
		t.Fatalf("want the 12 episodes the dn declares, got %d", n)
	}
}

// decisions/121 over decisions/139: a standalone adopted by a blacklisted entry keeps its picker
// records manual — "keep what I downloaded, download nothing else". Released, the blacklist would
// delete them.
func TestAppendStandaloneAnimes_BlacklistedAdoptionKeepsThePickerRecords(t *testing.T) {
	fm := &mockFileManagerForEpisodes{
		standaloneAnimes: []int{100, 200},
		savedEpisodes: []files.EpisodeStruct{
			{AnimeID: 100, EpisodeNumber: 1, ManuallyManaged: true, ManualUntilListed: true},
			{AnimeID: 200, EpisodeNumber: 1, ManuallyManaged: true, ManualUntilListed: true},
		},
	}
	merged := []anilist.MediaList{
		{Media: anilist.Media{Id: 100}, CustomLists: anilist.CustomLists{"AutoDownloader": true}},
		{Media: anilist.Media{Id: 200}, CustomLists: anilist.CustomLists{"AutoDownloader": false}},
	}

	appendStandaloneAnimes(fm, merged, []int{100, 200}, []string{"AutoDownloader"})

	if !fm.savedEpisodes[0].ManuallyManaged {
		t.Error("adopted while blacklisted: the picker record must stay manual")
	}
	if fm.savedEpisodes[1].ManuallyManaged {
		t.Error("adopted by a list that doesn't exclude it: the picker record turns automatic")
	}
	if !containsID(fm.removedStandalone, 100) || !containsID(fm.removedStandalone, 200) {
		t.Errorf("both standalone records are consumed either way (decisions/121), removed: %v", fm.removedStandalone)
	}
}

// The picker goes through the merge: an episode the user had locked by hand before keeps a lock
// that adoption never releases (decisions/027).
func TestDownloadStandaloneAnimeWithMagnet_KeepsAnExistingUserLock(t *testing.T) {
	defer mockAniListRouter(t, emptyAniListPage, mediaForFrierenSeason2)()

	fm := &mockFileManagerForEpisodes{savedEpisodes: []files.EpisodeStruct{
		{AnimeID: 700, EpisodeNumber: 3, EpisodeHash: "old", ManuallyManaged: true},
	}}
	name := "[SubsPlease] Frieren Season 2 (01-12) [1080p]"
	if _, err := DownloadStandaloneAnimeWithMagnet(fm, torrents.NewFakeBackend(), standaloneTestConfig(), 700, standaloneMagnet, name, 0, 0); err != nil {
		t.Fatalf("DownloadStandaloneAnimeWithMagnet: %v", err)
	}
	for _, ep := range fm.savedEpisodes {
		want := ep.EpisodeNumber != 3
		if !ep.ManuallyManaged || ep.ManualUntilListed != want {
			t.Errorf("episode %d: manual=%v until_listed=%v, want until_listed=%v", ep.EpisodeNumber, ep.ManuallyManaged, ep.ManualUntilListed, want)
		}
	}
}
