package discovery

import (
	"context"
	"io"
	"net"
	"os/exec"
	"time"
)

// Pinger reports whether an address answers. A failure is not an observation.
type Pinger interface {
	Ping(ctx context.Context, ip net.IP) error
}

// ICMPWorker probes addresses already present in Catalog. Successful probes
// are published. Failures are ignored so they cannot mark a device offline.
type ICMPWorker struct {
	Catalog  *Catalog
	Interval time.Duration
	Ping     Pinger
	Parallel int
}

// Name identifies the worker in logs.
func (w ICMPWorker) Name() string { return "icmp" }

// Run probes until ctx is cancelled.
func (w ICMPWorker) Run(ctx context.Context, pub Publisher) error {
	if w.Catalog == nil || pub == nil {
		return nil
	}
	ping := w.Ping
	if ping == nil {
		ping = commandPinger{}
	}
	parallel := w.Parallel
	if parallel < 1 {
		parallel = 8
	}
	probe := func() {
		targets := w.Catalog.Targets()
		if len(targets) == 0 {
			return
		}
		sem := make(chan struct{}, parallel)
		done := make(chan struct{}, len(targets))
		for _, target := range targets {
			if ctx.Err() != nil {
				return
			}
			sem <- struct{}{}
			go func(target Observation) {
				defer func() { <-sem; done <- struct{}{} }()
				if target.IP == nil || target.IP.To4() == nil {
					return
				}
				if err := ping.Ping(ctx, target.IP); err != nil {
					return
				}
				target.Source = SourceICMP
				target.SeenAt = time.Now().UTC()
				pub.Publish(target)
			}(target)
		}
		for range targets {
			<-done
		}
	}
	probe()
	interval := w.Interval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			probe()
		}
	}
}

type commandPinger struct{}

func (commandPinger) Ping(ctx context.Context, ip net.IP) error {
	if ip == nil || ip.To4() == nil {
		return exec.ErrNotFound
	}
	cmd := exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", "-n", ip.String())
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run()
}
