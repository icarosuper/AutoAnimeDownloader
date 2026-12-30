package cli

import (
	"AutoAnimeDownloader/src/internal/launchd"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaunchdPrintShowsProcess(t *testing.T) {
	running := "gui/501/x = {\n\tactive count = 1\n\tstate = running\n\n\tprogram = /x\n\tpid = 4242\n}\n"
	quit := "gui/501/x = {\n\tactive count = 0\n\tstate = not running\n\n\tprogram = /x\n\tlast exit code = 0\n}\n"
	if !launchdPrintShowsProcess(running) {
		t.Error("a job with a pid is running")
	}
	if launchdPrintShowsProcess(quit) {
		t.Error("a loaded job without a pid is not running")
	}
}

func TestStopsWithLaunchd(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		loaded, running, aliveByPID, want bool
	}{
		{"agent running", true, true, true, true},
		{"agent between two crashes", true, false, false, true},
		{"daemon started by hand next to an idle agent", true, false, true, false},
		{"no agent", false, false, true, false},
	} {
		if got := stopsWithLaunchd(tc.loaded, tc.running, func() bool { return tc.aliveByPID }); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The label is written in the Go code and in the files the zip ships; launchctl needs them equal.
func TestLaunchdLabelMatchesInstaller(t *testing.T) {
	infra := filepath.Join("..", "..", "..", "infra", "macos")
	for _, name := range []string{launchd.Label + ".plist", "Makefile"} {
		data, err := os.ReadFile(filepath.Join(infra, name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), launchd.Label) {
			t.Errorf("%s does not mention %s", name, launchd.Label)
		}
	}
}
