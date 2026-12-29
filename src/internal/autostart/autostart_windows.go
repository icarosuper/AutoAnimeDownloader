//go:build windows

package autostart

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const supported = true

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "AutoAnimeDownloader"
)

func registerRunValue() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to resolve the executable path: %w", err)
	}
	// Create, not open: a cleanup tool may have removed the key. An existing one is just opened.
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("failed to open the Run key: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(valueName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("failed to write the Run value: %w", err)
	}
	return nil
}

func unregisterRunValue() error {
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
