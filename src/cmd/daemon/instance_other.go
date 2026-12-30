//go:build !windows

package main

// alreadyRunning is always false: the service manager runs a single daemon, and one started by hand
// next to it fails on the port in a terminal, where the error shows.
func alreadyRunning() bool { return false }
