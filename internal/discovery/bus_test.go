package discovery

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/network"
)

func TestBusDropsNewestWhenFull(t *testing.T) {
	bus := NewBus(2)
	first := Observation{Source: SourceLocal, IP: net.ParseIP("192.168.1.1")}
	second := Observation{Source: SourceLocal, IP: net.ParseIP("192.168.1.2")}
	third := Observation{Source: SourceLocal, IP: net.ParseIP("192.168.1.3")}
	if !bus.Publish(first) || !bus.Publish(second) {
		t.Fatal("expected the buffer to accept two observations")
	}
	if bus.Publish(third) {
		t.Fatal("expected the newest observation to be dropped")
	}
	if bus.Dropped() != 1 || bus.Published() != 2 {
		t.Fatalf("published=%d dropped=%d", bus.Published(), bus.Dropped())
	}
	got := <-bus.C()
	if got.IP.String() != "192.168.1.1" {
		t.Fatalf("queued %s", got.IP)
	}
}

func TestFromSnapshot(t *testing.T) {
	snap := network.Snapshot{
		TakenAt: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
		Interfaces: []network.Interface{{
			Name: "eth0",
			MAC:  "aa:bb:cc:dd:ee:ff",
			Addresses: []network.Address{
				{IP: "192.168.1.25", Family: "ipv4"},
				{IP: "not-an-ip", Family: "ipv4"},
			},
		}},
	}
	got := FromSnapshot(snap)
	if len(got) != 1 {
		t.Fatalf("observations = %+v", got)
	}
	if got[0].Source != SourceLocal || got[0].Interface != "eth0" || got[0].IP.String() != "192.168.1.25" {
		t.Fatalf("observation = %+v", got[0])
	}
	if got[0].MAC.String() != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("mac = %s", got[0].MAC)
	}
}

type scriptSource struct {
	snap network.Snapshot
}

func (s scriptSource) Snapshot(context.Context) (network.Snapshot, error) {
	return s.snap, nil
}

func TestSelfWorkerPublishes(t *testing.T) {
	bus := NewBus(8)
	worker := SelfWorker{
		Source: scriptSource{snap: network.Snapshot{Interfaces: []network.Interface{{
			Name: "eth0", MAC: "aa:bb:cc:dd:ee:ff",
			Addresses: []network.Address{{IP: "10.0.0.8"}},
		}}}},
		Interval: time.Hour,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, bus) }()
	select {
	case obs := <-bus.C():
		if obs.IP.String() != "10.0.0.8" || obs.Source != SourceLocal {
			t.Fatalf("observation = %+v", obs)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not publish")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop")
	}
}

func TestRunnerDeliversToHandle(t *testing.T) {
	bus := NewBus(4)
	got := make(chan Observation, 1)
	runner := &Runner{
		Bus: bus,
		Workers: []Worker{workerFunc(func(ctx context.Context, pub Publisher) error {
			pub.Publish(Observation{Source: SourceARP, IP: net.ParseIP("192.168.1.9")})
			<-ctx.Done()
			return nil
		})},
		Handle: func(obs Observation) { got <- obs },
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner.Start(ctx)
	select {
	case obs := <-got:
		if obs.Source != SourceARP || obs.IP.String() != "192.168.1.9" {
			t.Fatalf("observation = %+v", obs)
		}
	case <-time.After(time.Second):
		t.Fatal("runner did not deliver")
	}
}

type workerFunc func(context.Context, Publisher) error

func (f workerFunc) Name() string { return "test" }
func (f workerFunc) Run(ctx context.Context, pub Publisher) error {
	return f(ctx, pub)
}
