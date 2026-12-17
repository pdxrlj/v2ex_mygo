package api

import (
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/joho/godotenv"
)

// loadEnv loads the .env file once per process. Environment variables that
// are already set take precedence over values from the file. A missing file
// is normal — the token can come from the settings panel or the environment
// — so only a file that exists and fails to parse is reported.
var loadEnv = sync.OnceFunc(func() {
	path, ok := findEnvFile()
	if !ok {
		return
	}
	if err := godotenv.Load(path); err != nil {
		log.Printf("load .env: %v", err)
	}
})

// findEnvFile looks for a .env file in the places the app can be started
// from: the executable's directory tree first, because the startup entry
// launches the exe with whatever working directory Windows picks, then the
// working directory tree, so `go run` from a package directory still finds
// the project root's .env, and finally the user's config directory, where
// the database lives and an installed copy can keep one.
func findEnvFile() (string, bool) {
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if path, ok := findEnvFileUp(filepath.Dir(exe)); ok {
			return path, true
		}
	}
	if cwd, err := os.Getwd(); err == nil {
		if path, ok := findEnvFileUp(cwd); ok {
			return path, true
		}
	}
	if configDir, err := os.UserConfigDir(); err == nil {
		path := filepath.Join(configDir, "mygo_demo", ".env")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, true
		}
	}
	return "", false
}

// findEnvFileUp walks up from dir looking for a regular .env file.
func findEnvFileUp(dir string) (string, bool) {
	for {
		path := filepath.Join(dir, ".env")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
