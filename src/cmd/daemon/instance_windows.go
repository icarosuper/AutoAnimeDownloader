//go:build windows

package main

import (
	"AutoAnimeDownloader/src/internal/datadir"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows"
)

// alreadyRunning reports whether another daemon uses this data dir. The app starts at login with no
// window, so opening the .exe while it runs is the normal way to get here. A named mutex, not the
// PID file: Windows drops the mutex with the process, while a crash leaves the file behind
// (decisions/145).
//
// One mutex per data dir, so a scratch daemon can run next to the real one. The handle is never
// closed: it has to live as long as the process.
func alreadyRunning() bool {
	dir, err := datadir.Path()
	if err != nil {
		return false
	}
	hash := sha256.Sum256([]byte(strings.ToLower(dir)))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf(`Local\AutoAnimeDownloader-%x`, hash[:8]))
	if err != nil {
		return false
	}
	_, err = windows.CreateMutex(nil, false, name)
	// Access denied means it exists too, held by a daemon started as administrator.
	return errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
