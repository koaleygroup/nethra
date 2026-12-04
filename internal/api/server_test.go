package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/koaleygroup/nethra/internal/control"
	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/presence"
	"github.com/koaleygroup/nethra/internal/storage"
)

func TestHTTPAuthDevicesAndStream(t *testing.T) {
	store, err := storage.Open(t.TempDir() + "/nethra.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	at := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	if _, err := store.SaveDevice(presence.Device{
		ID: "aa:bb:cc:dd:ee:ff", MAC: "aa:bb:cc:dd:ee:ff", State: presence.StateOnline,
		FirstSeen: at, LastSeen: at, LastOnline: at,
	}, nil, []presence.Event{{Type: presence.EventJoined, DeviceID: "aa:bb:cc:dd:ee:ff", At: at}}, storage.Classification{}); err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	srv := &HTTP{Token: "secret", Querier: &control.Inventory{DB: store, Role: "daemon", Version: "test"}, Bus: bus}
	handler := srv.Handler()

	home := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, home)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "sak-layout") {
		t.Fatalf("ui = %d %s", rec.Code, rec.Body.String())
	}

	health := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, health)
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d", rec.Code)
	}

	denied := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, denied)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("devices without token = %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/devices/online", nil)
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "aa:bb:cc:dd:ee:ff") {
		t.Fatalf("online = %d %s", rec.Code, rec.Body.String())
	}

	missing := httptest.NewRequest(http.MethodGet, "/api/v1/devices/missing", nil)
	missing.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, missing)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing = %d", rec.Code)
	}

	ctx, cancel := context.WithCancel(context.Background())
	stream := httptest.NewRequest(http.MethodGet, "/api/v1/events/stream", nil).WithContext(ctx)
	stream.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(rec, stream)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	bus.Publish(events.Event{ID: "evt_live", Type: "device.left", DeviceID: "aa:bb:cc:dd:ee:ff"})
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	body := rec.Body.String()
	if !strings.Contains(body, "device.joined") || !strings.Contains(body, "evt_live") || !strings.Contains(body, "id: ") {
		t.Fatalf("stream = %s", body)
	}
	if strings.Contains(rec.Header().Get("Access-Control-Allow-Origin"), "*") {
		t.Fatal("cors is enabled")
	}
}

func TestCallHTTPRoundTrip(t *testing.T) {
	store, err := storage.Open(t.TempDir() + "/nethra.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	srv := &HTTP{Querier: &control.Inventory{DB: store, Role: "daemon", Version: "test"}}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	metricsReq, err := http.NewRequest(http.MethodGet, ts.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	metricsResp, err := ts.Client().Do(metricsReq)
	if err != nil {
		t.Fatal(err)
	}
	defer metricsResp.Body.Close()
	metricsBody, _ := io.ReadAll(metricsResp.Body)
	if metricsResp.StatusCode != http.StatusOK || !strings.Contains(string(metricsBody), "nethra_devices{role=\"daemon\"} 0") {
		t.Fatalf("metrics = %d %s", metricsResp.StatusCode, metricsBody)
	}
	resp, err := control.CallHTTP(ts.URL, "", control.Request{Op: "stats"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Stats == nil || resp.Stats.Devices != 0 {
		t.Fatalf("stats = %+v", resp.Stats)
	}
	_, err = control.CallHTTP(ts.URL, "", control.Request{Op: "device", ID: "missing"})
	if err == nil || !strings.Contains(err.Error(), model.ErrNotFound.Error()) {
		t.Fatalf("err = %v", err)
	}
}
