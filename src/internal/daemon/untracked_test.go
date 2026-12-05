package daemon

import (
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/notifications"
	"AutoAnimeDownloader/src/internal/torrents"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// decisions/140: untracked_files reports what no record and no session torrent owns, never deletes.

func writeSized(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

func untrackedKeys(items []untrackedItem) []string {
	var keys []string
	for _, it := range items {
		keys = append(keys, it.key)
	}
	slices.Sort(keys)
	return keys
}

func TestFindUntracked(t *testing.T) {
	dl := t.TempDir()
	const recorded = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const upper = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const downloading = "cccccccccccccccccccccccccccccccccccccccc"
	const orphan = "dddddddddddddddddddddddddddddddddddddddd"
	const seedingNoRecord = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	for _, h := range []string{recorded, upper, downloading} {
		writeSized(t, filepath.Join(dl, h, "ep.mkv"), 10)
	}
	// A pack: nested files, and a library hardlink of one of them (the library is not walked).
	writeSized(t, filepath.Join(dl, orphan, "Pack", "01.mkv"), 300)
	writeSized(t, filepath.Join(dl, orphan, "Pack", "02.mkv"), 200)
	lib := t.TempDir()
	if err := os.Link(filepath.Join(dl, orphan, "Pack", "01.mkv"), filepath.Join(lib, "E01.mkv")); err != nil {
		t.Fatal(err)
	}
	writeSized(t, filepath.Join(dl, ".aad_root"), 1)
	writeSized(t, filepath.Join(dl, ".ignore", "x"), 1)
	writeSized(t, filepath.Join(dl, "loose.mkv"), 1)

	saved := []files.EpisodeStruct{
		{AnimeID: 1, EpisodeNumber: 1, EpisodeHash: recorded},
		{AnimeID: 1, EpisodeNumber: 2, EpisodeHash: strings.ToUpper(upper)},
		{AnimeID: 1, EpisodeNumber: 3}, // no hash yet: owns nothing
	}
	session := []torrentRef{
		{hash: downloading, name: "still downloading", dataDir: filepath.Join(dl, downloading), bytesTotal: 10},
		{hash: seedingNoRecord, name: "[Group] Lost Record - 01", dataDir: filepath.Join(dl, seedingNoRecord), bytesTotal: 470},
	}

	got := findUntracked(dl, saved, session)

	// The downloading torrent has no record either, so the torrent itself is reported (two sightings
	// absorb the API's add-then-write race); its folder is not reported a second time.
	want := []string{"dir:" + orphan, "torrent:" + downloading, "torrent:" + seedingNoRecord}
	if keys := untrackedKeys(got); !slices.Equal(keys, want) {
		t.Fatalf("got %v, want %v", keys, want)
	}
	for _, it := range got {
		switch it.key {
		case "dir:" + orphan:
			if it.name != "Pack" || it.bytes != 500 || it.seeding {
				t.Errorf("orphan folder: got %+v, want name Pack, 500 bytes", it)
			}
		case "torrent:" + seedingNoRecord:
			if !it.seeding || it.bytes != 470 || it.name != "[Group] Lost Record - 01" {
				t.Errorf("seeding torrent: got %+v", it)
			}
		}
	}
}

func TestFindUntracked_MissingDownloadFolderIsNotAFinding(t *testing.T) {
	if got := findUntracked(filepath.Join(t.TempDir(), "gone"), nil, nil); len(got) != 0 {
		t.Errorf("a missing download folder is library_missing's job, got %v", got)
	}
}

func TestTreeSize_IsTheLogicalSize(t *testing.T) {
	dir := t.TempDir()
	writeSized(t, filepath.Join(dir, "sparse.mkv"), 5<<30) // sparse: no blocks on disk
	if got := treeSize(dir); got != 5<<30 {
		t.Errorf("want the logical size, got %d", got)
	}
}

func item(key string, bytes uint64) untrackedItem {
	return untrackedItem{key: key, name: "file of " + key, bytes: bytes}
}

func TestTrackUntracked(t *testing.T) {
	var s notifications.AlertState
	a, b := item("dir:a", 2<<30), item("dir:b", 1<<30)

	if got := trackUntracked(&s, []untrackedItem{a}); got != nil {
		t.Fatalf("first sighting must not fire, got %v", got)
	}
	got := trackUntracked(&s, []untrackedItem{a})
	if len(got) != 2 || !strings.Contains(got[0].Text, "of dir:a") {
		t.Fatalf("second sighting fires with the item and the closing line, got %v", got)
	}
	if got := trackUntracked(&s, []untrackedItem{a}); got != nil {
		t.Fatalf("already announced: silent, got %v", got)
	}

	// A new item: its own two sightings, then one message listing both, largest first.
	if got := trackUntracked(&s, []untrackedItem{a, b}); got != nil {
		t.Fatalf("b seen once: silent, got %v", got)
	}
	got = trackUntracked(&s, []untrackedItem{a, b})
	if len(got) != 3 || !strings.Contains(got[0].Text, "of dir:a") || !strings.Contains(got[1].Text, "of dir:b") {
		t.Fatalf("want both listed, largest first, got %v", got)
	}

	// Gone, then back: news again after two sightings.
	trackUntracked(&s, []untrackedItem{b})
	if slices.Contains(s.UntrackedFired, "dir:a") || slices.Contains(s.UntrackedSeen, "dir:a") {
		t.Fatalf("a gone item leaves both lists, got seen=%v fired=%v", s.UntrackedSeen, s.UntrackedFired)
	}
	if got := trackUntracked(&s, []untrackedItem{a, b}); got != nil {
		t.Fatalf("a back, seen once: silent, got %v", got)
	}
	if got := trackUntracked(&s, []untrackedItem{a, b}); len(got) != 3 {
		t.Fatalf("a back and confirmed: fires again with both, got %v", got)
	}
}

func TestTrackUntracked_SurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), notifications.StateFileName)
	notifications.OpenState(path)
	t.Cleanup(notifications.ResetState)
	a := item("dir:a", 1<<30)

	notifications.UpdateStateIfChanged(func(s *notifications.AlertState) { trackUntracked(s, []untrackedItem{a}) })
	notifications.OpenState(path) // restart
	var got []notifications.Episode
	notifications.UpdateStateIfChanged(func(s *notifications.AlertState) { got = trackUntracked(s, []untrackedItem{a}) })
	if len(got) == 0 {
		t.Fatal("the first sighting must survive a restart")
	}
	notifications.OpenState(path) // restart
	notifications.UpdateStateIfChanged(func(s *notifications.AlertState) { got = trackUntracked(s, []untrackedItem{a}) })
	if got != nil {
		t.Fatalf("an announced item must not repeat after a restart, got %v", got)
	}
}

