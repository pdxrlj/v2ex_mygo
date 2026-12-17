//go:build windows

package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	user32                    = windows.NewLazySystemDLL("user32.dll")
	procGetConsoleProcessList = kernel32.NewProc("GetConsoleProcessList")
	procGetConsoleWindow      = kernel32.NewProc("GetConsoleWindow")
	procShowWindow            = user32.NewProc("ShowWindow")
)

// swHide is SW_HIDE for ShowWindow.
const swHide = 0

// hideOwnConsole hides the console window when this process is the only one
// attached to it: that is the console Windows creates for a console-subsystem
// executable started on its own, as the startup entry does at sign-in. When
// a terminal launched the app, the shell shares the console and the window
// stays so dev logs remain visible. Production builds are linked as GUI apps
// and never have a console window to begin with.
func hideOwnConsole() {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return
	}
	var pids [8]uint32
	n, _, _ := procGetConsoleProcessList.Call(
		uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n > 1 {
		return
	}
	procShowWindow.Call(hwnd, swHide)
}
