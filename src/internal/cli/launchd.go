package cli

import (
	"AutoAnimeDownloader/src/internal/autostart"
	"AutoAnimeDownloader/src/internal/launchd"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// launchd itself kills the daemon after the plist's ExitTimeOut (60s); this waits a little longer.
const launchdStopTimeout = 65 * time.Second

// isLaunchdAvailable checks if the macOS user agent is installed
func isLaunchdAvailable() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	_, err := os.Stat(launchd.PlistPath())
	return err == nil
}

// launchdState reports whether launchd knows the agent and whether its process is alive. An agent
// stays loaded after the daemon quits from the menu bar.
func launchdState() (loaded, running bool) {
	if runtime.GOOS != "darwin" {
		return false, false
	}
	output, err := exec.Command("launchctl", "print", launchd.Target()).Output()
	if err != nil {
		return false, false
	}
	return true, launchdPrintShowsProcess(string(output))
}

// launchdPrintShowsProcess looks for the job's own "pid = N" line, which only a live process has.
func launchdPrintShowsProcess(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "pid = ") {
			return true
		}
	}
	return false
}

// stopsWithLaunchd decides whether Stop goes through launchd. A loaded agent without a process may be
// crash-looping, between two attempts: only unloading it stops the next one. Unless a daemon started
// by hand is alive next to an idle agent, which is then the one to stop.
func stopsWithLaunchd(loaded, running bool, aliveByPID func() bool) bool {
	return running || (loaded && !aliveByPID())
}

func isRunningWithLaunchd() bool {
	_, running := launchdState()
	return running
}

func startWithLaunchd() error {
	args := []string{"bootstrap", launchd.Domain(), launchd.PlistPath()}
	if loaded, _ := launchdState(); loaded {
		args = []string{"kickstart", launchd.Target()}
	}
	err := withAgentEnabled(autostart.Enabled, autostart.SetEnabled, func() error {
		if output, err := exec.Command("launchctl", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("failed to start daemon with launchctl: %w: %s", err, strings.TrimSpace(string(output)))
		}
		return nil
	})
	if err != nil {
		return err
	}

	// A daemon that dies on startup is still alive right after launchctl returns.
	time.Sleep(1 * time.Second)
	if !isRunningWithLaunchd() {
		return fmt.Errorf("daemon agent failed to start")
	}
	return nil
}

// withAgentEnabled runs start with the agent enabled: launchd refuses to load a disabled one, which is
// how start at login is turned off (decisions/146). It is disabled again right after, and Ctrl+C
// can't skip that, or start at login would silently come back on.
func withAgentEnabled(enabled func() (bool, error), set func(on bool) error, start func() error) error {
	if on, err := enabled(); err != nil || on {
		return start()
	}

	interrupted := make(chan os.Signal, 1)
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(interrupted)

	err := set(true)
	if err == nil {
		err = start()
	}
	err = errors.Join(err, set(false))
	select {
	case <-interrupted:
		return errors.Join(err, errors.New("interrupted"))
	default:
		return err
	}
}

// stopWithLaunchd unloads the agent instead of killing the process, which launchd could restart. With
// start at login on, it comes back at the next login, like an enabled systemd unit.
func stopWithLaunchd() error {
	output, err := exec.Command("launchctl", "bootout", launchd.Target()).CombinedOutput()

	// bootout can return, even with an error, while the daemon is still shutting down.
	for deadline := time.Now().Add(launchdStopTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if loaded, _ := launchdState(); !loaded {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("failed to stop daemon with launchctl: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return fmt.Errorf("daemon agent is still running")
}
