// Package autostart reads and changes whether the daemon starts at login, through what each system
// already uses for it: the Run key on Windows (decisions/143), the installed systemd user unit on
// Linux and the installed launchd agent on macOS (decisions/146). The system holds the only state.
package autostart

import (
	"AutoAnimeDownloader/src/internal/version"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type mechanism interface {
	// installed reports whether there is an entry to turn on or off.
	installed() bool
	enabled() (bool, error)
	set(on bool) error
}

// runner runs a command and returns its trimmed stdout, which may be useful even with an error.
type runner func(name string, args ...string) (string, error)

func runCommand(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func mechanismFor(goos string) mechanism {
	switch goos {
	case "windows":
		return runKey{read: readRunValue, write: writeRunValue, delete: deleteRunValue}
	case "linux":
		return systemdUnit{run: runCommand}
	case "darwin":
		return launchdAgent{run: runCommand}
	}
	return nil
}

// Swapped in tests, which must never touch the real entry.
var (
	system  = mechanismFor(runtime.GOOS)
	isBuild = version.Version != "dev"
)

// Available reports whether this build can turn start at login on or off: the tray hides the option
// otherwise. Never in a dev build: on Windows `go run` would register a temporary executable, and
// elsewhere it would change the installed app.
func Available() bool { return isBuild && system != nil && system.installed() }

func Enabled() (bool, error) {
	if system == nil {
		return false, nil
	}
	return system.enabled()
}

func SetEnabled(on bool) error {
	if system == nil {
		return fmt.Errorf("start at login is not supported on %s", runtime.GOOS)
	}
	if err := system.set(on); err != nil {
		return err
	}
	// The command can succeed and change nothing: a unit enabled for every user stays on.
	now, err := system.enabled()
	if err != nil {
		return err
	}
	if now != on {
		return fmt.Errorf("the system still reports start at login as %v", now)
	}
	return nil
}

// Refresh points an existing Windows entry at the running executable. Runs at every boot, and never
// creates the entry. The Linux and macOS entries name a fixed path.
func Refresh() error {
	key, ok := system.(runKey)
	if !ok || !Available() {
		return nil
	}
	return key.refresh()
}
