// Package launchd names the macOS user agent that `make install-user` installs. A leaf on purpose:
// the CLI, autostart and diagnostics need it.
package launchd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Label is the agent's name in infra/macos; its plist is <Label>.plist.
const Label = "io.github.icarosuper.autoanimedownloader"

// Domain is the login session of the current user, where the agent runs.
func Domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// Target is how launchctl names the agent.
func Target() string { return Domain() + "/" + Label }

// Installed reports whether `make install-user` put the agent in place.
func Installed() bool {
	_, err := os.Stat(PlistPath())
	return runtime.GOOS == "darwin" && err == nil
}

func PlistPath() string {
	return filepath.Join(os.Getenv("HOME"), "Library", "LaunchAgents", Label+".plist")
}
