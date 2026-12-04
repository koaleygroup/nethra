package storage

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/network"
	"github.com/koaleygroup/nethra/internal/presence"
)

func TestSaveReloadAndInterfaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nethra.db")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	assertMode(t, store)
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	device := presence.Device{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", Hostname: "printer",
		IPs: []string{"192.168.1.9"}, Interface: "eth0", State: presence.StateOnline,
		FirstSeen: at, LastSeen: at, LastOnline: at,
	}
	session := presence.Session{ID: "ses_1", DeviceID: device.ID, ConnectedAt: at}
	events, err := store.SaveDevice(device, []presence.Session{session}, []presence.Event{{
		Type: presence.EventJoined, DeviceID: device.ID, At: at,
	}}, Classification{Vendor: "Example", Type: "printer", Confidence: 0.8, Known: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) < 2 {
		t.Fatalf("events = %+v", events)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	devices, sessions, err := reopened.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].State != presence.StateOnline || devices[0].IPs[0] != "192.168.1.9" {
		t.Fatalf("devices = %+v", devices)
	}
	if len(sessions) != 1 || !sessions[0].DisconnectedAt.IsZero() {
		t.Fatalf("sessions = %+v", sessions)
	}
	var eventCount int
	if err := reopened.db.QueryRow(`SELECT COUNT(*) FROM device_events`).Scan(&eventCount); err != nil {
		t.Fatal(err)
	}
	if eventCount < 2 {
		t.Fatalf("stored events = %d", eventCount)
	}

	added, err := reopened.SyncInterfaces(network.Snapshot{
		TakenAt:    at,
		Interfaces: []network.Interface{{Name: "eth0", MAC: "02:00:00:00:00:01"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(added) != 1 || added[0].Type != "network.interface_added" {
		t.Fatalf("added = %+v", added)
	}
	removed, err := reopened.SyncInterfaces(network.Snapshot{TakenAt: at.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0].Type != "network.interface_removed" {
		t.Fatalf("removed = %+v", removed)
	}
}

func TestBackupCopiesInventory(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(filepath.Join(dir, "nethra.db"))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if _, err := store.SaveDevice(presence.Device{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", State: presence.StateOnline,
		FirstSeen: at, LastSeen: at, LastOnline: at,
	}, nil, nil, Classification{}); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "copy", "nethra.db")
	if err := store.Backup(dest); err != nil {
		t.Fatal(err)
	}
	store.Close()
	opened, err := Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	devices, _, err := opened.Load()
	if err != nil || len(devices) != 1 {
		t.Fatalf("devices = %+v %v", devices, err)
	}
}

func TestMergeKeepsOneDevice(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nethra.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	save := func(id, ip string) {
		t.Helper()
		if _, err := store.SaveDevice(presence.Device{
			ID: id, MAC: id, State: presence.StateOnline, IPs: []string{ip},
			FirstSeen: at, LastSeen: at, LastOnline: at,
		}, []presence.Session{{ID: "ses_" + ip, DeviceID: id, ConnectedAt: at}}, nil, Classification{}); err != nil {
			t.Fatal(err)
		}
	}
	save("aa:bb:cc:dd:ee:01", "192.168.1.1")
	save("aa:bb:cc:dd:ee:02", "192.168.1.2")
	name := "Living room"
	aliases := "tv, lounge"
	group := "media"
	if _, err := store.UpdateDevice("aa:bb:cc:dd:ee:01", model.Patch{DisplayName: &name, Aliases: &aliases, Group: &group}); err != nil {
		t.Fatal(err)
	}
	merged, err := store.MergeDevices("aa:bb:cc:dd:ee:02", "aa:bb:cc:dd:ee:01")
	if err != nil {
		t.Fatal(err)
	}
	if merged.DisplayName != name || merged.Group != group || len(merged.IPs) != 2 || len(merged.Aliases) != 2 {
		t.Fatalf("merged = %+v", merged)
	}
	listed, err := store.ListDevices(model.DeviceFilter{})
	if err != nil || len(listed) != 1 {
		t.Fatalf("listed = %+v %v", listed, err)
	}
	target, ok := store.Canonical("aa:bb:cc:dd:ee:02")
	if !ok || target != "aa:bb:cc:dd:ee:01" {
		t.Fatalf("canonical = %s %v", target, ok)
	}
}

func TestTopologyAndActivity(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "nethra.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if _, err := store.SaveDevice(presence.Device{
		ID: "aa:bb:cc:dd:ee:01", MAC: "aa:bb:cc:dd:ee:01", State: presence.StateOnline,
		IPs: []string{"192.168.1.1"}, Interface: "eth0",
		FirstSeen: at, LastSeen: at, LastOnline: at,
	}, nil, []presence.Event{{Type: presence.EventJoined, DeviceID: "aa:bb:cc:dd:ee:01", At: at}}, Classification{}); err != nil {
		t.Fatal(err)
	}
	groups, err := store.Topology()
	if err != nil || len(groups) != 1 || groups[0].Name != "eth0" || len(groups[0].Devices) != 1 {
		t.Fatalf("topology = %+v %v", groups, err)
	}
	counts, err := store.Activity()
	if err != nil || len(counts) != 1 || counts[0].Type != presence.EventJoined || counts[0].Count != 1 {
		t.Fatalf("activity = %+v %v", counts, err)
	}
}

func TestResolveUsesExplicitPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "nethra.db")
	got, err := Resolve(path)
	if err != nil || got != path {
		t.Fatalf("resolve = %s %v", got, err)
	}
}

func assertMode(t *testing.T, store *Store) {
	t.Helper()
	var fk int
	var mode string
	if err := store.db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if fk != 1 || mode != "wal" {
		t.Fatalf("fk=%d journal=%s", fk, mode)
	}
	var version int
	if err := store.db.QueryRow(`SELECT version FROM schema_migrations`).Scan(&version); err != nil && err != sql.ErrNoRows {
		t.Fatal(err)
	}
	if version != 1 {
		t.Fatalf("version = %d", version)
	}
}
