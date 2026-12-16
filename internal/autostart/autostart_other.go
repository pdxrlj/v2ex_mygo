//go:build !windows

package autostart

import "errors"

// ErrUnsupported is returned on platforms where the app has no startup
// registration mechanism.
var ErrUnsupported = errors.New("当前系统不支持开机启动")

// Enabled reports whether the app is registered to start automatically.
// Only Windows is supported, so it is always false elsewhere.
func Enabled() (bool, error) {
	return false, nil
}

// Set turns the startup entry on or off. Only Windows is supported.
func Set(enabled bool) error {
	return ErrUnsupported
}
