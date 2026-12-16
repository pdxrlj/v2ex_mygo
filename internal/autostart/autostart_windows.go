//go:build windows

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// runKeyPath is where Windows keeps the commands it starts at sign-in for
// the current user. It is a variable so tests can point at a scratch key
// instead of touching the real startup entries.
var runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// valueName is the entry the app writes under the Run key.
const valueName = "V2EX"

// Enabled reports whether the current user's startup entries contain this
// app.
func Enabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("读取开机启动项失败: %w", err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(valueName)
	if err == registry.ErrNotExist {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("读取开机启动项失败: %w", err)
	}
	return strings.TrimSpace(value) != "", nil
}

// Set turns the startup entry on or off for the current user. Turning it on
// points the entry at the executable that is running now, so the path stays
// right after an update or a move; turning it off removes the entry and is
// harmless when it is already absent.
func Set(enabled bool) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath,
		registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开开机启动项失败: %w", err)
	}
	defer key.Close()

	if !enabled {
		if err := key.DeleteValue(valueName); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("关闭开机启动失败: %w", err)
		}
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位程序路径失败: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if err := key.SetStringValue(valueName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("写入开机启动项失败: %w", err)
	}
	return nil
}
