# 142. On macOS the daemon runs in a goroutine and the tray owns the main thread

**Location:** `internal/tray/mainloop_darwin.go` — `RunMain`, `runLoop`; `cmd/daemon/main.go` —
`main`, which only parses flags and hands `runDaemon` to `tray.RunMain`.

**What it looks like:** `main` wrapping the whole daemon in a tray function, an `init` that locks an
OS thread, `os.Exit(0)` after the daemon returns and two `select {}` that never end. On Linux and
Windows `RunMain` just calls the daemon and the tray runs in its own goroutine.

**Why it's right:** AppKit only accepts UI calls from the process's main thread. With the tray in a
goroutine, the daemon crashed in native code a moment after starting on macOS. The main goroutine is
only guaranteed to be on that thread when it is locked during `init`.

The exits differ from the other systems too:

- Quit in the menu calls `systray.Quit`, which on macOS stops the loop **without** calling `onExit`.
  `RunMain` calls it itself, otherwise Quit would remove the icon and leave the daemon running.
- When macOS terminates the app (logout), `onExit` runs and the process ends as soon as it returns.
  Blocking there gives the daemon time to close the torrent session and remove the PID file.
- Either way the daemon ends the process, after its `defer`s ran. Exit code 0 is what tells launchd
  not to restart it (`KeepAlive` / `SuccessfulExit` in `infra/macos`).

**Don't "fix" by:** starting the tray in a goroutine on every system, removing the `init` lock, or
replacing the `select {}` with a `return`: main returning ends the process in the middle of the
shutdown.
