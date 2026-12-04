package discovery

import (
	"bufio"
	"context"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// NeighborWorker publishes entries from the kernel neighbor table.
type NeighborWorker struct {
	Read      func() (string, error)
	Interval  time.Duration
	Subscribe func(context.Context, Publisher)
}

// NewNeighborWorker polls the kernel table and, on Linux, subscribes to updates.
func NewNeighborWorker(interval time.Duration) NeighborWorker {
	worker := NeighborWorker{
		Read:     ReadProcNetARP,
		Interval: interval,
	}
	if subscribeNeighbors != nil {
		worker.Subscribe = subscribeNeighbors
	}
	return worker
}

// Name identifies the worker in logs.
func (w NeighborWorker) Name() string { return "neighbor" }

// Run publishes the current table, then repeats on Interval.
// Subscribe, when set, also receives kernel updates.
func (w NeighborWorker) Run(ctx context.Context, pub Publisher) error {
	if pub == nil {
		return nil
	}
	read := w.Read
	if read == nil {
		read = ReadProcNetARP
	}
	if w.Subscribe != nil {
		go w.Subscribe(ctx, pub)
	}
	publish := func() error {
		text, err := read()
		if err != nil {
			return err
		}
		for _, obs := range ParseARPTable(text, time.Now().UTC()) {
			pub.Publish(obs)
		}
		return nil
	}
	if err := publish(); err != nil && ctx.Err() == nil && !os.IsNotExist(err) {
		return err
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
			if err := publish(); err != nil && ctx.Err() == nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
}

// ReadProcNetARP reads the Linux IPv4 neighbor table.
func ReadProcNetARP() (string, error) {
	raw, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// ParseARPTable reads /proc/net/arp text. Incomplete rows are skipped.
func ParseARPTable(text string, seenAt time.Time) []Observation {
	if seenAt.IsZero() {
		seenAt = time.Now().UTC()
	}
	var out []Observation
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 6 || fields[0] == "IP" {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil || ip.To4() == nil {
			continue
		}
		flags, err := strconv.ParseUint(strings.TrimPrefix(fields[2], "0x"), 16, 32)
		if err != nil || flags&0x2 == 0 {
			continue
		}
		mac, err := net.ParseMAC(fields[3])
		if err != nil || len(mac) != 6 || isZeroMAC(mac) {
			continue
		}
		out = append(out, Observation{
			Interface: fields[5],
			IP:        ip.To4(),
			MAC:       mac,
			Source:    SourceNeighbor,
			SeenAt:    seenAt,
		})
	}
	return out
}

func isZeroMAC(mac net.HardwareAddr) bool {
	for _, b := range mac {
		if b != 0 {
			return false
		}
	}
	return true
}

// subscribeNeighbors is set by the Linux build. It is nil elsewhere.
var subscribeNeighbors func(context.Context, Publisher)
