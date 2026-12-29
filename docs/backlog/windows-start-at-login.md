# Windows has no start at login, and doing it by hand has rough edges

Found on 2026-12-29 while porting the daemon to macOS. Not started. Delete this file when it is fixed
or dropped.

Everything below comes from reading the code on a Mac. Nothing was run on Windows yet.

## Symptom

On Linux the package installs a systemd user unit and the daemon starts by itself. The macOS port
does the same with a launchd agent. On Windows the user downloads an `.exe` and has to open it after
every login.

It can already be done by hand, with no admin rights and no installer:

1. Put the `.exe` in a folder where it can stay.
2. `Win+R`, then `shell:startup`.
3. Create a shortcut to the `.exe` in the folder that opens.

Config and state live in `%APPDATA%\.autoAnimeDownloader`, so it doesn't matter where the `.exe` is.

So this blocks nobody, but the README doesn't mention it and the result has rough edges:

- **A console window opens at every login**, and closing it kills the daemon. The binary is built for
  the console subsystem: no `-H=windowsgui` in `docker/Dockerfile.build.windows`.
- **An update breaks the shortcut.** The released file has the version in its name
  (`AutoAnimeDownloader_Windows_v2.13.0.exe`), so the shortcut keeps opening the old one.
- **The tray icon may be blank.** `src/internal/tray/icon.go` embeds a PNG for every platform, and
  systray expects the bytes of an `.ico` on Windows. Check this first: without the console, the tray
  is the main way to quit.

## Proposed solutions

In order. Each one is useful without the next.

### 1. Document the manual way

Add the three steps above to the Windows section of the README, with the advice to rename the file
to a fixed name (`AutoAnimeDownloader.exe`) and overwrite it on update. No code.

### 2. Drop the console window

Add `-H=windowsgui` to the daemon's `-ldflags` in `docker/Dockerfile.build.windows`. The CLI keeps
the console. It can't ship as that one flag alone:

- **`daemon.log` would probably stop being written.** `Init` in `src/internal/logger/logger.go` uses
  `io.MultiWriter` with stderr before the file, and `io.MultiWriter` stops at the first writer that
  fails. A GUI process started from a shortcut has no valid stderr. Put the file first, or leave
  stderr out when it is not usable.
- **`InitDebug` has the same order**, so the `--debug-anime` trace has the same problem, and its
  terminal output is lost either way.
- **The tray icon has to work**: ship an `.ico` for Windows if the PNG doesn't show.
- **Opening the browser may flash a console**: `OpenBrowser` in `src/internal/daemon/helpers.go` runs
  `cmd /c start`, and a console child of a GUI process gets its own window.
  `rundll32 url.dll,FileProtocolHandler <url>` avoids it.

### 3. A "Start with Windows" switch

A checkbox in the tray menu that writes or removes a value under
`HKCU\Software\Microsoft\Windows\CurrentVersion\Run` with the quoted path of the running `.exe`. No
admin rights. The value has to be rewritten when the `.exe` runs from a new path, or an update breaks
it like the shortcut. If it is also exposed in the web UI through an endpoint, it needs a CLI command
in the same change (see CLI parity in `CLAUDE.md`).

### 4. An installer

Per user, in `%LOCALAPPDATA%\Programs`, with a fixed file name, a Start menu entry, start at login
and an uninstaller. Inno Setup can do this without admin rights. It fixes the update problem for good.

## Not a Windows Service

The `v3.1.0` section of `docs/TODO.md` says "detach and run as a background service". Start at login
is the better fit, and is what the systemd user unit and the launchd agent already do. A service runs
outside the user's session: no tray icon, a different `%APPDATA%` unless it is set to run as the
user, and no access to the user's mapped drives, where a library may well be.

## Recommendation

Do 1 and 2 now, leave 3 and 4 for `v3.1.0`, and reword that TODO line to "start at login, without a
console window". 3 and 4 stamp the app's name in the registry and in the install path, so they should
come after the `v3.0.0` rename.

## What to check on Windows

- [ ] The `shell:startup` shortcut starts the daemon after a real logout and login
- [ ] The tray icon shows, and Open and Quit work
- [ ] What closing the console window does to running downloads and to `daemon.pid`
- [ ] With `-H=windowsgui`: `daemon.log` is still written, starting from Explorer and not a terminal
- [ ] With `-H=windowsgui`: opening the web UI from the tray doesn't flash a console
- [ ] What opening the `.exe` a second time does while the first is still running
- [ ] SmartScreen or antivirus complaints about the unsigned `.exe`, before and after the flag
