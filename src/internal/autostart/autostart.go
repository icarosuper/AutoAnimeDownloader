// Package autostart starts the daemon at login on Windows, where nothing installs a startup entry
// for it, as the Linux package does with a systemd unit. It is off until the user turns it on in the
// tray, and the Run value itself is the only state (decisions/143).
package autostart

import (
	"AutoAnimeDownloader/src/internal/version"
	"fmt"
	"os"
)

// Swapped in tests, which must never touch the real Run key.
var (
	// Not in a dev build: `go run` would register the path of a temporary executable.
	available  = supported && version.Version != "dev"
	registered = readRunValue
	register   = writeRunValue
	unregister = deleteRunValue
)

// Available reports whether this build can start at login: the tray hides the option otherwise.
func Available() bool { return available }

func Enabled() (bool, error) {
	command, err := registered()
	return command != "", err
}

func SetEnabled(on bool) error {
	if !on {
		return unregister()
	}
	command, err := startCommand()
	if err != nil {
		return err
	}
	return register(command)
}

// Refresh points an existing entry at the running executable, so an update that ships under a new
// file name keeps starting at login. Runs at every boot, and never creates the entry.
func Refresh() error {
	if !available {
		return nil
	}
	current, err := registered()
	if err != nil || current == "" {
		return err
	}
	command, err := startCommand()
	if err != nil || command == current {
		return err
	}
	return register(command)
}

func startCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to resolve the executable path: %w", err)
	}
	return `"` + exe + `"`, nil
}
