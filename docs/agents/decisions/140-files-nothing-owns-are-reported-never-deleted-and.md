# 140. Files nothing owns are reported, never deleted, and only from the download folder

**Location:** `internal/daemon/untracked.go` — `findUntracked`, `trackUntracked`, `untrackedLines`;
`internal/daemon/verification.go` (fresh `backend.List()` and episodes.json after the cleanup);
`internal/daemon/health.go` — `alertsAfterPass`; `internal/notifications/state.go` —
`UntrackedSeen`, `UntrackedFired`, `UntrackedKept`; `internal/daemon/episodes.go` —
`RemoveTorrentWithEpisodes` (a keep-files delete). Pinned by `TestFindUntracked`,
`TestFindUntracked_TorrentRemovedWithItsRecordIsNotReported`, `TestTrackUntracked`,
`TestTrackUntracked_SurvivesRestart`, `TestUntrackedLines_CapsAndSummarizes` and
`TestAnimeVerification_FolderLeftByARemovalIsReported` and
`TestRemoveTorrentKeepingFiles_FolderIsNeverReported` (`untracked_test.go`).

**What it looks like:** an alert that knows exactly which folders are garbage and only talks about
them. And a detector that skips the library folder, where some of the orphans were.

**Why it's right:** apart from one user action, every known way to leave data no record and no
torrent owns is a bug or an accident: an unreadable config ([#137](137-an-unreadable-configjson-stops-the-daemons-work-it.md)),
an incomplete list ([#138](138-an-anime-missing-from-the-pass-is-deleted-as-off.md)), a removal
aimed at the wrong path, a lost record with no known cause. On the homelab, after 2026-10-25,
21 torrent folders (about 20 GiB) and one torrent seeding with no record sat there for over a month;
it surfaced because an anime was in Jellyfin and not in the app. So `untracked_files` is a tripwire.

- **Never deletes.** The detector reads the records, and lost records are exactly what produces these
  files. An automatic cleanup on 2026-10-25 would have deleted 13 unwatched Strawberry Marshmallow
  episodes along with the rest. The disk is the user's ([#29](029-startup-reconciliation-keys-off-empty-librarypaths.md)).
- **Only the download folder and the session.** The library is the user's folder: it holds videos
  the daemon never put there and Jellyfin's `.nfo` files, so "no record names this" is not "the
  daemon lost it". Cost, measured on the incident: Magic Repo Man E01–E02 (2.6 GiB) were library-only
  and stay invisible. A library file that is a hardlink of an untracked torrent folder is covered
  through the folder.
- **After the cleanup, fresh.** episodes.json is read again and the session listed again: the
  start-of-pass snapshot still holds the torrents the pass removed with their records, and every
  deletion would look like an orphan. Without a fresh episodes.json, no detection that pass.
- **Two sightings in a row.** The API adds a torrent and writes its record a moment later, and a pass
  can end in between. That costs one `check_interval` of delay and no timestamps.
- **Edge, not seeded.** Fires when a confirmed item was not announced yet, listing everything
  confirmed; an item that leaves and comes back is news again ([#127](127-a-state-alert-fires-on-the-edge-and-remembers-it.md)).
  Not seeded: what is already on disk at the upgrade is exactly what the user wants to hear about.
- **Logical size** (`Size()`), not blocks: a preallocated or sparse file reports what it holds.

- **The user's own keep-files delete is remembered, not reported.** Deleting a torrent with
  "delete files" unchecked ([#32](032-delete-torrentshash-default-is-delete-block-keep.md),
  `keep_data`) removes the records and leaves the folder on purpose. `RemoveTorrentWithEpisodes`
  writes the folder's key to `UntrackedKept`; `trackUntracked` skips it and forgets it once the
  folder leaves the disk.

Also reported, and not a bug: the partial data of a torrent dropped with `keepData` whose episode was
then downloaded from a different torrent — that folder really is junk nothing will resume.

**Don't "fix" by:**
- Deleting what it finds, or adding a "clean up" that trusts the same records.
- Walking the library for videos no record names: the first user with a hand-placed file gets an
  alert every pass.
- Reading the start-of-pass torrent list or episodes snapshot.
- Firing on the first sighting.
