package autostart

import (
	"AutoAnimeDownloader/src/internal/launchd"
	"fmt"
	"os"
	"strings"
)

// launchdAgent is the macOS entry. launchd keeps a list of disabled agents, apart from the plist: a
// disabled one is not loaded at login. It also can't be started by hand, which the CLI works around.
type launchdAgent struct{ run runner }

func (a launchdAgent) installed() bool {
	_, err := os.Stat(launchd.PlistPath())
	return err == nil
}

func (a launchdAgent) enabled() (bool, error) {
	out, err := a.run("launchctl", "print-disabled", launchd.Domain())
	if err != nil {
		return false, fmt.Errorf("failed to list the disabled agents: %w", err)
	}
	return !listsAsDisabled(out), nil
}

// listsAsDisabled looks for `"<label>" => disabled`. An agent never disabled is not in the list, and
// older systems print true instead of disabled.
func listsAsDisabled(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if state, ok := strings.CutPrefix(strings.TrimSpace(line), `"`+launchd.Label+`" => `); ok {
			return state == "disabled" || state == "true"
		}
	}
	return false
}

func (a launchdAgent) set(on bool) error {
	verb := "disable"
	if on {
		verb = "enable"
	}
	if _, err := a.run("launchctl", verb, launchd.Target()); err != nil {
		return fmt.Errorf("failed to %s the launchd agent: %w", verb, err)
	}
	return nil
}
