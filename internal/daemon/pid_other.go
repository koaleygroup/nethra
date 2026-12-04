//go:build !unix

package daemon

import (
	"errors"
	"os"
)

func processAlive(int) bool { return false }

func signalTerm(int) error {
	return errors.New("process signals are unsupported on this platform")
}

func pidOpenFlags() int {
	return os.O_CREATE | os.O_EXCL | os.O_WRONLY
}
