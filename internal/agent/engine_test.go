package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/network"
)

type scriptSource struct {
	fn func(context.Context) (network.Snapshot, error)
}

func (s scriptSource) Snapshot(ctx context.Context) (network.Snapshot, error) {
	return s.fn(ctx)
}

func TestWatchLogsFirstEmptySnapshot(t *testing.T) {
	started := make(chan struct{})
	var buf bytes.Buffer
	eng := &Engine{
		Log:      slog.New(slog.NewTextHandler(&buf, nil)),
		Interval: time.Hour,
		Source: scriptSource{fn: func(context.Context) (network.Snapshot, error) {
			select {
			case <-started:
			default:
				close(started)
			}
			return network.Snapshot{}, nil
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- eng.Watch(ctx) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("snapshot did not run")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("watch did not return")
	}
	if !strings.Contains(buf.String(), "network snapshot") {
		t.Fatalf("log = %s", buf.String())
	}
}

func TestWatchStopsOnCancel(t *testing.T) {
	started := make(chan struct{})
	var calls atomic.Int32
	eng := &Engine{
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: time.Hour,
		Source: scriptSource{fn: func(context.Context) (network.Snapshot, error) {
			if calls.Add(1) == 1 {
				close(started)
			}
			return network.Snapshot{}, nil
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- eng.Watch(ctx) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("watch did not take a snapshot")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("watch did not return")
	}
}

func TestWatchContinuesAfterLaterSnapshotError(t *testing.T) {
	var calls atomic.Int32
	proceed := make(chan struct{})
	eng := &Engine{
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: 5 * time.Millisecond,
		Source: scriptSource{fn: func(context.Context) (network.Snapshot, error) {
			n := calls.Add(1)
			if n == 2 {
				return network.Snapshot{}, errors.New("boom")
			}
			if n == 3 {
				close(proceed)
			}
			return network.Snapshot{Interfaces: []network.Interface{{Name: "eth0"}}}, nil
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- eng.Watch(ctx) }()
	select {
	case <-proceed:
	case <-time.After(time.Second):
		t.Fatal("watch stopped after a snapshot error")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("watch did not return")
	}
}

func TestWatchDoesNotStartServicesWhenFirstSnapshotFails(t *testing.T) {
	var started atomic.Bool
	eng := &Engine{
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: time.Hour,
		Source: scriptSource{fn: func(context.Context) (network.Snapshot, error) {
			return network.Snapshot{}, errors.New("offline")
		}},
		Services: []Service{{
			Name: "http",
			Run: func(context.Context) error {
				started.Store(true)
				return nil
			},
		}},
	}
	err := eng.Watch(context.Background())
	if err == nil {
		t.Fatal("expected the first snapshot error")
	}
	if started.Load() {
		t.Fatal("service started after a failed snapshot")
	}
}

func TestWatchCancelsServices(t *testing.T) {
	entered := make(chan struct{})
	eng := &Engine{
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: time.Hour,
		Source: scriptSource{fn: func(context.Context) (network.Snapshot, error) {
			return network.Snapshot{}, nil
		}},
		Services: []Service{{
			Name: "uplink",
			Run: func(ctx context.Context) error {
				close(entered)
				<-ctx.Done()
				return ctx.Err()
			},
		}},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- eng.Watch(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("service did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("watch did not return")
	}
}
