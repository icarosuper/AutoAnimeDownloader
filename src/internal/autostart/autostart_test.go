package autostart

import (
	"AutoAnimeDownloader/src/internal/launchd"
	"errors"
	"strings"
	"testing"
)

// fakeRunKey stands in for the Run value: "" is no value. It also counts the writes.
func fakeRunKey(t *testing.T, initial string) (value *string, writes *int) {
	t.Helper()
	value, writes = &initial, new(int)
	useMechanism(t, runKey{
		read:   func() (string, error) { return *value, nil },
		write:  func(command string) error { *value = command; *writes++; return nil },
		delete: func() error { *value = ""; return nil },
	})
	return value, writes
}

func useMechanism(t *testing.T, m mechanism) {
	t.Helper()
	origSystem, origBuild := system, isBuild
	system, isBuild = m, true
	t.Cleanup(func() { system, isBuild = origSystem, origBuild })
}

func isEnabled(t *testing.T) bool {
	t.Helper()
	on, err := Enabled()
	if err != nil {
		t.Fatal(err)
	}
	return on
}

func TestRefreshNeverTurnsStartAtLoginOn(t *testing.T) {
	_, writes := fakeRunKey(t, "")

	if err := Refresh(); err != nil {
		t.Fatal(err)
	}

	if *writes != 0 || isEnabled(t) {
		t.Errorf("writes=%d enabled=%v, want a boot to register nothing the user didn't ask for", *writes, isEnabled(t))
	}
}

func TestRefreshFollowsAnUpdateToItsNewFile(t *testing.T) {
	value, _ := fakeRunKey(t, `"C:\old\AutoAnimeDownloader_v1.exe"`)

	if err := Refresh(); err != nil {
		t.Fatal(err)
	}

	if want, _ := startCommand(); *value != want {
		t.Errorf("Run value is %s, want the running executable %s", *value, want)
	}
}

func TestRefreshLeavesACurrentEntryAlone(t *testing.T) {
	command, err := startCommand()
	if err != nil {
		t.Fatal(err)
	}
	_, writes := fakeRunKey(t, command)

	if err := Refresh(); err != nil {
		t.Fatal(err)
	}

	if *writes != 0 {
		t.Errorf("wrote the Run value %d times, want none when it is already right", *writes)
	}
}

func TestRefreshRegistersNothingInADevBuild(t *testing.T) {
	_, writes := fakeRunKey(t, `"C:\release.exe"`)
	isBuild = false

	if err := Refresh(); err != nil {
		t.Fatal(err)
	}

	if *writes != 0 {
		t.Error("a dev build registered its own executable, a temporary one under `go run`")
	}
}

func TestSetEnabledTurnsItOnAndOff(t *testing.T) {
	fakeRunKey(t, "")

	for _, on := range []bool{true, false} {
		if err := SetEnabled(on); err != nil {
			t.Fatal(err)
		}
		if isEnabled(t) != on {
			t.Errorf("enabled=%v after SetEnabled(%v)", isEnabled(t), on)
		}
	}
}

// fakeSystemctl answers like systemctl, which exits with an error for a disabled or missing unit.
func fakeSystemctl(state *string, stuck bool) runner {
	return func(_ string, args ...string) (string, error) {
		switch args[1] {
		case "enable", "disable":
			if !stuck {
				*state = args[1] + "d"
			}
			return "", nil
		default:
			if *state == "enabled" {
				return *state, nil
			}
			return *state, errors.New("exit status 1")
		}
	}
}

func TestSystemdUnitTurnsOnAndOff(t *testing.T) {
	state := "enabled"
	useMechanism(t, systemdUnit{run: fakeSystemctl(&state, false)})

	for _, on := range []bool{false, true} {
		if err := SetEnabled(on); err != nil {
			t.Fatal(err)
		}
		if isEnabled(t) != on || !Available() {
			t.Errorf("enabled=%v available=%v after SetEnabled(%v)", isEnabled(t), Available(), on)
		}
	}
}

func TestOptionIsHiddenWithoutAnInstalledUnit(t *testing.T) {
	for _, state := range []string{"", "not-found", "masked", "static"} {
		useMechanism(t, systemdUnit{run: fakeSystemctl(&state, false)})
		if Available() {
			t.Errorf("available with the unit in state %q", state)
		}
	}
}

func TestSetEnabledFailsWhenTheSystemKeepsTheOldState(t *testing.T) {
	state := "enabled"
	useMechanism(t, systemdUnit{run: fakeSystemctl(&state, true)})

	if err := SetEnabled(false); err == nil {
		t.Error("want an error: the unit is still enabled, for every user for example")
	}
}

func TestLaunchdAgentStateComesFromTheDisabledList(t *testing.T) {
	for want, lines := range map[bool][]string{
		true:  {"", `"` + launchd.Label + `" => enabled`, `"` + launchd.Label + `" => false`, `"other.app" => disabled`},
		false: {`"` + launchd.Label + `" => disabled`, `"` + launchd.Label + `" => true`},
	} {
		for _, line := range lines {
			out := strings.Join([]string{"disabled services = {", "\t\t" + line, "\t}"}, "\n")
			useMechanism(t, launchdAgent{run: func(string, ...string) (string, error) { return out, nil }})
			if isEnabled(t) != want {
				t.Errorf("enabled=%v for %q, want %v", !want, line, want)
			}
		}
	}
}
