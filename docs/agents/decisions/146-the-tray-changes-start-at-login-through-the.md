# 146. The tray changes start at login through the installed service, and the system holds the only state

**Location:** `internal/autostart/` — `systemd.go`, `launchd.go`; `internal/cli/launchd.go` —
`withAgentEnabled`; `internal/tray/tray.go` — `onReady`; the install targets in
`infra/linux/Makefile` and `infra/macos/Makefile`. Windows is in decisions/143. Pinned by the
`TestSystemdUnit*`, `TestLaunchdAgent*`, `TestOptionIsHidden*`, `TestSetEnabledFails*` and
`TestWithAgentEnabled*` tests.

**What it looks like:** the checkbox runs `systemctl` and `launchctl` and saves nothing in
`config.json`; the option disappears without an installed service; `start` on macOS enables an agent
and disables it again; the installers ask for the old state before enabling.

**Why it's right:**

- `systemctl --user enable`/`disable` and `launchctl enable`/`disable` change the next login and leave
  the running daemon alone. The system stores the state, so changing it from a terminal and from the
  tray is the same thing.
- With no unit or agent there is nothing to turn on: a binary run by hand, or Docker. The app doesn't
  install a service from the tray.
- launchd refuses to load a disabled agent, even by hand. Without the workaround, turning the option
  off would break `autoanimedownloader start` after a `stop` or a new login. The agent is enabled only
  around the `launchctl` call, and Ctrl+C can't skip disabling it again (`withAgentEnabled`). The tray
  reads the state again each time its menu opens, so it never keeps a value from that moment.
- `SetEnabled` reads the state back: a unit enabled for every user (`systemctl --global`) stays on
  after a successful `disable`, and the checkbox must not say otherwise.
- `make install-user` is also the update. Enabling every time would undo the user's choice, so an
  existing service that is off stays off. A first install that fails to enable the unit removes it, so
  the next try doesn't read "disabled" as a choice. Uninstalling forgets the choice.

**Don't "fix" by:**
- Saving the choice in `config.json` or the data dir: two states that can disagree.
- `RunAtLoad` in the plist instead of `launchctl disable`: `KeepAlive` with `SuccessfulExit` implies
  it, and an update rewrites the plist.
- An XDG autostart entry (`~/.config/autostart`) next to the systemd unit: two daemons at login.
