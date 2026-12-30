# 145. A second Windows daemon on the same data dir opens the web UI and exits, detected by a named mutex

**Location:** `cmd/daemon/instance_windows.go` — `alreadyRunning`; `cmd/daemon/main.go` — the check
right after the `--debug-anime` branch. `instance_other.go` always answers false.

**What it looks like:** a mutex that is created, never locked and never closed, while `daemon.pid`
already exists; "access denied" read as "running"; a guard on Windows only, that `--debug-anime`
skips.

**Why it's right:** the daemon runs with no window, so a user who doesn't notice the tray
icon opens the `.exe` again. The second process used to overwrite the PID file, take over the Run value
and then die on the port, with the error only in `daemon.log`. Now it does what the user wanted.

- Windows drops the mutex when the process ends, however it ends. A crash leaves the PID file behind,
  and Windows may give its number to another process.
- The handle stays open because it is what keeps the mutex alive.
- A daemon started as administrator holds a mutex a normal process can't open: denied means it exists.
- The name has a hash of the data dir, so a scratch daemon runs next to the real one.
- On Linux and macOS a service manager runs one daemon, and one started by hand fails in a terminal,
  where the error shows.
- `--debug-anime` doesn't touch the data dir and has to work next to a running daemon.

**The cost:** opening a new version while the old one runs opens the old one, and the Run value stays
on the old file. The README says to quit it from the tray first.

**Don't "fix" by:**
- Closing the handle, or checking the PID file instead.
- Moving the check after the logger, the PID file or `autostart.Refresh`: the second process would
  already have written over the first one's files.
- Dropping the data dir from the name.
