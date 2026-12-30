//go:build cgo && !notray

// Auto Anime Downloader - Tray Icon Main Loop (macOS)
// Copyright (C) 2024 AutoAnimeDownloader Contributors
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package tray

import (
	"os"
	"runtime"
	"sync"

	"fyne.io/systray"
)

var startRequests = make(chan *TrayManager, 1)

// init runs on the process's main thread; locking here keeps the main goroutine on it.
func init() {
	runtime.LockOSThread()
}

// RunMain runs the daemon and ends the process when it returns. AppKit only accepts UI calls from
// the main thread, so the daemon moves to a goroutine and the tray gets main (decisions/142).
func RunMain(daemon func()) {
	go func() {
		daemon()
		os.Exit(0)
	}()

	tm := <-startRequests
	var once sync.Once
	requestShutdown := func() { once.Do(tm.onExit) }

	systray.Run(tm.onReady, func() {
		// macOS is terminating the app (logout, shutdown) and exits as soon as this returns: hold it
		// until the daemon finishes and ends the process itself.
		requestShutdown()
		select {}
	})

	// systray.Quit only stops the loop on macOS, without calling onExit.
	requestShutdown()
	select {}
}

func (tm *TrayManager) runLoop() {
	startRequests <- tm
}
