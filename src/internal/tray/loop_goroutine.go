//go:build cgo && !notray && !darwin

package tray

import (
	"runtime"

	"fyne.io/systray"
)

func (tm *TrayManager) runLoop() {
	go func() {
		// Windows delivers window messages only to the thread that created the window, and systray
		// creates it and reads them in this goroutine.
		runtime.LockOSThread()
		systray.Run(tm.onReady, tm.onExit)
	}()
}
