package control

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/presence"
	"github.com/koaleygroup/nethra/internal/storage"
)

func TestSocketListsDevices(t *testing.T) {
	store := openStore(t)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if _, err := store.SaveDevice(presence.Device{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", State: presence.StateOnline,
		IPs: []string{"192.168.1.9"}, FirstSeen: at, LastSeen: at, LastOnline: at,
	}, nil, nil, storage.Classification{}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "nethra.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go (&Socket{Path: path, Querier: &Inventory{DB: store, Role: "daemon", Version: "test"}}).Serve(ctx)
	var resp Response
	var err error
	for range 20 {
		resp, err = Call(path, Request{Op: "devices"})
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Devices) != 1 || resp.Devices[0].MAC != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("devices = %+v", resp.Devices)
	}
	online := true
	resp, err = Call(path, Request{Op: "devices", Filter: model.DeviceFilter{Online: &online}})
	if err != nil || len(resp.Devices) != 1 {
		t.Fatalf("online = %+v %v", resp.Devices, err)
	}
}

func openStore(t *testing.T) *storage.Store {
	t.Helper()
	store, err := storage.Open(filepath.Join(t.TempDir(), "nethra.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}
