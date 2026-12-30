package diagnostics

import "golang.org/x/sys/unix"

func macOSVersion() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		return "unknown"
	}
	return version
}
