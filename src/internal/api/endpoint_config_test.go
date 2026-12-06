package api

import (
	"AutoAnimeDownloader/src/internal/daemon"
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/torrents"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// stubLibrarian is a files.Librarian for testing config validation (ProbePath behavior).
type stubLibrarian struct {
	probeErr error
}

func (s *stubLibrarian) Organize(files.OrganizeRequest) ([]string, error) { return nil, nil }
func (s *stubLibrarian) RemoveFromLibrary(string) error                   { return nil }
func (s *stubLibrarian) RemoveFolderIfNoVideo(string) error               { return nil }
func (s *stubLibrarian) ProbePath(completedPath string) error             { return s.probeErr }

type mockFileManager struct {
	configs           *files.Config
	episodes          []files.EpisodeStruct
	blockedEpisodes   []files.EpisodeKey
	standaloneAnimes  []int
	addStandaloneErr  error
	loadErr           error
	saveErr           error
	loadEpisodesErr   error
	saveEpisodesErr   error
	deleteEpisodesErr error
	animeSettings     map[int]files.AnimeSettings
}

func (m *mockFileManager) LoadConfigs() (*files.Config, error) {
	if m.loadErr != nil {
		return nil, m.loadErr
	}
	if m.configs == nil {
		return &files.Config{
			AnilistUsernames:      []string{"testuser"},
			CompletedAnimePath:    "/tmp/completed",
			CheckInterval:         10,
			MaxEpisodesPerAnime:   12,
			EpisodeRetryLimit:     5,
			DeleteWatchedEpisodes: true,
			ExcludedLists:         []string{},
			DownloadStatuses:      []string{"CURRENT", "REPEATING"},
			DownloadMediaStatuses: []string{"RELEASING", "FINISHED"},
			DeleteStatuses:        []string{},
		}, nil
	}
	return m.configs, nil
}

func (m *mockFileManager) SaveConfigs(config *files.Config) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.configs = config
	return nil
}

func (m *mockFileManager) LoadSavedEpisodes() ([]files.EpisodeStruct, error) {
	if m.loadEpisodesErr != nil {
		return nil, m.loadEpisodesErr
	}
	return m.episodes, nil
}

func (m *mockFileManager) SaveEpisodesToFile(episodes []files.EpisodeStruct) error {
	if m.saveEpisodesErr != nil {
		return m.saveEpisodesErr
	}
	m.episodes = episodes
	return nil
}

// UpsertEpisodes updates in place (matching by EpisodeID) and appends what is new, like the
// real FileManager — a mock that simply replaced the list would make a "mark episode" test
// pass by wiping every other episode.
func (m *mockFileManager) UpsertEpisodes(episodes []files.EpisodeStruct) error {
	if m.saveEpisodesErr != nil {
		return m.saveEpisodesErr
	}
	for _, updated := range episodes {
		found := false
		for i, existing := range m.episodes {
			if existing.EpisodeNumber == updated.EpisodeNumber {
				m.episodes[i] = updated
				found = true
				break
			}
		}
		if !found {
			m.episodes = append(m.episodes, updated)
		}
	}
	return nil
}

func (m *mockFileManager) DeleteEpisodesFromFile(keys []files.EpisodeKey) error {
	if m.deleteEpisodesErr != nil {
		return m.deleteEpisodesErr
	}
	// Simple implementation for testing
	newEpisodes := []files.EpisodeStruct{}
	for _, ep := range m.episodes {
		found := false
		for _, k := range keys {
			if ep.Key() == k {
				found = true
				break
			}
		}
		if !found {
			newEpisodes = append(newEpisodes, ep)
		}
	}
	m.episodes = newEpisodes
	return nil
}

func (m *mockFileManager) DeleteEmptyFolders(completedAnimeSaveFolder string) error {
	return nil
}

func (m *mockFileManager) LoadBlockedEpisodes() ([]files.EpisodeKey, error) {
	return m.blockedEpisodes, nil
}

func (m *mockFileManager) BlockEpisode(key files.EpisodeKey) error {
	m.blockedEpisodes = append(m.blockedEpisodes, key)
	return nil
}

func (m *mockFileManager) UnblockEpisode(key files.EpisodeKey) error {
	var filtered []files.EpisodeKey
	for _, k := range m.blockedEpisodes {
		if k != key {
			filtered = append(filtered, k)
		}
	}
	m.blockedEpisodes = filtered
	return nil
}

