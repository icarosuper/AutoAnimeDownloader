# AutoAnimeDownloader - macOS Installation

Works on Apple Silicon and Intel, macOS 13 or later.

1. Extract this archive
2. Run `make install-user` in the extracted directory (no sudo)

If macOS says a file "cannot be opened because the developer cannot be verified", the download was
marked by the browser. Run `xattr -dr com.apple.quarantine .` in this directory and try again.

This installs, for the current user:
- `~/.local/bin/autoanimedownloader-daemon` (with the web UI embedded)
- `~/.local/bin/autoanimedownloader` (CLI)
- a launchd user agent, which starts the daemon now and at every login. Uncheck "Start at login" in
  the menu bar icon to keep it from starting by itself; updates respect that

Open the web UI at http://localhost:8091 or from the icon in the menu bar. Quit in that menu stops
the daemon until `autoanimedownloader start` or, with "Start at login" on, the next login.

To uninstall, run `make uninstall-user` in this directory.