func TestUntrackedLines_CapsAndSummarizes(t *testing.T) {
	var items []untrackedItem
	for i := range untrackedMaxLines + 3 {
		items = append(items, item("dir:"+strings.Repeat(string(rune('a'+i)), 3), uint64(i+1)<<30))
	}
	lines := untrackedLines(items)
	if len(lines) != untrackedMaxLines+2 {
		t.Fatalf("want %d lines + summary + closing, got %d", untrackedMaxLines, len(lines))
	}
	summary := lines[untrackedMaxLines]
	if !strings.HasPrefix(summary.Text, "…and 3 more") || summary.Bytes != (1+2+3)<<30 {
		t.Errorf("the summary carries the three smallest, got %q %d", summary.Text, summary.Bytes)
	}
	var total uint64
	for _, l := range lines {
		total += l.Bytes
	}
	if total != 91<<30 { // 1+2+…+13 GiB: the title's total covers the summarized ones
		t.Errorf("want 91 GiB across the lines, got %d", total>>30)
	}
}

// The incident's shape through whole passes: a record leaves with its anime, the torrent is removed
// from the session, but the folder stays on disk — FakeBackend.Remove never touches the disk, which
// is what rain did on 2026-10-25 with the wrong path. Two passes later untracked_files fires.
func TestAnimeVerification_FolderLeftByARemovalIsReported(t *testing.T) {
	mockAccounts(t)
	t.Cleanup(notifications.ResetState)
	notifications.ResetState()
	spy := newWebhookSpy(t)

	library := t.TempDir()
	const left = "5555555555555555555555555555555555555555"
	cfg := &files.Config{
		AnilistUsernames:      []string{"answers"},
		CompletedAnimePath:    library,
		CheckInterval:         10,
		DeleteWatchedEpisodes: true,
		DownloadStatuses:      []string{"CURRENT"},
		DownloadMediaStatuses: []string{"FINISHED"},
		AnimeIDsAreMediaIDs:   true,
		Notifications: files.NotificationsConfig{Webhooks: []files.WebhookPreset{{
			Name: "spy", URL: spy.server.URL, Method: http.MethodPost,
			Body: `{"title":"{{title}}","message":"{{message}}"}`, Events: []string{"untracked_files"},
		}}},
	}
	writeSized(t, filepath.Join(cfg.DownloadPath(), left, "Off List - 01.mkv"), 1<<20)
	fm := &lifecycleFM{configs: cfg, saved: []files.EpisodeStruct{{AnimeID: 500, EpisodeNumber: 1, EpisodeHash: left}}}
	backend := fakeWithTorrents(left)

	pass := func() {
		t.Helper()
		state := NewState()
		AnimeVerification(context.Background(), fm, state, nil, backend, testLibrarian())
		if err := state.GetLastCheckError(); err != nil {
			t.Fatalf("the pass must finish, got %v", err)
		}
		// lifecycleFM doesn't apply deletions; the next pass must see what this one left.
		var kept []files.EpisodeStruct
		for _, ep := range fm.saved {
			if !containsID(fm.deletedEpisodeKeys, ep.Key()) {
				kept = append(kept, ep)
			}
		}
		fm.saved = kept
	}

	pass() // deletes the off-list record and removes the torrent; the folder stays
	if _, ok := backend.Get(left); ok {
		t.Fatal("setup: the pass should have removed the off-list torrent")
	}
	pass() // first sighting
	if spy.callCount() != 0 {
		t.Fatal("a first sighting must not notify")
	}
	pass() // confirmed
	body := spy.waitForCall(t)
	if !strings.Contains(body, left[:8]) || !strings.Contains(body, "Off List - 01.mkv") {
		t.Errorf("the webhook must name the folder and its file, got %s", body)
	}
	if _, err := os.Stat(filepath.Join(cfg.DownloadPath(), left)); err != nil {
		t.Errorf("the detector never deletes: %v", err)
	}
}

