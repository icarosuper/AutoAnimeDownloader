//go:build !windows

package autostart

// supported is false: on Linux the package's systemd user unit starts the daemon at login.
const supported = false

func readRunValue() (string, error) { return "", nil }
func writeRunValue(string) error    { return nil }
func deleteRunValue() error         { return nil }
