package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const systemDatabase = "/var/lib/nethra/nethra.db"

// Resolve picks an explicit path, otherwise /var/lib/nethra/nethra.db when
// that directory is writable, otherwise a per-user data directory.
func Resolve(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", fmt.Errorf("create database directory: %w", err)
		}
		return path, nil
	}
	if err := os.MkdirAll(filepath.Dir(systemDatabase), 0o755); err == nil && writable(filepath.Dir(systemDatabase)) {
		return systemDatabase, nil
	}
	dir := dataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create database directory: %w", err)
	}
	return filepath.Join(dir, "nethra.db"), nil
}

func dataDir() string {
	if dir := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); dir != "" {
		return filepath.Join(dir, "nethra")
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(os.TempDir(), fmt.Sprintf("nethra-%d", os.Getuid()))
	}
	return filepath.Join(home, ".local", "share", "nethra")
}

func writable(dir string) bool {
	file, err := os.CreateTemp(dir, ".nethra-write-*")
	if err != nil {
		return false
	}
	name := file.Name()
	file.Close()
	return os.Remove(name) == nil
}
