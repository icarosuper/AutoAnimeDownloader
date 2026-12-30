//go:build cgo && !notray && !darwin

package tray

import "fyne.io/systray"

func (tm *TrayManager) runLoop() {
	go systray.Run(tm.onReady, tm.onExit)
}
