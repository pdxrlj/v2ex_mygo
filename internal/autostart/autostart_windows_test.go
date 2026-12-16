//go:build windows

package autostart

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// TestSetAndEnabled exercises the startup entry against a scratch registry
// key, so the test never touches the user's real startup entries.
func TestSetAndEnabled(t *testing.T) {
	const testPath = `Software\v2ex_mygo_autostart_test`
	original := runKeyPath
	runKeyPath = testPath
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, testPath)
		runKeyPath = original
	})
	_ = registry.DeleteKey(registry.CURRENT_USER, testPath)

	if enabled, err := Enabled(); err != nil || enabled {
		t.Fatalf("Enabled before Set = %v, %v; want false, nil", enabled, err)
	}

	if err := Set(true); err != nil {
		t.Fatalf("Set(true): %v", err)
	}
	enabled, err := Enabled()
	if err != nil || !enabled {
		t.Fatalf("Enabled after Set(true) = %v, %v; want true, nil", enabled, err)
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, testPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open test key: %v", err)
	}
	defer key.Close()
	value, _, err := key.GetStringValue(valueName)
	if err != nil {
		t.Fatalf("read startup command: %v", err)
	}
	if !strings.HasPrefix(value, `"`) || !strings.HasSuffix(value, `"`) || len(value) <= 2 {
		t.Fatalf("startup command %q should quote the executable path", value)
	}

	if err := Set(false); err != nil {
		t.Fatalf("Set(false): %v", err)
	}
	enabled, err = Enabled()
	if err != nil || enabled {
		t.Fatalf("Enabled after Set(false) = %v, %v; want false, nil", enabled, err)
	}

	// Turning it off when it is already absent is harmless.
	if err := Set(false); err != nil {
		t.Fatalf("second Set(false): %v", err)
	}
}
