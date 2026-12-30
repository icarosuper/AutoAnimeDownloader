// Package launchd names the macOS user agent that `make install-user` installs. A leaf on purpose:
// both the CLI and diagnostics need the label.
package launchd

// Label is the agent's name in infra/macos; its plist is <Label>.plist.
const Label = "io.github.icarosuper.autoanimedownloader"
