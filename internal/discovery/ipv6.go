package discovery

import (
	"context"
	"log/slog"
	"net"
	"strings"
	"time"
)

// NDPWorker publishes IPv6 neighbors. It does not sweep addresses.
type NDPWorker struct {
	Read      func() (string, error)
	Interval  time.Duration
	Subscribe func(context.Context, Publisher)
}

// NewNDPWorker polls the IPv6 neighbor table and, on Linux, subscribes to updates.
func NewNDPWorker(interval time.Duration) NDPWorker {
	worker := NDPWorker{Read: readIPv6Neighbors, Interval: interval}
	if subscribeIPv6Neighbors != nil {
		worker.Subscribe = subscribeIPv6Neighbors
	}
	return worker
}

// Name identifies the worker in logs.
func (w NDPWorker) Name() string { return "ipv6-ndp" }

// Run publishes neighbors until ctx is cancelled. A read error is logged
// and retried so IPv4 discovery keeps running.
func (w NDPWorker) Run(ctx context.Context, pub Publisher) error {
	if pub == nil {
		return nil
	}
	read := w.Read
	if read == nil {
		read = readIPv6Neighbors
	}
	if read == nil {
		return nil
	}
	if w.Subscribe != nil {
		go w.Subscribe(ctx, pub)
	}
	publish := func() error {
		text, err := read()
		if err != nil {
			return err
		}
		for _, obs := range ParseIPv6Neighbors(text, time.Now().UTC()) {
			pub.Publish(obs)
		}
		return nil
	}
	if err := publish(); err != nil && ctx.Err() == nil {
		slog.Warn("ipv6 neighbors", "err", err)
	}
	interval := w.Interval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := publish(); err != nil && ctx.Err() == nil {
				slog.Warn("ipv6 neighbors", "err", err)
			}
		}
	}
}

// ParseIPv6Neighbors reads `ip -6 neigh` text. Rows without a MAC, and
// incomplete or failed rows, are skipped.
func ParseIPv6Neighbors(text string, seenAt time.Time) []Observation {
	if seenAt.IsZero() {
		seenAt = time.Now().UTC()
	}
	var out []Observation
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil || ip.To4() != nil {
			continue
		}
		state := strings.ToUpper(fields[len(fields)-1])
		if state == "FAILED" || state == "INCOMPLETE" || state == "NONE" {
			continue
		}
		iface := ""
		var mac net.HardwareAddr
		for i := 0; i < len(fields)-1; i++ {
			switch fields[i] {
			case "dev":
				iface = fields[i+1]
			case "lladdr":
				parsed, err := net.ParseMAC(fields[i+1])
				if err == nil {
					mac = parsed
				}
			}
		}
		if len(mac) != 6 || isZeroMAC(mac) {
			continue
		}
		out = append(out, Observation{
			Interface: iface,
			IP:        ip,
			MAC:       mac,
			Source:    SourceNDP,
			SeenAt:    seenAt,
		})
	}
	return out
}

// readIPv6Neighbors is set on Linux. It is nil elsewhere.
var readIPv6Neighbors func() (string, error)

// subscribeIPv6Neighbors is set on Linux. It is nil elsewhere.
var subscribeIPv6Neighbors func(context.Context, Publisher)
