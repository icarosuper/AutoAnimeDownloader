package daemon

import (
	"AutoAnimeDownloader/src/internal/files"
	"AutoAnimeDownloader/src/internal/logger"
	"AutoAnimeDownloader/src/internal/notifications"
	"AutoAnimeDownloader/src/internal/torrents"
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// untracked.go finds data in the download folder that nothing owns: no episode record and no torrent
// in the session. Every known way to get there is a bug or an accident (a pass that read its config
// or its lists wrong, a removal aimed at the wrong path), so the untracked_files alert is a tripwire.
// It never deletes: detection reads the records, and lost records are what produce these files
// (decisions/140).

// untrackedItem is one thing nothing owns: a folder of the download folder, or a torrent seeding
// with no record.
type untrackedItem struct {
	// key is "dir:<name>" or "torrent:<hash>", what notification_state remembers.
	key string
	// name is what the line shows: the folder's first entry (the torrent's file or root folder), or
	// the torrent's name.
	name  string
	path  string
	bytes uint64
	// seeding marks a torrent in the session with no record (seeding or not), as opposed to a folder
	// on disk.
	seeding bool
}

// findUntracked lists what nothing owns in downloadPath. saved is episodes.json read AFTER the pass's
// cleanup and torrents is backend.List() taken then too, never the start-of-pass snapshot: that one
// still holds the torrents the pass removed along with their records. A missing download folder
// returns nothing — that is library_missing's job.
func findUntracked(downloadPath string, saved []files.EpisodeStruct, torrents []torrentRef) []untrackedItem {
	recorded := make(map[string]bool, len(saved))
	for _, ep := range saved {
		if ep.EpisodeHash != "" {
			recorded[strings.ToLower(ep.EpisodeHash)] = true
		}
	}

	var items []untrackedItem
	// rain names a torrent's folder by its id (DataDirIncludesTorrentID): matching on the session's
	// DataDir avoids assuming the id is the hash.
	inSession := make(map[string]bool, len(torrents))
	for _, t := range torrents {
		if t.dataDir != "" {
			inSession[filepath.Base(t.dataDir)] = true
		}
		if !recorded[strings.ToLower(t.hash)] {
			items = append(items, untrackedItem{
				key:     "torrent:" + strings.ToLower(t.hash),
				name:    t.name,
				path:    t.dataDir,
				bytes:   uint64(max(t.bytesTotal, 0)),
				seeding: true,
			})
		}
	}

	entries, err := os.ReadDir(downloadPath)
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Logger.Warn().Err(err).Str("path", downloadPath).Msg("Failed to read the download folder; untracked files not checked")
		}
		return items
	}
	for _, e := range entries {
		name := e.Name()
		if !isTorrentFolder(e) || inSession[name] || recorded[strings.ToLower(name)] {
			continue
		}
		dir := filepath.Join(downloadPath, name)
		items = append(items, untrackedItem{
			key:   untrackedDirKey(dir, name),
			name:  firstEntry(dir),
			path:  dir,
			bytes: treeSize(dir),
		})
	}
	return items
}

// DownloadFolderHasData reports whether a torrent folder of the download folder at dir holds a
// non-empty file: the same subfolders findUntracked reads, skipping the daemon's dotted markers.
// false when the folder is gone. PUT /config asks it about the old download folder when
// completed_anime_path changes: true means the library was repointed without moving the data, so
// the torrents download again at the new path and the old copy is left with nothing that tracks it.
// A zero-byte file is not data: a torrent preallocated but never written has nothing to keep.
// It stops at the first such file: it runs inside the request, and summing a large library on a
// network mount outlasted the CLI's 30s timeout.
func DownloadFolderHasData(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !isTorrentFolder(e) {
			continue
		}
		found := false
		_ = filepath.WalkDir(filepath.Join(dir, e.Name()), func(_ string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			if info, err := d.Info(); err == nil && info.Size() > 0 {
				found = true
				return fs.SkipAll
			}
			return nil
		})
		if found {
			return true
		}
	}
	return false
}

// isTorrentFolder tells a torrent's folder from what else the download folder holds: .aad_root,
// .ignore and the hardlink probe are dotted, and a loose file was never a torrent's folder.
func isTorrentFolder(e fs.DirEntry) bool {
	return e.IsDir() && !strings.HasPrefix(e.Name(), ".")
}

// untrackedDirKey is a folder's key in notification_state: its name, which rain takes from the
// torrent id. fallback is used when the torrent reports no DataDir.
func untrackedDirKey(dataDir, fallback string) string {
	if dataDir == "" {
		return "dir:" + fallback
	}
	return "dir:" + filepath.Base(dataDir)
}

// keepUntracked records a folder the user chose to keep (delete torrent, keep files): it is never
// reported, until it leaves the disk.
func keepUntracked(key string) {
	notifications.UpdateState(func(s *notifications.AlertState) bool {
		if slices.Contains(s.UntrackedKept, key) {
			return false
		}
		s.UntrackedKept = append(s.UntrackedKept, key)
		return true
	})
}

