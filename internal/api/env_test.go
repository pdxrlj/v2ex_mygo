package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindEnvFileUp(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, ok := findEnvFileUp(nested); ok {
		t.Fatal("found a .env in a tree without one")
	}

	want := filepath.Join(root, ".env")
	if err := os.WriteFile(want, []byte("V2EX_TOKEN=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := findEnvFileUp(nested)
	if !ok || got != want {
		t.Fatalf("findEnvFileUp(%q) = %q, %v; want %q, true", nested, got, ok, want)
	}
}
