//go:build unix

package daemon

import (
	"errors"
	"os"
	"syscall"
)

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func signalTerm(pid int) error {
	return syscall.Kill(pid, syscall.SIGTERM)
}

func pidOpenFlags() int {
	return os.O_CREATE | os.O_EXCL | os.O_WRONLY | syscall.O_NOFOLLOW
}
