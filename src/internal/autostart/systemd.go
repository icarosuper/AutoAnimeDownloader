package autostart

import "fmt"

// SystemdUnit is the user unit that infra/linux and the AUR packages install.
const SystemdUnit = "autoanimedownloader.service"

// systemdUnit is the Linux entry. Enabling and disabling never start or stop the running daemon.
type systemdUnit struct{ run runner }

// state is "enabled", "disabled", or something else when there is no unit or no systemd. The exit
// code is not zero for "disabled" either, so only the output counts.
func (u systemdUnit) state() string {
	state, _ := u.run("systemctl", "--user", "is-enabled", SystemdUnit)
	return state
}

func (u systemdUnit) installed() bool {
	state := u.state()
	return state == "enabled" || state == "disabled"
}

func (u systemdUnit) enabled() (bool, error) {
	switch state := u.state(); state {
	case "enabled":
		return true, nil
	case "disabled":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected state of %s: %q", SystemdUnit, state)
	}
}

func (u systemdUnit) set(on bool) error {
	verb := "disable"
	if on {
		verb = "enable"
	}
	if _, err := u.run("systemctl", "--user", verb, SystemdUnit); err != nil {
		return fmt.Errorf("failed to %s %s: %w", verb, SystemdUnit, err)
	}
	return nil
}
