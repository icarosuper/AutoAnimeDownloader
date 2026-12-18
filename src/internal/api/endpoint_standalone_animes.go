package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"AutoAnimeDownloader/src/internal/anilist"
	"AutoAnimeDownloader/src/internal/daemon"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/logger"
)

type StandaloneAnimeRequest struct {
	MediaID   int    `json:"media_id" example:"21"`
	Magnet    string `json:"magnet,omitempty"`
	Name      string `json:"name,omitempty"`
	NyaaID    int    `json:"nyaa_id,omitempty"`
	SizeBytes int64  `json:"size_bytes,omitempty"`
}

type StandaloneAnimeAddResponse struct {
	// Added is how many episodes entered the queue now. 0 is a normal response: an anime with
	// nothing aired yet (a NOT_YET_RELEASED id added through the CLI/API) is still tracked.
	// The toast translates that, not an error code.
	Added int `json:"added" example:"3"`
}

// blockReasonToErrorCode maps the block reason to the 409 error code. Same three reasons
// the search returns in block_reason.
var blockReasonToErrorCode = map[string]string{
	blockReasonStandalone: "ALREADY_STANDALONE",
	blockReasonTracked:    "ALREADY_TRACKED",
	blockReasonDownloaded: "ALREADY_DOWNLOADED",
}

func handleStandaloneAnimeAdd(server *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			JSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only POST method is allowed")
			return
		}

		var body StandaloneAnimeRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.MediaID <= 0 {
			JSONError(w, http.StatusBadRequest, "INVALID_BODY", "Body must be {\"media_id\": <positive int>}")
			return
		}

		config, err := server.FileManager.LoadConfigs()
		if err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to load config")
			JSONInternalError(w, err)
			return
		}

		// First because it does not depend on the network, and because without a library
		// the Ensure below would fail and the user would get an opaque 500 instead of the cause.
		if config.DownloadPath() == "" {
			JSONError(w, http.StatusConflict, "LIBRARY_NOT_CONFIGURED",
				"Configure the completed anime path before adding animes")
			return
		}

		// Also what validates that the id exists and is ANIME, and where the episode total
		// that blockReason needs comes from.
		media, err := anilist.GetMediaByID(body.MediaID, anilist.PriorityCritical)
		// Local cache serves whoever ALREADY went through the app (reactivating a removed
		// standalone). Anyone who never did has no stored entry and still hits the error —
		// this is the only screen that legitimately needs AniList up.
		if err != nil && !errors.Is(err, anilist.ErrFromCache) {
			logger.Logger.Error().Err(err).Int("media_id", body.MediaID).Msg("Failed to fetch media from AniList")
			JSONInternalError(w, err)
			return
		}
		if media == nil {
			JSONError(w, http.StatusNotFound, "ANIME_NOT_FOUND", "AniList does not know this media id")
			return
		}
		totalEpisodes := 0
		if media.Media.Episodes != nil {
			totalEpisodes = *media.Media.Episodes
		}

		guard, err := newStandaloneGuard(server.FileManager, config)
		if err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to build the standalone guard")
			JSONInternalError(w, err)
			return
		}
		if reason := guard.blockReason(body.MediaID, totalEpisodes); reason != "" {
			JSONError(w, http.StatusConflict, blockReasonToErrorCode[reason], standaloneBlockMessage(reason))
			return
		}

		if body.Magnet != "" {
			if !strings.HasPrefix(body.Magnet, "magnet:") {
				JSONError(w, http.StatusBadRequest, "INVALID_MAGNET", "Invalid or missing magnet link")
				return
			}
			// DownloadStandaloneAnimeWithMagnet writes the standalone id after the torrent
			// is accepted — the handler must not write it first.
			added, err := daemon.DownloadStandaloneAnimeWithMagnet(
				server.FileManager, server.Torrents, config,
				body.MediaID, body.Magnet, body.Name, body.NyaaID, body.SizeBytes,
			)
			if err != nil {
				logger.Logger.Error().Err(err).Int("media_id", body.MediaID).Msg("Failed to download the standalone anime")
				JSONDownloadError(w, err, "STANDALONE_DOWNLOAD_FAILED")
				return
			}
			JSONSuccess(w, http.StatusOK, StandaloneAnimeAddResponse{Added: added})
			return
		}

		if err := server.FileManager.AddStandaloneAnime(body.MediaID); err != nil {
			logger.Logger.Error().Err(err).Int("media_id", body.MediaID).Msg("Failed to save the standalone anime")
			JSONInternalError(w, err)
			return
		}

		// Synchronous, matching the episode-download POST: it is a single Nyaa search, and
		// returning the real number of queued episodes is worth more than an empty 202.
		added, err := daemon.DownloadStandaloneAnime(server.FileManager, server.Torrents, config, body.MediaID)
		if err != nil {
			logger.Logger.Error().Err(err).Int("media_id", body.MediaID).Msg("Failed to download the standalone anime")
			JSONDownloadError(w, err, "STANDALONE_DOWNLOAD_FAILED")
			return
		}

		JSONSuccess(w, http.StatusOK, StandaloneAnimeAddResponse{Added: added})
	}
}

