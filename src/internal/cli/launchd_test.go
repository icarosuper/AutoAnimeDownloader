package cli

import (
	"AutoAnimeDownloader/src/internal/launchd"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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

func TestWithAgentEnabledKeepsStartAtLoginOff(t *testing.T) {
	interrupt := func() error {
		self, err := os.FindProcess(os.Getpid())
		if err != nil {
			return err
		}
		if err := self.Signal(os.Interrupt); err != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
		return nil
	}
	for name, start := range map[string]func() error{
		"started":     func() error { return nil },
		"failed":      func() error { return errors.New("bootstrap failed") },
		"interrupted": interrupt,
	} {
		t.Run(name, func(t *testing.T) {
			if name == "interrupted" && runtime.GOOS == "windows" {
				t.Skip("a process can't send itself an interrupt on Windows")
			}
			on, during := false, false
			err := withAgentEnabled(
				func() (bool, error) { return on, nil },
				func(v bool) error { on = v; return nil },
				func() error { during = on; return start() },
			)
			if !during || on {
				t.Errorf("enabled while starting=%v, after=%v; want true, false", during, on)
			}
			if (err != nil) != (name != "started") {
				t.Errorf("err=%v", err)
			}
		})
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
