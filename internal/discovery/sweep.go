package discovery

import (
	"context"
	"errors"
)

// newPlatformSweeper is set by the OS-specific file.
var newPlatformSweeper func() ARPSweeper

// NewSweeper returns the host ARP sweeper.
func NewSweeper() ARPSweeper {
	if newPlatformSweeper == nil {
		return unsupportedSweeper{}
	}
	return newPlatformSweeper()
}

type unsupportedSweeper struct{}

func (unsupportedSweeper) Sweep(context.Context, SweepTarget) ([]Observation, error) {
	return nil, errors.New("arp sweep is supported on linux")
}