func standaloneBlockMessage(reason string) string {
	switch reason {
	case blockReasonStandalone:
		return "This anime is already tracked as standalone"
	case blockReasonTracked:
		return "This anime is already in one of your AniList lists"
	case blockReasonDownloaded:
		return "This anime is already fully downloaded"
	}
	return "This anime cannot be added"
}

func handleStandaloneAnimeRemove(server *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			JSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only DELETE method is allowed")
			return
		}

		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || id <= 0 {
			JSONError(w, http.StatusBadRequest, "INVALID_ID", "Invalid anime ID")
			return
		}

		deleteEpisodes, err := parseBoolQueryParam(r, "delete_episodes")
		if err != nil {
			JSONError(w, http.StatusBadRequest, "INVALID_QUERY_PARAM", err.Error())
			return
		}

		if err := server.FileManager.RemoveStandaloneAnime(id); err != nil {
			logger.Logger.Error().Err(err).Int("media_id", id).Msg("Failed to remove the standalone anime")
			JSONInternalError(w, err)
			return
		}
		clearAnimeBlocks(server.FileManager, id)

		saved, err := server.FileManager.LoadSavedEpisodes()
		if err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to load saved episodes")
			JSONInternalError(w, err)
			return
		}

		var group []files.EpisodeStruct
		var keys []files.EpisodeKey
		for _, ep := range saved {
			if ep.AnimeID == id {
				group = append(group, ep)
				keys = append(keys, ep.Key())
			}
		}

		if deleteEpisodes {
			if err := daemon.RemoveEpisodesWithLinks(server.FileManager, server.Torrents, server.Librarian, keys); err != nil {
				logger.Logger.Error().Err(err).Int("media_id", id).Msg("Failed to delete the standalone anime episodes")
				JSONInternalError(w, err)
				return
			}
			JSONSuccess(w, http.StatusOK, nil)
			return
		}

		// Without delete_episodes the files stay — and ManuallyManaged is what protects them.
		// Without the standalone record the anime drops out of the pass, so its episodes would
		// hit identifyEpisodesNotInWatching on the next cycle and vanish from disk unasked.
		// A user lock now, not the picker's: a list adopting the anime later must not release it.
		for i := range group {
			group[i].ManuallyManaged = true
			group[i].ManualUntilListed = false
		}
		if err := server.FileManager.UpsertEpisodes(group); err != nil {
			logger.Logger.Error().Err(err).Int("media_id", id).Msg("Failed to mark the episodes as manually managed")
			JSONInternalError(w, err)
			return
		}

		JSONSuccess(w, http.StatusOK, nil)
	}
}

// clearAnimeBlocks drops every blocked episode of an anime the user stopped tracking. Deleting an
// episode always blocks it — that is how the loop is kept from downloading it again — so the
// blocks are bookkeeping of the tracking, not a preference: left behind, they only meant that
// adding the anime again silently never downloaded those episodes. Only this endpoint does it: the
// pass also drops a standalone id when the anime shows up in an AniList list, and there the
// anime is still tracked, so its blocks must stay. Best effort — a failure is logged, not returned.
func clearAnimeBlocks(fm FileManagerInterface, mediaID int) {
	blocked, err := fm.LoadBlockedEpisodes()
	if err != nil {
		logger.Logger.Warn().Err(err).Int("media_id", mediaID).Msg("Failed to load blocked episodes to clear them")
		return
	}
	for _, key := range blocked {
		if key.AnimeID != mediaID {
			continue
		}
		if err := fm.UnblockEpisode(key); err != nil {
			logger.Logger.Warn().Err(err).Int("media_id", mediaID).Int("episode", key.Episode).Msg("Failed to unblock episode of a removed standalone anime")
		}
	}
}