// torrentRef is the part of a session torrent findUntracked reads.
type torrentRef struct {
	hash, name, dataDir string
	bytesTotal          int64
}

func torrentRefs(list []torrents.TorrentInfo) []torrentRef {
	refs := make([]torrentRef, len(list))
	for i, t := range list {
		refs[i] = torrentRef{hash: t.Hash, name: t.Name, dataDir: t.DataDir, bytesTotal: t.BytesTotal}
	}
	return refs
}

// firstEntry is the first name inside dir, or "" for an empty folder.
func firstEntry(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return ""
	}
	return entries[0].Name()
}

// treeSize is the logical size of the regular files under dir: Size(), not the blocks on disk, so a
// preallocated or sparse file reports what it holds. The download folder's files are not hardlinked
// to each other, so each counts once.
func treeSize(dir string) uint64 {
	var total uint64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += uint64(info.Size())
		}
		return nil
	})
	return total
}

// untrackedMaxLines is how many items the message lists; the rest go in one summary line.
// ponytail: a constant until someone asks for another number.
const untrackedMaxLines = 10

// trackUntracked turns this pass's findings into the alert's items. An item counts once it was seen
// on two finished passes in a row — the API adds a torrent and writes its record a moment later, and
// a pass can end in between. The alert fires when a confirmed item was not announced yet, and then
// lists everything confirmed, so one push shows the whole picture. An item that disappears leaves
// both lists; back later, it is news again. Not seeded: what is already on disk at the upgrade is
// exactly what the user wants to hear about. Called under the state store's lock (decisions/127).
func trackUntracked(s *notifications.AlertState, found []untrackedItem) []notifications.Episode {
	seen := make(map[string]bool, len(s.UntrackedSeen))
	for _, k := range s.UntrackedSeen {
		seen[k] = true
	}
	fired := make(map[string]bool, len(s.UntrackedFired))
	for _, k := range s.UntrackedFired {
		fired[k] = true
	}

	// What the user kept on purpose is dropped here, and forgotten once it leaves the disk.
	kept := make(map[string]bool, len(s.UntrackedKept))
	for _, k := range s.UntrackedKept {
		kept[k] = true
	}
	s.UntrackedKept = s.UntrackedKept[:0]

	var confirmed []untrackedItem
	now := make([]string, 0, len(found))
	news := false
	for _, it := range found {
		if kept[it.key] {
			s.UntrackedKept = append(s.UntrackedKept, it.key)
			continue
		}
		now = append(now, it.key)
		if !seen[it.key] {
			continue
		}
		confirmed = append(confirmed, it)
		if !fired[it.key] {
			news = true
		}
	}
	slices.Sort(now)
	s.UntrackedSeen = now
	s.UntrackedFired = s.UntrackedFired[:0]
	for _, it := range confirmed {
		s.UntrackedFired = append(s.UntrackedFired, it.key)
	}
	slices.Sort(s.UntrackedFired)

	if !news {
		return nil
	}
	for _, it := range confirmed {
		logger.Logger.Warn().Str("path", it.path).Str("name", it.name).Uint64("bytes", it.bytes).Bool("seeding", it.seeding).
			Msg("Untracked files: no record and no torrent own this; nothing was deleted")
	}
	return untrackedLines(confirmed)
}

// untrackedLines is the message: largest first, at most untrackedMaxLines, then one line for the
// rest. Each item carries its Bytes, so the title's total covers the summarized ones too.
func untrackedLines(items []untrackedItem) []notifications.Episode {
	slices.SortFunc(items, func(a, b untrackedItem) int {
		return cmp.Or(cmp.Compare(b.bytes, a.bytes), cmp.Compare(a.key, b.key))
	})
	lines := make([]notifications.Episode, 0, min(len(items), untrackedMaxLines)+1)
	for i, it := range items {
		if i == untrackedMaxLines {
			var rest uint64
			for _, r := range items[i:] {
				rest += r.bytes
			}
			lines = append(lines, notifications.Episode{
				Text:  fmt.Sprintf("…and %d more, %s", len(items)-i, notifications.Gigabytes(rest)),
				Bytes: rest,
			})
			break
		}
		lines = append(lines, notifications.Episode{Text: untrackedLine(it), Bytes: it.bytes})
	}
	lines = append(lines, notifications.Episode{Text: "Nothing was deleted. The full paths are in the daemon log."})
	return lines
}

func untrackedLine(it untrackedItem) string {
	id := strings.TrimPrefix(strings.TrimPrefix(it.key, "dir:"), "torrent:")
	if len(id) > 8 {
		id = id[:8] + "…"
	}
	name := it.name
	if name == "" {
		name = "(empty folder)"
	}
	if it.seeding {
		return fmt.Sprintf("%s: in the torrent client with no record: %s, %s", id, name, notifications.Gigabytes(it.bytes))
	}
	return fmt.Sprintf("%s: %s, %s", id, name, notifications.Gigabytes(it.bytes))
}
