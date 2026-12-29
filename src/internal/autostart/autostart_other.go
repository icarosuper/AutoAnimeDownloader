//go:build !windows

package autostart

// Supported is false: on Linux the package's systemd user unit starts the daemon at login.
const Supported = false

func registerRunValue() error   { return nil }
func unregisterRunValue() error { return nil }
