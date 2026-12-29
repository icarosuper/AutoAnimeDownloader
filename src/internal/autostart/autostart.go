// Package autostart starts the daemon at login on Windows, where nothing installs a startup entry
// for it, as the Linux package does with a systemd unit. It is on unless the user turned it off:
// the data dir holds a marker for "off", never one for "on", so an install that predates the
// feature gets it too (decisions/143).
package autostart

import (
	"AutoAnimeDownloader/src/internal/version"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const disabledMarker = "autostart_disabled"

// Swapped in tests, which must never write to the real Run key.
var (
	// Not in a dev build: `go run` would register the path of a temporary executable.
	available  = supported && version.Version != "dev"
	register   = registerRunValue
	unregister = unregisterRunValue
)

// Available reports whether this build can start at login: the tray hides the option otherwise.
func Available() bool { return available }

func Enabled(dataDir string) bool {
	_, err := os.Stat(filepath.Join(dataDir, disabledMarker))
	return errors.Is(err, fs.ErrNotExist)
}

func SetEnabled(dataDir string, on bool) error {
	marker := filepath.Join(dataDir, disabledMarker)
	if on {
		if err := register(); err != nil {
			return err
		}
		if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := unregister(); err != nil {
		return err
	}
	return os.WriteFile(marker, nil, 0644)
}

// Refresh rewrites the Run value with the path of the running executable, so an update that ships
// under a new file name keeps starting at login. Runs at every boot.
func Refresh(dataDir string) error {
	if !available || !Enabled(dataDir) {
		return nil
	}
	return register()
}
