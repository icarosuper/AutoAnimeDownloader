package daemon

import (
	"strings"
	"testing"

	"AutoAnimeDownloader/src/internal/anilist"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/nyaa"
	"AutoAnimeDownloader/src/internal/torrents"
)

// A pass over a movie downloads it once: with its episode skipped, whatever the reason, the top
// result of a new search must not be added.
func TestMovieIsOnlyDownloadedWhenItsEpisodeIsPending(t *testing.T) {
	hash := strings.Repeat("a", 40)
	key := files.EpisodeKey{AnimeID: 777, Episode: 1}
	record := files.EpisodeStruct{AnimeID: 777, EpisodeNumber: 1, EpisodeHash: hash, ManuallyManaged: true}

	listed := func() anilist.MediaList {
		return animeWithEpisodes(1, anilist.MediaStatusFinished, true, anilist.MediaFormatMovie)
	}
	unlisted := func() anilist.MediaList {
		return animeWithEpisodes(0, anilist.MediaStatusFinished, false, anilist.MediaFormatMovie)
	}
	with := func(ml anilist.MediaList, change func(*anilist.MediaList)) anilist.MediaList {
		change(&ml)
		return ml
	}
	watched := func(ml *anilist.MediaList) { ml.Progress = 1 }

	for _, tc := range []struct {
		name    string
		anime   anilist.MediaList
		saved   []files.EpisodeStruct
		blocked bool
		want    int
	}{
		{name: "pending", anime: listed(), want: 1},
		{name: "pending, no episode on AniList", anime: unlisted(), want: 1},
		{name: "downloaded", anime: listed(), saved: []files.EpisodeStruct{record}},
		{name: "downloaded, no episode on AniList", anime: unlisted(), saved: []files.EpisodeStruct{record}},
		{name: "watched", anime: with(listed(), watched)},
		{name: "watched, no episode on AniList", anime: with(unlisted(), watched)},
		{name: "blocked", anime: listed(), blocked: true},
		{name: "not aired yet", anime: with(listed(), func(ml *anilist.MediaList) {
			ml.Media.Status = anilist.MediaStatusNotYetReleased
			ml.Media.AiringSchedule.Nodes[0].TimeUntilAiring = 3600
		})},
		{name: "not released, no episode on AniList", anime: with(unlisted(), func(ml *anilist.MediaList) {
			ml.Media.Status = anilist.MediaStatusNotYetReleased
		})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var session []torrents.TorrentInfo
			if len(tc.saved) > 0 {
				session = append(session, torrents.TorrentInfo{Hash: hash})
			}
			searcher := searcherFor(nil, nil, nil, []nyaa.TorrentResult{{Name: "another release", MagnetLink: fakeMagnet(9004)}})

			result := processAnimeEpisodes(limitsConfig(), torrents.NewFakeBackend(), tc.anime, session, tc.saved, nil, map[files.EpisodeKey]bool{key: tc.blocked}, searcher, nil)

			if len(result.newEpisodes) != tc.want {
				t.Errorf("want %d downloads, got %+v", tc.want, result.newEpisodes)
			}
			if len(result.keysToDelete) != 0 {
				t.Errorf("want nothing deleted, got %v", result.keysToDelete)
			}
		})
	}
}
