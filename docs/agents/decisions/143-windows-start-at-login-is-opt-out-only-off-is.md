# 143. Windows start at login is opt-out: only "off" is stored, and the Run value is rewritten at every boot

**Location:** `internal/autostart/autostart.go` — `Available`, `Enabled`, `SetEnabled`,
`Refresh`;
`autostart_windows.go` writes `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`; `main.go`
calls `Refresh` at boot; the tray's "Start with Windows" checkbox calls `SetEnabled`. Pinned by
`TestRefreshRegistersOnAFreshDataDir`, `TestRefreshRegistersNothingInADevBuild` and
`TestTurningItOffSurvivesTheNextBoot`.

**What it looks like:** the app adds itself to the user's startup programs without asking, keeps a
marker file for "off" and none for "on", and writes the same registry value on every start.

**Why it's right:** on Linux the package installs a systemd user unit: the daemon starts at login
there without the user doing anything. A Windows user only gets an `.exe`, and without this has to
open it after every login. On by default keeps Windows the same as Linux, and the checkbox is one
click away. Storing only "off" makes it reach installs that predate
the feature, whose data dir has nothing about it. The release file has the version in its name
(`AutoAnimeDownloader_Windows_v2.13.0.exe`), so after an update the old path in the Run value points
at the old file or at nothing; rewriting it at boot with `os.Executable()` keeps it on the running
file. In a `dev` build `Available` is false, so `Refresh` does nothing and the tray hides the
checkbox: `go run` would register a temporary executable.

**Don't "fix" by:**
- Storing "on" or a "first run done" flag: an existing install would never get it, and the
  `firstBoot` signal in `main.go` is gone once `config.json` exists.
- Writing the Run value only when the checkbox changes: the first update breaks it.
- A Windows Service: it runs outside the user's session, with no tray, another `%APPDATA%` and no
  mapped drives, where a library may well be.
- A startup-folder shortcut instead of the Run key: same update problem, and a file to clean up.
