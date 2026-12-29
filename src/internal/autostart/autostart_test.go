package autostart

import "testing"

func fakeRunKey(t *testing.T) *bool {
	t.Helper()
	registered := false
	origAvailable, origRegister, origUnregister := available, register, unregister
	available = true
	register = func() error { registered = true; return nil }
	unregister = func() error { registered = false; return nil }
	t.Cleanup(func() { available, register, unregister = origAvailable, origRegister, origUnregister })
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

func TestRefreshRegistersNothingInADevBuild(t *testing.T) {
	registered := fakeRunKey(t)
	available = false

	if err := Refresh(t.TempDir()); err != nil {
		t.Fatal(err)
	}

	if *registered {
		t.Error("a dev build registered its own executable, a temporary one under `go run`")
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
