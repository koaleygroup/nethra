package network

import (
	"context"
	"testing"
	"time"
)

func TestLiveSnapshot(t *testing.T) {
	fixed := time.Date(2026, 12, 4, 15, 4, 0, 0, time.FixedZone("EAT", 3*3600))
	src := LiveSource{
		Policy: Policy{Include: []string{"auto"}, Exclude: []string{"lo"}, MaxSubnetSize: 1024},
		Host:   "testhost",
		Now:    func() time.Time { return fixed },
	}
	snap, err := src.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.Host != "testhost" {
		t.Fatalf("host = %s", snap.Host)
	}
	if !snap.TakenAt.Equal(fixed.UTC()) {
		t.Fatalf("taken_at = %s", snap.TakenAt)
	}
	foundLoopback := false
	for _, item := range snap.Ignored {
		if item.Reason == "loopback" {
			foundLoopback = true
		}
		if item.Name == "lo" && item.Reason != "loopback" && item.Reason != "excluded" && item.Reason != "down" {
			t.Fatalf("lo ignored as %s", item.Reason)
		}
	}
	if !foundLoopback {
		t.Fatal("expected a loopback interface to be ignored")
	}
	for _, iface := range snap.Interfaces {
		if iface.Name == "lo" {
			t.Fatal("lo was selected")
		}
	}
}

func TestLiveSnapshotHonorsCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (LiveSource{}).Snapshot(ctx)
	if err == nil {
		t.Fatal("expected cancellation")
	}
}
