package discovery

import (
	"context"
	"net"
	"time"

	"github.com/koaleygroup/nethra/internal/network"
)

// SelfWorker publishes the addresses configured on selected interfaces.
// It is the host's own view of the LAN and does not probe other devices.
type SelfWorker struct {
	Source   network.Source
	Interval time.Duration
}

// Name identifies the worker in logs.
func (w SelfWorker) Name() string { return "local" }

// Run publishes once, then again on each interval, until ctx is cancelled.
func (w SelfWorker) Run(ctx context.Context, pub Publisher) error {
	if w.Source == nil || pub == nil {
		return nil
	}
	publish := func() error {
		snap, err := w.Source.Snapshot(ctx)
		if err != nil {
			return err
		}
		for _, obs := range FromSnapshot(snap) {
			pub.Publish(obs)
		}
		return nil
	}
	if err := publish(); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	interval := w.Interval
	if interval <= 0 {
		<-ctx.Done()
		return nil
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := publish(); err != nil && ctx.Err() == nil {
				return err
			}
		}
	}
}

// FromSnapshot turns a network snapshot into local observations.
func FromSnapshot(snap network.Snapshot) []Observation {
	seenAt := snap.TakenAt
	if seenAt.IsZero() {
		seenAt = time.Now().UTC()
	}
	var out []Observation
	for _, iface := range snap.Interfaces {
		mac, _ := net.ParseMAC(iface.MAC)
		for _, addr := range iface.Addresses {
			ip := net.ParseIP(addr.IP)
			if ip == nil {
				continue
			}
			out = append(out, Observation{
				Interface: iface.Name,
				IP:        ip,
				MAC:       mac,
				Source:    SourceLocal,
				SeenAt:    seenAt,
			})
		}
	}
	return out
}