// What a pass removes together with its record, folder gone, is not reported: findUntracked reads
// the session after the cleanup, not the start-of-pass snapshot.
func TestFindUntracked_TorrentRemovedWithItsRecordIsNotReported(t *testing.T) {
	const h = "6666666666666666666666666666666666666666"
	backend := torrents.NewFakeBackend()
	before := torrentRefs(backend.List())
	if _, err := backend.Add("magnet:?xt=urn:btih:" + h); err != nil {
		t.Fatal(err)
	}
	stale := torrentRefs(backend.List()) // the start-of-pass snapshot
	if err := backend.Remove(h, false); err != nil {
		t.Fatal(err)
	}
	dl := t.TempDir()
	if got := findUntracked(dl, nil, torrentRefs(backend.List())); len(got) != len(before) {
		t.Errorf("the fresh session no longer has it: nothing to report, got %v", got)
	}
	if got := findUntracked(dl, nil, stale); len(got) == 0 {
		t.Error("control: the stale snapshot would have reported it")
	}
}

// decisions/032 + 140: deleting a torrent while keeping its files is the user's choice; the folder
// it leaves is never reported, and is forgotten once it leaves the disk.
func TestRemoveTorrentKeepingFiles_FolderIsNeverReported(t *testing.T) {
	notifications.ResetState()
	t.Cleanup(notifications.ResetState)
	const h = "7777777777777777777777777777777777777777"
	backend := fakeWithTorrents(h)
	fm := &mockFileManagerForEpisodes{savedEpisodes: []files.EpisodeStruct{{AnimeID: 1, EpisodeNumber: 1, EpisodeHash: h}}}

	if err := RemoveTorrentWithEpisodes(fm, backend, testLibrarian(), h, RemoveTorrentOptions{KeepData: true}); err != nil {
		t.Fatal(err)
	}
	left := untrackedItem{key: "dir:" + h, name: "ep.mkv", bytes: 1}
	var got []notifications.Episode
	for range 3 {
		notifications.UpdateStateIfChanged(func(s *notifications.AlertState) { got = trackUntracked(s, []untrackedItem{left}) })
		if got != nil {
			t.Fatalf("a folder the user kept must not be reported, got %v", got)
		}
	}
	notifications.UpdateStateIfChanged(func(s *notifications.AlertState) { trackUntracked(s, nil) })
	notifications.UpdateState(func(s *notifications.AlertState) bool {
		if len(s.UntrackedKept) != 0 {
			t.Errorf("a kept folder that left the disk is forgotten, got %v", s.UntrackedKept)
		}
		return false
	})
}

// DownloadFolderBytes counts the torrent folders only: the root marker and .ignore are there in an
// empty download folder too, and must not make a repointed library look like it left data behind.
func TestDownloadFolderBytes_CountsTorrentFoldersOnly(t *testing.T) {
	dir := t.TempDir()
	if got := DownloadFolderBytes(filepath.Join(dir, "gone")); got != 0 {
		t.Errorf("missing folder: got %d, want 0", got)
	}
	writeSized(t, filepath.Join(dir, ".aad_root"), 32)
	writeSized(t, filepath.Join(dir, ".ignore"), 0)
	if got := DownloadFolderBytes(dir); got != 0 {
		t.Errorf("markers only: got %d, want 0", got)
	}
	writeSized(t, filepath.Join(dir, "abc123", "ep01.mkv"), 1000)
	writeSized(t, filepath.Join(dir, "def456", "Show", "ep02.mkv"), 500)
	if got := DownloadFolderBytes(dir); got != 1500 {
		t.Errorf("got %d, want 1500", got)
	}
}
