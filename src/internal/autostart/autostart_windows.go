//go:build windows

package autostart

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const supported = true

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "AutoAnimeDownloader"
)

// readRunValue returns "" when there is no value.
func readRunValue() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("failed to open the Run key: %w", err)
	}
	defer key.Close()
	command, _, err := key.GetStringValue(valueName)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return "", fmt.Errorf("failed to read the Run value: %w", err)
	}
	return command, nil
}

func writeRunValue(command string) error {
	// Create, not open: a cleanup tool may have removed the key. An existing one is just opened.
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("failed to open the Run key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(valueName, command); err != nil {
		return fmt.Errorf("failed to write the Run value: %w", err)
	}
	return nil
}

func deleteRunValue() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to open the Run key: %w", err)
	}
	defer key.Close()
	if err := key.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("failed to delete the Run value: %w", err)
	}
	return nil
}