func (m *mockFileManager) ReleaseUntilListed(int) (int, error) { return 0, nil }

func (m *mockFileManager) UnmanageEpisode(key files.EpisodeKey) error {
	for i, ep := range m.episodes {
		if ep.Key() == key {
			m.episodes[i].ManuallyManaged = false
			break
		}
	}
	return nil
}

func (m *mockFileManager) LoadAllAnimeSettings() (map[int]files.AnimeSettings, error) {
	return map[int]files.AnimeSettings{}, nil
}

func (m *mockFileManager) LoadAnimeSettings(animeID int) (*files.AnimeSettings, error) {
	if settings, ok := m.animeSettings[animeID]; ok {
		return &settings, nil
	}
	return &files.AnimeSettings{}, nil
}

func (m *mockFileManager) SaveAnimeSettings(animeID int, settings files.AnimeSettings) error {
	if m.animeSettings == nil {
		m.animeSettings = map[int]files.AnimeSettings{}
	}
	m.animeSettings[animeID] = settings
	return nil
}

func (m *mockFileManager) LoadStandaloneAnimes() ([]int, error) {
	return m.standaloneAnimes, nil
}

func (m *mockFileManager) AddStandaloneAnime(mediaID int) error {
	if m.addStandaloneErr != nil {
		return m.addStandaloneErr
	}
	for _, id := range m.standaloneAnimes {
		if id == mediaID {
			return nil
		}
	}
	m.standaloneAnimes = append(m.standaloneAnimes, mediaID)
	return nil
}

func (m *mockFileManager) AnimeIDsMarked() (bool, error) { return false, nil }
func (m *mockFileManager) MarkAnimeIDs() error           { return nil }

func (m *mockFileManager) RemoveStandaloneAnime(mediaID int) error {
	var filtered []int
	for _, id := range m.standaloneAnimes {
		if id != mediaID {
			filtered = append(filtered, id)
		}
	}
	m.standaloneAnimes = filtered
	return nil
}

func TestHandleGetConfig(t *testing.T) {
	state := daemon.NewState()
	mockFM := &mockFileManager{}
	server := &Server{
		State:       state,
		FileManager: mockFM,
	}

	handler := handleGetConfig(server)

	t.Run("GET returns config", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
		}

		var response SuccessResponse
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		if !response.Success {
			t.Error("Expected success=true")
		}

		config, ok := response.Data.(map[string]interface{})
		if !ok {
			t.Fatal("Expected data to be an object")
		}

		usernames, ok := config["anilist_usernames"].([]interface{})
		if !ok || len(usernames) == 0 || usernames[0].(string) != "testuser" {
			t.Errorf("Expected anilist_usernames ['testuser'], got %v", config["anilist_usernames"])
		}
	})
}

