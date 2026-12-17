//go:build !windows

package main

// hideOwnConsole has nothing to hide outside Windows, where no console window
// is created for the app's startup entry.
func hideOwnConsole() {}
