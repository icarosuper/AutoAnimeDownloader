package autostart

import "testing"

// fakeRunKey stands in for the Run value: "" is no value. It also counts the writes.
func fakeRunKey(t *testing.T, initial string) (value *string, writes *int) {
	t.Helper()
	value, writes = &initial, new(int)
	origAvailable, origRegistered, origRegister, origUnregister := available, registered, register, unregister
	available = true
	registered = func() (string, error) { return *value, nil }
	register = func(command string) error { *value = command; *writes++; return nil }
	unregister = func() error { *value = ""; return nil }
	t.Cleanup(func() {
		available, registered, register, unregister = origAvailable, origRegistered, origRegister, origUnregister
	})
	return value, writes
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
	available = false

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
