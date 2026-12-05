package daemon

import (
	"AutoAnimeDownloader/src/internal/anilist"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/torrents"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// decisions/138: "missing from this pass" only means "taken off the lists" when every list was read.

func TestKeepAbsentUnlessListsComplete(t *testing.T) {
	watched := epKey(300, 1) // the pass saw anime 300: a watched episode outside its window
	absent := epKey(500, 1)  // the pass never saw anime 500
	solo := epKey(700, 1)    // a standalone the pass never saw (AniList failed to load it)
	watching := map[int]bool{300: true}
	standalone := map[int]bool{700: true}
	candidates := []files.EpisodeKey{watched, absent, solo}

	cases := []struct {
		name     string
		complete bool
		want     []files.EpisodeKey
	}{
		{"complete lists delete what left them, never a standalone", true, []files.EpisodeKey{watched, absent}},
		{"an incomplete list keeps every absent anime", false, []files.EpisodeKey{watched}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := keepAbsentUnlessListsComplete(candidates, watching, standalone, c.complete)
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestHandleSavedEpisodes_IncompleteListsKeepAbsentAnimes(t *testing.T) {
	const absentHash = "1111111111111111111111111111111111111111"
	const watchedHash = "2222222222222222222222222222222222222222"
	saved := []files.EpisodeStruct{
		{AnimeID: 500, EpisodeNumber: 1, EpisodeHash: absentHash},
		{AnimeID: 300, EpisodeNumber: 1, EpisodeHash: watchedHash},
	}
	fm := &mockFileManagerForEpisodes{}
	backend := fakeWithTorrents(absentHash, watchedHash)

	handleSavedEpisodes(fm, &files.Config{DeleteWatchedEpisodes: true}, backend, testLibrarian(), handleEpisodesData{
		savedEpisodes: saved,
		watching:      map[int]bool{300: true},
		listsComplete: false,
	})

	if _, ok := backend.Get(absentHash); !ok {
		t.Error("an anime missing from an incomplete pass must keep its torrent")
	}
	if containsID(fm.deletedEpisodeKeys, epKey(500, 1)) {
		t.Error("an anime missing from an incomplete pass must keep its record")
	}
	// The anime the pass did see is pruned as before: that decision used data the pass has.
	if _, ok := backend.Get(watchedHash); ok {
		t.Error("a watched episode of an anime in the pass is still pruned")
	}
}

func TestHandleSavedEpisodes_StandaloneMissingFromPassIsKept(t *testing.T) {
	const hash = "3333333333333333333333333333333333333333"
	fm := &mockFileManagerForEpisodes{}
	backend := fakeWithTorrents(hash)

	handleSavedEpisodes(fm, &files.Config{DeleteWatchedEpisodes: true}, backend, testLibrarian(), handleEpisodesData{
		savedEpisodes: []files.EpisodeStruct{{AnimeID: 700, EpisodeNumber: 1, EpisodeHash: hash}},
		watching:      map[int]bool{},
		listsComplete: true,
		standalone:    map[int]bool{700: true},
	})

	if _, ok := backend.Get(hash); !ok || len(fm.deletedEpisodeKeys) > 0 {
		t.Error("a standalone that failed to load is not off the lists; it must be kept")
	}
}

// mockAccounts answers every AniList request with a list holding one finished, fully watched anime
// (900: nothing to download, so no Nyaa search), except those naming a failing account, which get a
// 400. Not an empty list: a pass whose merged list is empty and has a failed account aborts.
func mockAccounts(t *testing.T, failing ...string) {
	t.Helper()
	restore := anilist.MockAniListDo(func(req *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(req.Body)
		for _, name := range failing {
			if strings.Contains(string(body), `"`+name+`"`) {
				return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"errors":[{"message":"boom"}]}`)), Header: make(http.Header)}, nil
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"Page":{"mediaList":[{"status":"CURRENT","progress":1,"media":{"id":900,"status":"FINISHED","episodes":1,"title":{"romaji":"Watched"}}}]}}}`)), Header: make(http.Header)}, nil
	})
	t.Cleanup(restore)
}

// The incident's shape through a whole pass: an anime on disk that no answering list has. With one
// account failing it stays; with every account answering it goes (the control that keeps the first
// half honest).
func TestAnimeVerification_FailedAccountKeepsAbsentAnimes(t *testing.T) {
	const hash = "4444444444444444444444444444444444444444"
	run := func(t *testing.T, failing ...string) (*lifecycleFM, torrents.TorrentBackend) {
		mockAccounts(t, failing...)
		fm := &lifecycleFM{
			configs: &files.Config{
				AnilistUsernames:      []string{"answers", "fails"},
				CompletedAnimePath:    t.TempDir(),
				CheckInterval:         10,
				DeleteWatchedEpisodes: true,
				DownloadStatuses:      []string{"CURRENT"},
				DownloadMediaStatuses: []string{"FINISHED"},
				AnimeIDsAreMediaIDs:   true,
			},
			saved: []files.EpisodeStruct{{AnimeID: 500, EpisodeNumber: 1, EpisodeHash: hash}},
		}
		backend := fakeWithTorrents(hash)
		state := NewState()
		AnimeVerification(context.Background(), fm, state, nil, backend, testLibrarian())
		// A pass that aborts deletes nothing either: it must finish for the assertions to mean anything.
		if err := state.GetLastCheckError(); err != nil {
			t.Fatalf("the pass must finish, got %v", err)
		}
		return fm, backend
	}

	t.Run("one account failed", func(t *testing.T) {
		fm, backend := run(t, "fails")
		if _, ok := backend.Get(hash); !ok || len(fm.deletedEpisodeKeys) > 0 {
			t.Error("the failed account may still have the anime: nothing may be deleted")
		}
	})
	t.Run("every account answered", func(t *testing.T) {
		fm, backend := run(t)
		if _, ok := backend.Get(hash); ok || !containsID(fm.deletedEpisodeKeys, epKey(500, 1)) {
			t.Error("an anime no answering list has was taken off the lists: it goes")
		}
	})
}
