//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

const attachParentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS, (DWORD)-1

// attachParentConsole gives the logs back to a terminal. The release binary is built with
// -H=windowsgui so that no console opens at login, which also leaves it with no stdout or stderr
// when started from a terminal. Started from Explorer or the Run key there is no parent console,
// and this does nothing. Nor does it when stderr is already redirected to a file or a pipe.
func attachParentConsole() {
	if h, err := windows.GetStdHandle(windows.STD_ERROR_HANDLE); err == nil && h != 0 && h != windows.InvalidHandle {
		return
	}
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	if r, _, _ := proc.Call(attachParentProcess); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}
