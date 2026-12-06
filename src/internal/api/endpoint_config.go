package api

import (
	"AutoAnimeDownloader/src/internal/daemon"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/logger"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

// ConfigUpdateResponse is what PUT /config answers.
type ConfigUpdateResponse struct {
	Message string `json:"message"`
	// OldDownloadFolder is set when completed_anime_path changed and the previous download folder
	// still holds torrent data: the torrents will download again at the new path and the old copy
	// is left behind. The save already happened; this is the warning the UI and the CLI show.
	OldDownloadFolder *OldDownloadFolder `json:"old_download_folder,omitempty"`
}

type OldDownloadFolder struct {
	Path string `json:"path"`
}

// oldDownloadFolderLeft reports the previous download folder when the library moved and that folder
// still holds data. Moving the folder first and then repointing the config is the way that keeps the
// data (decisions/034); a non-nil answer means it was not done, and nothing else would tell the user.
func oldDownloadFolderLeft(oldPath string) *OldDownloadFolder {
	if !daemon.DownloadFolderHasData(oldPath) {
		return nil
	}
	return &OldDownloadFolder{Path: oldPath}
}

// sameDir reports whether a and b name the same folder: the same cleaned path, or two spellings
// (a symlink, a bind mount) of one existing folder.
func sameDir(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}

func handleConfig(server *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleGetConfig(server)(w, r)
		case http.MethodPut:
			handleUpdateConfig(server)(w, r)
		default:
			JSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Only GET and PUT methods are allowed")
		}
	}
}

func handleGetConfig(server *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		configs, err := server.FileManager.LoadConfigs()
		if err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to load configs")
			JSONInternalError(w, err)
			return
		}

		JSONSuccess(w, http.StatusOK, configs)
	}
}

func handleUpdateConfig(server *Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var config files.Config
		if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to decode config JSON")
			JSONError(w, http.StatusBadRequest, "INVALID_JSON", "Invalid JSON format")
			return
		}

		// The anilist_username -> anilist_usernames migration is NOT repeated here: LoadConfigs
		// migrates once, on write (decisions/090). A body that still sends the singular
		// key is persisted and cured on the next read.

		// anilist_usernames is NOT validated: an install that only uses standalone animes
		// never configures an account (decisions/049).

		if config.CompletedAnimePath == "" {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Completed anime path is required")
			return
		}

		// The library is built with hardlinks; not every filesystem supports them. Probe at
		// save time, with the same function the runtime uses.
		if server.Librarian != nil {
			if err := server.Librarian.ProbePath(config.CompletedAnimePath); err != nil {
				JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
				return
			}
		}

		if config.CheckInterval <= 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Check interval must be greater than 0")
			return
		}

		// max_episodes_per_anime accepts 0 = no cap, aligned with the project's other caps
		// (max_batch_torrent_size_gb, min_seeders, watched_episodes_to_keep).
		if config.MaxEpisodesPerAnime < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Max episodes per anime must be non-negative")
			return
		}

		if config.EpisodeRetryLimit < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Episode retry limit must be non-negative")
			return
		}

		if config.WatchedEpisodesToKeep < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Watched episodes to keep must be non-negative")
			return
		}

		if config.MaxConcurrentDownloads < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Max concurrent downloads must be non-negative")
			return
		}

		if config.MaxBatchTorrentSizeGB < 0 || config.MaxEpisodeTorrentSizeGB < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Torrent size limits must be non-negative")
			return
		}

		if config.MinSeeders < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Min seeders must be non-negative")
			return
		}

		if config.MaxSearchPages < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Max search pages must be non-negative")
			return
		}

		if config.MinFreeDiskGB < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Min free disk space must be non-negative")
			return
		}

		if config.Notifications.BatchWindowSeconds < 0 {
			JSONError(w, http.StatusBadRequest, "VALIDATION_ERROR", "Notification batch window must be non-negative")
			return
		}

		// Read before the save, to tell whether disable_seeding or the library path changed (below).
		previous, err := server.FileManager.LoadConfigs()
		if err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to load configs")
			JSONInternalError(w, err)
			return
		}

		if err := server.FileManager.SaveConfigs(&config); err != nil {
			logger.Logger.Error().Err(err).Msg("Failed to save configs")
			JSONInternalError(w, err)
			return
		}

		pathChanged := previous != nil && !sameDir(previous.DownloadPath(), config.DownloadPath())

		// Apply the limit immediately: without this, lowering concurrent downloads would
		// only take effect on the next check pass (10 min by default), which reads as
		// the field not working.
		if server.Torrents != nil {
			server.Torrents.SetMaxActiveDownloads(config.MaxConcurrentDownloads)
			// Same for disable_seeding: the session only picks it up when it is rebuilt, and waiting
			// for the next pass would keep uploading for up to check_interval after it was turned on.
			// Only when it changed, and never with the path: a download path change is the pass's job.
			// Moving the session here would start the downloads at the new path before the user read
			// the old_download_folder warning, and rebuilding it at the old path would read a library
			// the user already moved as a swap (decisions/034). An incomplete config has no session
			// yet; the first pass builds it right.
			server.Torrents.SetUploadDisabled(config.DisableSeeding)
			if path := config.DownloadPath(); path != "" && !pathChanged && (previous == nil || previous.DisableSeeding != config.DisableSeeding) {
				if _, err := server.Torrents.Ensure(path); err != nil {
					logger.Logger.Warn().Err(err).Msg("Failed to apply disable_seeding to the torrent session; the next pass retries")
				}
			}
		}

		resp := ConfigUpdateResponse{Message: "Configuration updated successfully"}
		if pathChanged {
			if old := oldDownloadFolderLeft(previous.DownloadPath()); old != nil {
				logger.Logger.Warn().Str("old", old.Path).Str("new", config.DownloadPath()).
					Msg("The library moved but the old download folder still holds data: the torrents will download again at the new path. Move the old folder there to keep it")
				resp.OldDownloadFolder = old
			}
		}
		JSONSuccess(w, http.StatusOK, resp)
	}
}
