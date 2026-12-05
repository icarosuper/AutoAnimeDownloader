# Alert: files the daemon no longer tracks

**Date:** 2026-12-05
**Status:** designed, not implemented — no release yet
**Origin:** the homelab incident of 2026-10-25 ([decisions/137](../../agents/decisions/137-an-unreadable-configjson-stops-the-daemons-work-it.md)).
One pass dropped 61 records. 21 torrent folders (about 20 GiB) stayed in the download folder with
no record, and one torrent kept seeding with none. Nothing showed it for over a month. It surfaced
because an anime was in Jellyfin and not in the app.
**Scope:** `internal/daemon` (detection + edge tracking, next to the other alerts in `health.go`),
`internal/notifications` (new alert event and its state), `frontend` (event toggle + i18n), docs.
No endpoint, no screen, no CLI command: the user picks the event like any other webhook event,
and `config set` already covers that.

---

## What it is

A new alert event, `untracked_files`, in the System group. It fires when the download folder holds
data that no episode record and no torrent in the session owns, or when a torrent seeds with no
record. It says what and how much, and that nothing was deleted.

These files never come from something the user chose. Every known path to them is a bug or an
accident: an unreadable config (fixed by #137), an incomplete list
([backlog](../../backlog/incomplete-list-deletes-unlisted-episodes.md)), a removal after a path
change ([backlog](../../backlog/removing-a-torrent-after-a-path-change-leaves-its-files.md)), and one
lost record with no known cause. So the alert is a tripwire: when it fires, a bug is loose.

## What it is not

- **Not a cleanup.** It never deletes or moves anything. Detection depends on the records, and lost
  records are exactly what produces these files. On 2026-10-25 an automatic cleanup would have
  deleted what survived, including 13 unwatched Strawberry Marshmallow episodes.
- **Not about animes kept on purpose.** Episodes marked Manual that no list or standalone tracks
  (Princess Connect after "stop tracking" without deleting files) have records. The user chose to
  keep them. The Bocchi case, where a list adopted a picker standalone, gets its own fix: a record
  field that lets those episodes go back to automatic. Not part of this spec.
- **Not `leftover_files`.** That event is about files the daemon still tracks and the user is done
  with. This one is about files the daemon lost track of.
- **Not the library folder** (see "Known limit").

## Detection

Runs at the end of a **finished** pass, inside `alertsAfterPass`, after the pass's own deletions.
Three inputs, all read at that moment:

1. `episodes.json` read after the cleanup (`afterPass`). If that read failed, skip detection for
   this pass. The start-of-pass snapshot is not a substitute: it hides what the pass just removed.
2. `backend.List()` taken **fresh**, not the pass's start snapshot. That snapshot still holds the
   torrents the pass removed, whose records are gone too: a false positive on every deletion.
3. The entries of `configs.DownloadPath()`.

Rules:

| Found | Reported when |
|---|---|
| An entry of the download folder | No session torrent uses it as `DataDir` (`filepath.Base`), and no record has its name as `EpisodeHash` (case-insensitive). Dot-entries (`.aad_root`, `.ignore`, `.aad_link_probe`) are skipped. Names are not required to be 40-hex: rain names folders by torrent id, and matching on the session's `DataDir` avoids hard-coding that. |
| A torrent in the session | No record has its hash. |

A missing download folder skips detection. That is `library_missing`'s job.

**Size:** sum of the regular files under the entry, each inode counted once. Library hardlinks of
the same files share the inode, so they are not added twice. The **logical** size (`Size()`), not
the blocks on disk: a preallocated or sparse file (the replay below is all sparse files) still
reports what it holds. For a session torrent, `BytesTotal`.

**Race with manual downloads.** The API adds a torrent and writes its record a moment later, and a
pass can end in between. An item is reported only when it is seen on **two finished passes in a
row**. That is one `check_interval` of delay, and it needs no timestamps.

## Edge and state

Follows [decisions/127](../../agents/decisions/127-a-state-alert-fires-on-the-edge-and-remembers-it.md).
Two new fields in `AlertState`:

```go
// UntrackedSeen is what the last finished pass found (keys: "dir:<name>" / "torrent:<hash>").
UntrackedSeen []string `json:"untracked_seen,omitempty"`
// UntrackedFired is what untracked_files already announced.
UntrackedFired []string `json:"untracked_fired,omitempty"`
```

- Confirmed = in this pass's findings **and** in `UntrackedSeen`.
- Fires when a confirmed item is not in `UntrackedFired`. The message lists every confirmed item,
  not only the new ones, so one push shows the whole picture.
- An item that disappears leaves both lists. If it comes back later, it is news again.
- Not seeded (`AlertState.Seeded` is ignored here): orphans already on disk at the upgrade are
  exactly what the user wants to hear about.
- No recovery message. Files leaving because the user cleaned them up is not news.

## Message

Title: `Files the daemon no longer tracks` (with a count when more than one item).
One line per item, largest first, at most 10, then `…and N more (X GiB)`:

```
0e2ec14f…: [Erai-raws] Zombie Sagashitemasu - 04 [1080p …].mkv, 1.35 GiB
b1ef1497…: seeding with no record: [ToonsHub] Im Dating a Dark Summoner S01E01 …, 0.46 GiB
Total 20.6 GiB in /mnt/hdd/JellyfinMedia/Animes/.torrents. Nothing was deleted.
```

The line for a folder names its first entry, which is the torrent's file or root folder. A System
alert reaches every webhook regardless of `anime_sources`, like `library_missing`.

The daemon log gets one `Warn` per confirmed item with the full path. The push stays short, and the
log is where a later investigation starts.

## Known limit: the library folder

A video in `completed_anime_path` that no record names is **not** reported. The library is the
user's folder: it can hold videos the daemon never put there (decisions/029, #121), and Jellyfin
writes its own `.nfo` files there, so there is no reliable marker of "the daemon made this".

Cost, measured on the incident: "Magic Repo Man" E01–E02 (2.6 GiB) were library-only and stay
invisible. A library file that is a hardlink of an untracked download folder is still covered,
through the folder. Revisit if library-only orphans keep showing up after the backlog fixes.

## Files

| File | Change |
|---|---|
| `internal/notifications/notifications.go` | `UntrackedFiles` event, string `untracked_files`, `alertTitle` |
| `internal/notifications/state.go` | the two `AlertState` fields |
| `internal/daemon/untracked.go` (new) | `findUntracked(downloadPath, saved, torrents) []untrackedItem` (pure apart from reading the folder) and `trackUntracked(s, found) []notifications.Episode` |
| `internal/daemon/health.go` | `passAlerts` gains `torrents` and `downloadPath`; `alertsAfterPass` calls the two above |
| `internal/daemon/verification.go` | passes a fresh `backend.List()` and `configs.DownloadPath()` |
| `frontend/src/lib/domain/notificationEvents.ts` | event in the `system` group |
| `frontend/messages/en.json`, `pt-BR.json` | `notifications_event_untracked_files` |
| `docs/agents/config.md` | events table row |
| `docs/agents/architecture.md` | alert list, and "detection never deletes" |
| `docs/agents/decisions/` | new entry: the detector never deletes, and the library is out of scope |
| `docs/backlog/orphan-files-are-invisible.md` | deleted once shipped |

## Tests

### Go unit (most of the coverage)

`findUntracked`, on a temp dir:

- folder with a record → not reported; record hash in upper case → not reported;
- folder used by a session torrent's `DataDir` with no record (still downloading) → not reported;
- folder with neither → reported, with its first entry's name;
- dot-entries and a regular file at the top level → not reported;
- size: a pack folder with nested files, and a file hardlinked into a second temp "library" dir →
  counted once;
- session torrent with no record → reported with `BytesTotal`;
- download folder missing → nothing, no error.

`trackUntracked`, on an in-memory `AlertState`:

- first sighting → no item, `UntrackedSeen` recorded;
- second sighting → fires, lists everything confirmed;
- third pass, same set → silent;
- a new item next to an announced one → fires again (after its own second sighting), listing both;
- item gone → leaves both lists; back later → needs two sightings and fires again;
- restart: same sequence through a state file (`OpenState` on a temp path), like
  `TestTrackCheckFailing_SurvivesRestart`.

Through a whole pass (`verification_test.go` harness, `FakeBackend` + temp dirs), the regression
that matters:

- **The incident:** a record whose anime goes to a delete status, its torrent folder on disk. The
  pass deletes the record and calls `Remove`. `FakeBackend.Remove` never touches the disk, which is
  what rain did on 2026-10-25 with the wrong path. Two passes later → `untracked_files` fires with
  that folder.
- A torrent the pass removed together with its record, whose folder is really gone → not reported.
  Taking the start-of-pass `List()` instead of a fresh one makes this test fail.
- An aborted pass (`pass_error`) runs no detection and does not advance `UntrackedSeen`.
- A pass whose post-cleanup `LoadSavedEpisodes` fails reports nothing.

`notifications`: event string, `isAlert`, title with one and with several items, and a webhook
filtered by `anime_sources` still gets it.

### Frontend unit

`notificationEvents.test.ts`: the event is in the `system` group and has a label. The i18n key
exists in both locales.

### Replay of the homelab, on this machine

Unit tests use `FakeBackend`, so they cannot prove that rain names folders the way detection
expects (`<DataDir>/<id>`, read through `DataDir`), that the real webhook goes out once, or that the
alert reads right against a real library. The incident itself is replayed here instead, with
[`scripts/data-snapshot.py`](../../../scripts/data-snapshot.py) and the sandbox
([commands.md](../../agents/commands.md#replaying-a-real-installation)). The homelab is only read,
once, to capture it; what happens there afterwards (cleaning the orphans) doesn't affect the test.

The snapshot of 2026-12-05 is 539 files, 373 inodes, 332 hardlinks, 135 GiB apparent and 4 KB on
disk. Already measured on it, before this feature:

| Run | Daemon | Config | Result |
|---|---|---|---|
| Control | current tree | intact | 0 torrents removed; 119 records, 22 untracked folders (20.6 GiB), 22 library videos no record names |
| Incident | v2.11.4 (yuzu's version) | truncated | config recreated with defaults, root swap, **53 torrents removed, records 119 → 53**, untracked folders 22 → 75 (84.2 GiB), every library video left with no record. Same shape as 2026-10-25 |
| Fix (decisions/137) | current tree | truncated | config refused, daemon stopped, nothing touched |

With the feature, the acceptance runs, each from a fresh seed, with a local catcher (a small HTTP
server in the scratchpad that prints each body) as the only webhook, subscribed to
`untracked_files`:

1. **Control:** `POST /check` → nothing. Second check → one webhook listing the 22 folders,
   20.6 GiB, largest first, cut at 10 lines. Third check → nothing. The 22 library-only videos
   (Magic Repo Man included) are not in it.
2. **Incident on top of the feature:** truncate the config on a build of the feature with #137
   reverted (a throwaway worktree). Two checks after the bad one → the 75 folders, 84.2 GiB. This is
   the tripwire doing its job on the very bug it was designed after.
3. **Re-arm:** delete one folder, check, put it back, check twice → fires again, listing it.
4. **Downloads in flight:** add a torrent through the picker and check right away → not reported
   (its folder belongs to a session torrent). The mock magnet never downloads, so this also covers a
   torrent stuck in metadata.

What the replay can't cover: a torrent seeding with no record (`session.db` stays on the homelab,
or the sandbox would announce real torrents to their trackers). Unit tests only.

No browser step: the only UI change is one more checkbox in the event list, and the frontend unit
test covers its presence. I run all of this; nothing needs to happen on your PC or on the homelab.

## Order

Ships **after** the incomplete-list fix: with that bug open, an alert right after an AniList hiccup
would describe a mass deletion that already happened. With it fixed, a firing alert means a new
bug. The two can go in the same release.
