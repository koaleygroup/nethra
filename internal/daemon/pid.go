// Package daemon tracks the nethra serve process pid file.
package daemon

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrRunning is returned when a live pid already owns the pid file.
var ErrRunning = errors.New("nethra serve is already running")

// ErrNotRunning is returned when stop is asked and no live pid exists.
var ErrNotRunning = errors.New("nethra serve is not running")

// Acquire creates the pid file for this process. The returned function
// removes the file when it still contains this process id.
func Acquire(path string) (func(), error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("pid file path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create pid directory: %w", err)
	}
	if err := clearStale(path); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, pidOpenFlags(), 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			if pid, ok, readErr := readPID(path); readErr == nil && ok && processAlive(pid) {
				return nil, fmt.Errorf("%w (pid %d)", ErrRunning, pid)
			}
		}
		return nil, fmt.Errorf("create pid file: %w", err)
	}
	if _, err := fmt.Fprintf(file, "%d\n", os.Getpid()); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("write pid file: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("write pid file: %w", err)
	}
	return func() { release(path) }, nil
}

// SignalStop sends SIGTERM to the recorded process.
func SignalStop(path string) (int, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return 0, errors.New("pid file path is empty")
	}
	pid, ok, err := readPID(path)
	if err != nil {
		return 0, err
	}
	if !ok || !processAlive(pid) {
		if ok {
			_ = os.Remove(path)
		}
		return 0, ErrNotRunning
	}
	if err := signalTerm(pid); err != nil {
		return 0, fmt.Errorf("signal nethra serve: %w", err)
	}
	return pid, nil
}

// Status reports whether the recorded process is alive.
// A stale pid file is removed.
func Status(path string) (int, bool, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return 0, false, errors.New("pid file path is empty")
	}
	pid, ok, err := readPID(path)
	if err != nil {
		return 0, false, err
	}
	if !ok {
		return 0, false, nil
	}
	if !processAlive(pid) {
		_ = os.Remove(path)
		return 0, false, nil
	}
	return pid, true, nil
}

func clearStale(path string) error {
	pid, ok, err := readPID(path)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if processAlive(pid) {
		return fmt.Errorf("%w (pid %d)", ErrRunning, pid)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale pid file: %w", err)
	}
	return nil
}

func release(path string) {
	pid, ok, err := readPID(path)
	if err != nil || !ok || pid != os.Getpid() {
		return
	}
	_ = os.Remove(path)
}

func readPID(path string) (int, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("read pid file: %w", err)
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return 0, false, errors.New("pid file is empty")
	}
	pid, err := strconv.Atoi(text)
	if err != nil || pid <= 0 {
		return 0, false, fmt.Errorf("pid file contains %q", text)
	}
	return pid, true, nil
}
