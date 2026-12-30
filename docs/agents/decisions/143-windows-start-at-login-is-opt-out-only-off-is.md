# 143. Windows start at login is off until the user turns it on, and the Run value is the only state

**Location:** `internal/autostart/autostart.go` — `Available`, `Enabled`, `SetEnabled`, `Refresh`;
`autostart_windows.go` reads and writes `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`;
`main.go` calls `Refresh` at boot; the tray's "Start with Windows" checkbox calls `SetEnabled`.
Pinned by `TestRefreshNeverTurnsStartAtLoginOn`, `TestRefreshFollowsAnUpdateToItsNewFile`,
`TestRefreshLeavesACurrentEntryAlone` and `TestRefreshRegistersNothingInADevBuild`.

**What it looks like:** Linux starts at login after installing and Windows doesn't; nothing in
`config.json` or the data dir says whether it is on; every boot may write to the registry.

**Why it's right:** it was on by default at first, to match Linux, and was never released that way. On
the first real test (2026-12-29) Microsoft Defender flagged the app as
`Behavior:Win32/Persistence.A!ml` about a second after the first launch: it killed the daemon,
deleted the `.exe` and removed the Run value. An unsigned program with no window that adds itself to
startup unasked behaves like malware, and the user had no say. On Linux the user runs an installer;
on Windows they only open an `.exe`. Off by default is not known to be enough for Defender: signing
the binary is the lasting answer.

The Run value is the only state, so the checkbox can't disagree with it: when Defender or the user
removes the value, the checkbox shows off after a restart. The one thing it misses is an entry
disabled in Task Manager, which lives in another key.

The release file has the version in its name (`AutoAnimeDownloader_Windows_v2.13.0.exe`), so after an
update the old path points at the old file or at nothing. `Refresh` rewrites it with
`os.Executable()`, only when the entry exists and the path changed. In a `dev` build `Available` is
false, so `Refresh` does nothing and the tray hides the checkbox: `go run` would register a temporary
executable.

**Don't "fix" by:**
- Turning it on at first boot, "like Linux".
- A setting or marker file next to the Run value: two states that can disagree.
- Writing the Run value only when the checkbox changes: the first update breaks it.
- A Windows Service: it runs outside the user's session, with no tray, another `%APPDATA%` and no
  mapped drives, where a library may well be.
- A startup-folder shortcut or a scheduled task to get past Defender: the same behavior by another
  route, and one more thing to clean up.
