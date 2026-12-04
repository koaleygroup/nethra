package uplink

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/control"
	"github.com/koaleygroup/nethra/internal/hub"
	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/presence"
	"github.com/koaleygroup/nethra/internal/storage"
)

func TestCatchUpSendsStoredEvents(t *testing.T) {
	db, err := hub.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ts := httptest.NewServer(hub.Handler(db, ""))
	defer ts.Close()
	store, err := storage.Open(filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if _, err := store.SaveDevice(presence.Device{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", State: presence.StateOnline,
		FirstSeen: at, LastSeen: at, LastOnline: at,
	}, nil, []presence.Event{{Type: presence.EventJoined, DeviceID: "aa:bb:cc:dd:ee:ff", At: at}}, storage.Classification{}); err != nil {
		t.Fatal(err)
	}
	client := &Client{URL: ts.URL, AgentID: "lab", Store: store, Client: ts.Client()}
	if _, err := client.catchUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	events, err := db.Events("lab", "", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 || events[0].Type != presence.EventJoined {
		t.Fatalf("events = %+v", events)
	}
	if client.Cursor == "" {
		t.Fatal("cursor was not stored")
	}
}

func TestPushReachesHubQuery(t *testing.T) {
	db, err := hub.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ts := httptest.NewServer(hub.Handler(db, "secret"))
	defer ts.Close()
	client := &Client{URL: ts.URL, Token: "secret", AgentID: "lab", Name: "nethra", Version: "test", Client: ts.Client()}
	if err := client.Announce(t.Context(), hub.Registration{Agent: hub.Agent{ID: "lab", Name: "nethra"}}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if err := client.PushBatch(t.Context(), []model.Device{{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", State: "online", Type: "unknown",
	}}, []model.Event{{
		ID: "evt_1", Type: "device.joined", DeviceID: "aa:bb:cc:dd:ee:ff", Timestamp: at,
	}}); err != nil {
		t.Fatal(err)
	}
	resp, err := control.CallHTTP(ts.URL, "secret", control.Request{Op: "devices"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Devices) != 1 || resp.Devices[0].ID != "lab|aa:bb:cc:dd:ee:ff" || resp.Devices[0].AgentID != "lab" {
		t.Fatalf("devices = %+v", resp.Devices)
	}
	denied, err := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/devices", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ts.Client().Do(denied)
	if err != nil {
		t.Fatal(err)
	}
	got.Body.Close()
	if got.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", got.StatusCode)
	}
}
