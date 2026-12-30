# 144. The Windows daemon is a GUI binary: the logger writes to every destination even when one fails, and it never spawns a console program

**Location:** `docker/Dockerfile.build.windows` — `-H=windowsgui` on the daemon only;
`internal/logger/logger.go` — `teeWriter`, used by `Init` and `InitDebug`;
`internal/daemon/helpers.go` — `OpenBrowser`'s `rundll32` branch; `cmd/daemon/console_windows.go`
— `attachParentConsole`.

**What it looks like:** a hand-written `io.MultiWriter`, `rundll32 url.dll,...` where
`cmd /c start` is the well-known way, and a raw `AttachConsole` call at the top of `main`.

**Why it's right:** built for the console subsystem, the daemon opened a terminal at every login,
and closing it killed the daemon. As a GUI binary it opens nothing, and three things follow:
- Started from Explorer or the Run key it has no valid stderr. `io.MultiWriter` stops at the first
  writer that fails, so with stderr first `daemon.log` stayed empty; with the file first, a full disk
  silenced stderr, which is what `journalctl` and `docker logs` show. `teeWriter` tries them all and
  still returns the error. Pinned by `TestTeeWriterReachesTheOtherDestinationWhenOneFails`.
- `cmd` is a console program, and a console child of a GUI process gets its own window: every
  "Open" from the tray flashed one. `rundll32` is a GUI program.
- Started from a terminal it has no stdout or stderr either. `attachParentConsole` attaches to the
  parent's console and reopens `CONOUT$`, so the logs show there again. It does nothing when stderr
  is already valid (redirected to a file or a pipe), which would otherwise be replaced.

The CLI stays a console program: its output is the point.

**Don't "fix" by:**
- Going back to `io.MultiWriter`, in either order: `daemon.log` goes silent on Windows, or stderr
  does everywhere when the file can't be written.
- `cmd /c start` in `OpenBrowser`: it flashes a console.
- Hiding the console from code (`FreeConsole`, `ShowWindow`) instead of the flag: the window still
  flashes at every start, and the console host still exists to be closed.
