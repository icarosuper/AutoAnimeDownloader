//go:build !windows

package autostart

func readRunValue() (string, error) { return "", nil }
func writeRunValue(string) error    { return nil }
func deleteRunValue() error         { return nil }