func TestHandleUpdateConfig(t *testing.T) {
	state := daemon.NewState()
	mockFM := &mockFileManager{}
	server := &Server{
		State:       state,
		FileManager: mockFM,
	}

	handler := handleUpdateConfig(server)

	t.Run("PUT with valid config succeeds", func(t *testing.T) {
		config := files.Config{
			AnilistUsernames:      []string{"newuser"},
			CompletedAnimePath:    "/tmp/newcompleted",
			CheckInterval:         15,
			MaxEpisodesPerAnime:   20,
			EpisodeRetryLimit:     3,
			DeleteWatchedEpisodes: false,
			ExcludedLists:         []string{"test"},
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
		}

		var response SuccessResponse
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		if !response.Success {
			t.Error("Expected success=true")
		}
	})

	t.Run("PUT applies max_concurrent_downloads to the backend right away", func(t *testing.T) {
		// Without this, changing the limit would only take effect on the next check pass
		// (10 min by default) and the field would read as broken.
		backend := torrents.NewFakeBackend()
		srv := &Server{State: state, FileManager: mockFM, Torrents: backend}

		config := files.Config{
			AnilistUsernames:       []string{"newuser"},
			CompletedAnimePath:     "/tmp/newcompleted",
			CheckInterval:          15,
			MaxEpisodesPerAnime:    20,
			EpisodeRetryLimit:      3,
			MaxConcurrentDownloads: 7,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		w := httptest.NewRecorder()
		handleUpdateConfig(srv)(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("Expected status code %d, got %d", http.StatusOK, w.Code)
		}
		if backend.MaxActiveDownloads != 7 {
			t.Errorf("MaxActiveDownloads = %d, want 7", backend.MaxActiveDownloads)
		}
	})

	t.Run("PUT applies disable_seeding to the session only when it changed", func(t *testing.T) {
		// The session reads the upload setting only when it opens, so turning it on has to rebuild
		// it right away — and a save that didn't touch it must not, or Ensure would also apply a
		// download path change that is the pass's job.
		backend := torrents.NewFakeBackend()
		// Same path as the PUTs below: a path change leaves the session to the pass.
		fm := &mockFileManager{configs: &files.Config{CompletedAnimePath: "/tmp/newcompleted", CheckInterval: 15}}
		srv := &Server{State: state, FileManager: fm, Torrents: backend}
		put := func(disable bool) {
			t.Helper()
			config := files.Config{
				AnilistUsernames:    []string{"newuser"},
				CompletedAnimePath:  "/tmp/newcompleted",
				CheckInterval:       15,
				MaxEpisodesPerAnime: 20,
				EpisodeRetryLimit:   3,
				DisableSeeding:      disable,
			}
			jsonData, _ := json.Marshal(config)
			w := httptest.NewRecorder()
			handleUpdateConfig(srv)(w, httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData)))
			if w.Code != http.StatusOK {
				t.Fatalf("Expected status code %d, got %d: %s", http.StatusOK, w.Code, w.Body.String())
			}
		}

		put(true)
		if !backend.UploadDisabled || len(backend.EnsureCalls()) != 1 {
			t.Errorf("turning it on: UploadDisabled=%v ensures=%v", backend.UploadDisabled, backend.EnsureCalls())
		}
		put(true)
		if len(backend.EnsureCalls()) != 1 {
			t.Errorf("an unchanged value must not touch the session, ensures=%v", backend.EnsureCalls())
		}
		put(false)
		if backend.UploadDisabled || len(backend.EnsureCalls()) != 2 {
			t.Errorf("turning it off: UploadDisabled=%v ensures=%v", backend.UploadDisabled, backend.EnsureCalls())
		}
	})

	t.Run("PUT with negative max_concurrent_downloads returns 400", func(t *testing.T) {
		config := files.Config{
			AnilistUsernames:       []string{"newuser"},
			CompletedAnimePath:     "/tmp/newcompleted",
			CheckInterval:          15,
			MaxEpisodesPerAnime:    20,
			MaxConcurrentDownloads: -1,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		w := httptest.NewRecorder()
		handler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("PUT with missing anilist_username returns 400", func(t *testing.T) {
		config := files.Config{
			CheckInterval:       10,
			MaxEpisodesPerAnime: 12,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
		}

		var response SuccessResponse
		if err := json.NewDecoder(w.Body).Decode(&response); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		if response.Success {
			t.Error("Expected success=false")
		}

		if response.Error == nil || response.Error.Code != "VALIDATION_ERROR" {
			t.Errorf("Expected VALIDATION_ERROR, got %v", response.Error)
		}
	})

	t.Run("PUT with invalid check_interval returns 400", func(t *testing.T) {
		config := files.Config{
			AnilistUsernames:    []string{"testuser"},
			CompletedAnimePath:  "/tmp/completed",
			CheckInterval:       0,
			MaxEpisodesPerAnime: 12,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("PUT with missing completed_anime_path returns 400", func(t *testing.T) {
		config := files.Config{
			AnilistUsernames:    []string{"testuser"},
			CheckInterval:       10,
			MaxEpisodesPerAnime: 12,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("PUT with cross-device paths returns 400", func(t *testing.T) {
		crossDeviceServer := &Server{
			State:       state,
			FileManager: mockFM,
			Librarian:   &stubLibrarian{probeErr: fmt.Errorf("save path and completed path are on different volumes")},
		}
		crossHandler := handleUpdateConfig(crossDeviceServer)

		config := files.Config{
			AnilistUsernames:    []string{"testuser"},
			CompletedAnimePath:  "/vol2/completed",
			CheckInterval:       10,
			MaxEpisodesPerAnime: 12,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		crossHandler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("PUT with invalid JSON returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBufferString("invalid json"))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status code %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestHandleConfig(t *testing.T) {
	state := daemon.NewState()
	mockFM := &mockFileManager{}
	server := &Server{
		State:       state,
		FileManager: mockFM,
	}

	handler := handleConfig(server)

	t.Run("GET method calls handleGetConfig", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("PUT method calls handleUpdateConfig", func(t *testing.T) {
		config := files.Config{
			AnilistUsernames:      []string{"testuser"},
			CompletedAnimePath:    "/tmp/completed",
			CheckInterval:         10,
			MaxEpisodesPerAnime:   12,
			EpisodeRetryLimit:     5,
			DeleteWatchedEpisodes: true,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d", http.StatusOK, w.Code)
		}
	})

	t.Run("Unsupported method returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/config", nil)
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("Expected status code %d, got %d", http.StatusMethodNotAllowed, w.Code)
		}
	})
}

func TestHandleUpdateConfig_NoSavePath(t *testing.T) {
	// There is no save_path: the download directory is derived from the library.
	t.Run("PUT with only completed_anime_path is accepted", func(t *testing.T) {
		mockFM := &mockFileManager{}
		handler := handleUpdateConfig(&Server{State: daemon.NewState(), FileManager: mockFM})

		config := files.Config{
			AnilistUsernames:    []string{"testuser"},
			CompletedAnimePath:  "/tmp/completed",
			CheckInterval:       10,
			MaxEpisodesPerAnime: 12,
			EpisodeRetryLimit:   5,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status code %d, got %d (body: %s)", http.StatusOK, w.Code, w.Body.String())
		}
	})

}

// max_episodes_per_anime = 0 now means "no cap" and must be accepted: it was the only cap in
// the project that forbade zero.
func TestSaveConfig_AcceptsZeroMaxEpisodesPerAnime(t *testing.T) {
	mockFM := &mockFileManager{}
	handler := handleUpdateConfig(&Server{State: daemon.NewState(), FileManager: mockFM})

	config := files.Config{
		AnilistUsernames:    []string{"testuser"},
		CompletedAnimePath:  "/tmp/completed",
		CheckInterval:       10,
		MaxEpisodesPerAnime: 0,
		EpisodeRetryLimit:   5,
	}

	jsonData, _ := json.Marshal(config)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("want 200 for the cap turned off, got %d: %s", w.Code, w.Body.String())
	}
}

// TestHandleUpdateConfig_NoAniListAccount: an AniList account is no longer required. With
// standalone animes the app works with no list at all; the library is still required,
// because without it there is nowhere to download to.
func TestHandleUpdateConfig_NoAniListAccount(t *testing.T) {
	t.Run("PUT without anilist_usernames is accepted", func(t *testing.T) {
		mockFM := &mockFileManager{}
		handler := handleUpdateConfig(&Server{State: daemon.NewState(), FileManager: mockFM})

		config := files.Config{
			AnilistUsernames:    []string{},
			CompletedAnimePath:  "/tmp/completed",
			CheckInterval:       10,
			MaxEpisodesPerAnime: 12,
			EpisodeRetryLimit:   5,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("want 200 without an AniList account, got %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("PUT without completed_anime_path is still 400", func(t *testing.T) {
		mockFM := &mockFileManager{}
		handler := handleUpdateConfig(&Server{State: daemon.NewState(), FileManager: mockFM})

		config := files.Config{
			AnilistUsernames:    []string{},
			CheckInterval:       10,
			MaxEpisodesPerAnime: 12,
			EpisodeRetryLimit:   5,
		}

		jsonData, _ := json.Marshal(config)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(jsonData))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()

		handler(w, req)

		if w.Code != http.StatusBadRequest {
			t.Fatalf("want 400 without a library, got %d", w.Code)
		}
	})
}

// Repointing completed_anime_path while the old download folder still holds torrents saves, and the
// answer names that folder: the next pass downloads everything again at the new path and leaves the
// old copy behind. Moving the folder first (old one gone) or a folder with only the markers is quiet.
func TestHandleUpdateConfig_WarnsAboutTheOldDownloadFolder(t *testing.T) {
	put := func(t *testing.T, oldLib, newLib string) ConfigUpdateResponse {
		t.Helper()
		fm := &mockFileManager{configs: &files.Config{CompletedAnimePath: oldLib, CheckInterval: 10}}
		srv := &Server{State: daemon.NewState(), FileManager: fm}
		resp := putConfig(t, srv, files.Config{CompletedAnimePath: newLib, CheckInterval: 10})
		if fm.configs.CompletedAnimePath != newLib {
			t.Errorf("the config was not saved: %q", fm.configs.CompletedAnimePath)
		}
		return resp
	}
	writeFile := func(t *testing.T, path string, size int) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("old folder with torrents", func(t *testing.T) {
		base := t.TempDir()
		oldLib, newLib := filepath.Join(base, "old"), filepath.Join(base, "new")
		writeFile(t, filepath.Join(oldLib, ".torrents", "abc", "ep01.mkv"), 2048)
		got := put(t, oldLib, newLib)
		want := &OldDownloadFolder{Path: filepath.Join(oldLib, ".torrents")}
		if got.OldDownloadFolder == nil || *got.OldDownloadFolder != *want {
			t.Errorf("old_download_folder = %+v, want %+v", got.OldDownloadFolder, want)
		}
	})
	t.Run("old folder already moved", func(t *testing.T) {
		base := t.TempDir()
		if got := put(t, filepath.Join(base, "old"), filepath.Join(base, "new")); got.OldDownloadFolder != nil {
			t.Errorf("old_download_folder = %+v, want none", got.OldDownloadFolder)
		}
	})
	t.Run("old folder with only the markers", func(t *testing.T) {
		base := t.TempDir()
		oldLib := filepath.Join(base, "old")
		writeFile(t, filepath.Join(oldLib, ".torrents", ".aad_root"), 32)
		if got := put(t, oldLib, filepath.Join(base, "new")); got.OldDownloadFolder != nil {
			t.Errorf("old_download_folder = %+v, want none", got.OldDownloadFolder)
		}
	})
	t.Run("a symlink to the same folder", func(t *testing.T) {
		base := t.TempDir()
		lib := filepath.Join(base, "lib")
		writeFile(t, filepath.Join(lib, ".torrents", "abc", "ep01.mkv"), 2048)
		link := filepath.Join(base, "link")
		if err := os.Symlink(lib, link); err != nil {
			t.Skip(err)
		}
		if got := put(t, lib, link); got.OldDownloadFolder != nil {
			t.Errorf("old_download_folder = %+v, want none", got.OldDownloadFolder)
		}
	})
	t.Run("same path", func(t *testing.T) {
		base := t.TempDir()
		lib := filepath.Join(base, "lib")
		writeFile(t, filepath.Join(lib, ".torrents", "abc", "ep01.mkv"), 2048)
		if got := put(t, lib, lib+"/"); got.OldDownloadFolder != nil {
			t.Errorf("old_download_folder = %+v, want none", got.OldDownloadFolder)
		}
	})
}

// A save that changes the path AND disable_seeding leaves the session to the pass: moving it to the
// new path would start the downloads there before the user read the old_download_folder warning,
// and rebuilding it at the old path would read a library the user already moved as a swap.
func TestHandleUpdateConfig_PathChangeLeavesTheSessionToThePass(t *testing.T) {
	backend := torrents.NewFakeBackend()
	fm := &mockFileManager{configs: &files.Config{CompletedAnimePath: "/tmp/old", CheckInterval: 10}}
	srv := &Server{State: daemon.NewState(), FileManager: fm, Torrents: backend}
	putConfig(t, srv, files.Config{CompletedAnimePath: "/tmp/new", CheckInterval: 10, DisableSeeding: true})
	if calls := backend.EnsureCalls(); len(calls) != 0 {
		t.Errorf("Ensure called with %v, want no call", calls)
	}
	if !backend.UploadDisabled {
		t.Error("the upload setting must still be stored for the pass")
	}
}

// putConfig PUTs cfg and returns the decoded answer, failing on anything but 200.
func putConfig(t *testing.T, srv *Server, cfg files.Config) ConfigUpdateResponse {
	t.Helper()
	body, _ := json.Marshal(cfg)
	w := httptest.NewRecorder()
	handleUpdateConfig(srv)(w, httptest.NewRequest(http.MethodPut, "/api/v1/config", bytes.NewBuffer(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Data ConfigUpdateResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp.Data
}
