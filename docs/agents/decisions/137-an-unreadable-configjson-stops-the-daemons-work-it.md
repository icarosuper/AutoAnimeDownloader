# 137. An unreadable config.json stops the daemon's work, it is never replaced by the defaults

**Location:** `internal/files/filemanager.go` — `LoadConfigs`, `ErrConfigUnreadable`;
`internal/api/server.go` — `StartDaemonLoop` (reports it); `internal/daemon/passerror.go` —
`ConfigPassError`. Pinned by `TestLoadConfigs_RefusesAnUnreadableFileAndLeavesItAlone`.

**What it looks like:** a daemon that gives up over a file it could recreate. A missing config.json
gets the defaults, so an empty or truncated one seems to deserve the same.

**Why it's right:** a missing file is a first run; a broken one is an install that has a library.
That is what the daemon did until 2026-10-25, when a real config.json was found truncated after an
update (cause unknown, no reboot involved). It was rewritten with the defaults, so
`completed_anime_path` became `~/Animes`, the root swap check fired, 168 records lost their
`LibraryPaths` and dozens of torrents were removed. "Magic Repo Man" (media 202250) E01 and E02 were
then organized into the wrong folder before the path was fixed. Three days later the status deletion
removed those records and left the real files on the HDD, with nothing tracking them.

So `LoadConfigs` returns an error and leaves the file alone. Every caller already handled one: a
pass aborts with `pass_error_code: config`, the job queue skips its tick, the API answers 500. At
boot neither the torrent session nor the loop starts, and `StartDaemonLoop` records the error,
because no pass will run to say it. The message names the file and the way out: fix it, or delete it
to start over. After that the loop has to be started (UI, CLI or a restart).

`PUT /config` refuses too, since it loads the previous config first. The trade-off accepted is that
a broken config cannot be replaced from the web UI: what is there may be one comma away from right.

**Don't "fix" by:** recreating the defaults "with a backup of the broken file" (the backup saves the
settings, the pass that runs on the defaults still lets go of the library); treating the empty file
as a first run (that is what truncation leaves); letting `PUT /config` through when the previous
config is unreadable (it would erase the only copy).
