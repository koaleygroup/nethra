package daemon

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestAcquireRejectsLivePidAndReplacesStalePid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nethrad.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(path); !errors.Is(err, ErrRunning) {
		t.Fatalf("expected ErrRunning, got %v", err)
	}

	stale := filepath.Join(dir, "stale.pid")
	if err := os.WriteFile(stale, []byte(strconv.Itoa(deadPID(t))+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	release, err := Acquire(stale)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pid file remains: %v", err)
	}
}

func TestAcquireSecondCallWhileHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nethrad.pid")
	release, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := Acquire(path); !errors.Is(err, ErrRunning) {
		t.Fatalf("expected ErrRunning, got %v", err)
	}
}

func TestSignalStopDeadPid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nethrad.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(deadPID(t))+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SignalStop(path); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale pid file remains: %v", err)
	}
}

func TestSignalStopChild(t *testing.T) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	wait := func() { once.Do(func() { _, _ = cmd.Process.Wait() }) }
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		wait()
	})
	path := filepath.Join(t.TempDir(), "nethrad.pid")
	body := strconv.Itoa(cmd.Process.Pid) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pid, running, err := Status(path)
	if err != nil {
		t.Fatal(err)
	}
	if !running || pid != cmd.Process.Pid {
		t.Fatalf("status pid=%d running=%v", pid, running)
	}
	got, err := SignalStop(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != cmd.Process.Pid {
		t.Fatalf("signaled pid %d", got)
	}
	wait()
}

func TestStatusMissingFile(t *testing.T) {
	pid, running, err := Status(filepath.Join(t.TempDir(), "missing.pid"))
	if err != nil {
		t.Fatal(err)
	}
	if running || pid != 0 {
		t.Fatalf("pid=%d running=%v", pid, running)
	}
}

func deadPID(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile("/proc/sys/kernel/pid_max")
	if err != nil {
		t.Fatal(err)
	}
	max, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	return max + 1
}
