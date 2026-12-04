// Package agent runs continuous interface discovery.
//
// Optional services (HTTP, the local control socket, the hub client) are
// started after the first snapshot. They do not own the watch loop.
// A service error is logged and discovery keeps going.
package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/metrics"
	"github.com/koaleygroup/nethra/internal/network"
)

// Service is an optional side process such as HTTP or the hub client.
type Service struct {
	Name string
	Run  func(context.Context) error
}

// Engine watches the network on a fixed interval.
type Engine struct {
	Log        *slog.Logger
	Source     network.Source
	Interval   time.Duration
	Services   []Service
	Discovery  *discovery.Runner
	Events     *events.Bus
	Counters   *metrics.Counters
	OnSnapshot func(network.Snapshot)

	refreshOnce sync.Once
	refresh     chan struct{}
}

// Once takes a single snapshot.
func (e *Engine) Once(ctx context.Context) (network.Snapshot, error) {
	if e.Source == nil {
		return network.Snapshot{}, errors.New("network source is missing")
	}
	snap, err := e.Source.Snapshot(ctx)
	if err != nil {
		return snap, err
	}
	if e.OnSnapshot != nil {
		e.OnSnapshot(snap)
	}
	return snap, nil
}

// Watch records snapshots until ctx is cancelled. The first snapshot failure
// stops the engine. Later failures are logged and the loop continues.
// Cancellation returns a nil error so a signal can stop the process cleanly.
func (e *Engine) Watch(ctx context.Context) error {
	if e.Source == nil {
		return errors.New("network source is missing")
	}
	if e.Interval <= 0 {
		return errors.New("interface refresh interval must be positive")
	}
	var previous string
	seen := false
	observe := func() error {
		started := time.Now()
		snap, err := e.Source.Snapshot(ctx)
		if err != nil {
			return err
		}
		if e.Counters != nil {
			e.Counters.Cycle(time.Since(started))
		}
		fp := snap.Fingerprint()
		if !seen || fp != previous {
			LogSnapshot(e.logger(), snap)
			previous = fp
			seen = true
		} else {
			e.logger().Debug("network snapshot unchanged", "interfaces", len(snap.Interfaces))
		}
		if e.OnSnapshot != nil {
			e.OnSnapshot(snap)
		}
		return nil
	}
	if err := observe(); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	if e.Discovery != nil {
		e.Discovery.Start(ctx)
	}
	e.startServices(ctx)
	ticker := time.NewTicker(e.Interval)
	defer ticker.Stop()
	refresh := e.refreshCh()
	for {
		select {
		case <-ctx.Done():
			e.logger().Info("stopping")
			return nil
		case <-refresh:
			if err := observe(); err != nil && ctx.Err() == nil {
				e.logger().Error("network snapshot failed", "err", err)
			}
		case <-ticker.C:
			if err := observe(); err != nil {
				if ctx.Err() != nil {
					e.logger().Info("stopping")
					return nil
				}
				e.logger().Error("network snapshot failed", "err", err)
			}
		}
	}
}

// LogSnapshot writes the current scannable networks.
func LogSnapshot(log *slog.Logger, snap network.Snapshot) {
	if log == nil {
		return
	}
	for _, warning := range snap.Warnings {
		log.Warn(warning)
	}
	log.Info("network snapshot",
		"interfaces", len(snap.Interfaces),
		"scannable_subnets", len(snap.ScannableSubnets()),
		"ignored", len(snap.Ignored),
	)
	for _, line := range snap.ScannableSubnets() {
		log.Info("scannable subnet", "subnet", line)
	}
}

func (e *Engine) startServices(ctx context.Context) {
	log := e.logger()
	for _, svc := range e.Services {
		go func(svc Service) {
			if svc.Run == nil {
				return
			}
			err := svc.Run(ctx)
			if err != nil && ctx.Err() == nil {
				log.Error("service stopped", "service", svc.Name, "err", err)
			}
		}(svc)
	}
}

// Refresh asks the watch loop for one snapshot. It does not block discovery.
func (e *Engine) Refresh() {
	if e == nil {
		return
	}
	ch := e.refreshCh()
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (e *Engine) refreshCh() chan struct{} {
	e.refreshOnce.Do(func() { e.refresh = make(chan struct{}, 1) })
	return e.refresh
}

func (e *Engine) logger() *slog.Logger {
	if e.Log != nil {
		return e.Log
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
