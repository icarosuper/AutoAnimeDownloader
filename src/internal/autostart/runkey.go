package autostart

import (
	"fmt"
	"os"
)

// runKey is the Windows entry: a value with the command to run, or none.
type runKey struct {
	read   func() (string, error)
	write  func(command string) error
	delete func() error
}

func (k runKey) installed() bool { return true }

func (k runKey) enabled() (bool, error) {
	command, err := k.read()
	return command != "", err
}

func (k runKey) set(on bool) error {
	if !on {
		return k.delete()
	}
	command, err := startCommand()
	if err != nil {
		return err
	}
	return k.write(command)
}

// refresh keeps an update that ships under a new file name starting at login.
func (k runKey) refresh() error {
	current, err := k.read()
	if err != nil || current == "" {
		return err
	}
	command, err := startCommand()
	if err != nil || command == current {
		return err
	}
	return k.write(command)
}

func startCommand() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to resolve the executable path: %w", err)
	}
	return `"` + exe + `"`, nil
}
