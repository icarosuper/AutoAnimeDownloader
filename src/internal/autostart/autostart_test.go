package autostart

import "testing"

func fakeRunKey(t *testing.T) *bool {
	t.Helper()
	registered := false
	origRegister, origUnregister := register, unregister
	register = func() error { registered = true; return nil }
	unregister = func() error { registered = false; return nil }
	t.Cleanup(func() { register, unregister = origRegister, origUnregister })
	return &registered
}

func TestRefreshRegistersOnAFreshDataDir(t *testing.T) {
	registered := fakeRunKey(t)
	dir := t.TempDir()

	if err := Refresh(dir); err != nil {
		t.Fatal(err)
	}

	if !*registered || !Enabled(dir) {
		t.Errorf("registered=%v enabled=%v, want both true on a data dir with no marker", *registered, Enabled(dir))
	}
}

func TestTurningItOffSurvivesTheNextBoot(t *testing.T) {
	registered := fakeRunKey(t)
	dir := t.TempDir()

	if err := SetEnabled(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := Refresh(dir); err != nil {
		t.Fatal(err)
	}

	if *registered || Enabled(dir) {
		t.Errorf("registered=%v enabled=%v, want both false after the user turned it off", *registered, Enabled(dir))
	}
}

func TestTurningItBackOnRegistersAndClearsTheMarker(t *testing.T) {
	registered := fakeRunKey(t)
	dir := t.TempDir()

	if err := SetEnabled(dir, false); err != nil {
		t.Fatal(err)
	}
	if err := SetEnabled(dir, true); err != nil {
		t.Fatal(err)
	}

	if !*registered || !Enabled(dir) {
		t.Errorf("registered=%v enabled=%v, want both true after turning it back on", *registered, Enabled(dir))
	}
}
