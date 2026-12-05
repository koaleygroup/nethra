// Package api is the optional HTTP listener.
//
// nethra serve starts a Server when API serving is enabled. nethra agent does not.
// A nil server leaves discovery running with HTTP off, which is how an agent
// hands the UI to nethra hub instead of serving one on the LAN.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/control"
	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/metrics"
	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/ui"
	"github.com/koaleygroup/nethra/internal/version"
)

// HTTP serves the read model and the event stream.
type HTTP struct {
	Addr         string
	Token        string
	RequireToken bool
	Querier      control.Querier
	Bus          *events.Bus
	Counters     *metrics.Counters
}

// Handler is the HTTP routes, including authentication.
func (s *HTTP) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/version", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"version": version.Version})
	})
	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/v1/status", s.status)
	protected.HandleFunc("GET /metrics", s.metrics)
	protected.HandleFunc("GET /api/v1/devices/online", s.devicesOnline(true))
	protected.HandleFunc("GET /api/v1/devices/offline", s.devicesOnline(false))
	protected.HandleFunc("GET /api/v1/devices", s.devices)
	protected.HandleFunc("GET /api/v1/devices/{id}/history", s.history)
	protected.HandleFunc("GET /api/v1/devices/{id}/sessions", s.sessions)
	protected.HandleFunc("GET /api/v1/devices/{id}", s.device)
	protected.HandleFunc("PATCH /api/v1/devices/{id}", s.patch)
	protected.HandleFunc("DELETE /api/v1/devices/{id}", s.delete)
	protected.HandleFunc("POST /api/v1/devices/{id}/merge", s.merge)
	protected.HandleFunc("GET /api/v1/interfaces", s.interfaces)
	protected.HandleFunc("GET /api/v1/networks", s.interfaces)
	protected.HandleFunc("GET /api/v1/networks/stats", s.stats)
	protected.HandleFunc("GET /api/v1/topology", s.topology)
	protected.HandleFunc("GET /api/v1/reports/activity", s.activity)
	protected.HandleFunc("POST /api/v1/discovery/refresh", s.refresh)
	protected.HandleFunc("GET /api/v1/events", s.events)
	protected.HandleFunc("GET /api/v1/events/stream", s.stream)
	pages := ui.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/ui" || strings.HasPrefix(r.URL.Path, "/ui/") {
			pages.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/api/v1/health" || r.URL.Path == "/api/v1/version" {
			mux.ServeHTTP(w, r)
			return
		}
		if !s.authorized(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		protected.ServeHTTP(w, r)
	})
}

// Serve listens until ctx is cancelled.
func (s *HTTP) Serve(ctx context.Context) error {
	if s == nil || s.Addr == "" {
		return errors.New("http address is empty")
	}
	server := &http.Server{
		Addr:              s.Addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       60 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return ctx
		},
	}
	errCh := make(chan error, 1)
	go func() { errCh <- server.ListenAndServe() }()
	select {
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func (s *HTTP) authorized(r *http.Request) bool {
	token := strings.TrimSpace(s.Token)
	if token == "" {
		return !s.RequireToken
	}
	return r.Header.Get("Authorization") == "Bearer "+token
}

func (s *HTTP) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *HTTP) metrics(w http.ResponseWriter, r *http.Request) {
	status, err := s.Querier.Status(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = io.WriteString(w, metrics.PromText(
		status.Role, status.Devices, status.Online, status.Offline, status.Events,
		status.Cycles, status.Observations, status.DatabaseErrors, status.SSEClients,
		time.Duration(status.LastCycleMS)*time.Millisecond, status.QueueDepth,
	))
}

func (s *HTTP) topology(w http.ResponseWriter, r *http.Request) {
	groups, err := s.Querier.Topology(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if groups == nil {
		groups = []model.TopologyGroup{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
}

func (s *HTTP) activity(w http.ResponseWriter, r *http.Request) {
	counts, err := s.Querier.Activity(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if counts == nil {
		counts = []model.ActivityCount{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"activity": counts})
}

func (s *HTTP) status(w http.ResponseWriter, r *http.Request) {
	status, err := s.Querier.Status(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *HTTP) devices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.Querier.Devices(r.Context(), deviceFilter(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": nonempty(devices)})
}

func (s *HTTP) devicesOnline(online bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter := deviceFilter(r)
		filter.Online = &online
		devices, err := s.Querier.Devices(r.Context(), filter)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"devices": nonempty(devices)})
	}
}

func (s *HTTP) device(w http.ResponseWriter, r *http.Request) {
	device, err := s.Querier.Device(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": device})
}

func (s *HTTP) history(w http.ResponseWriter, r *http.Request) {
	limit, offset := pageQuery(r)
	events, err := s.Querier.History(r.Context(), r.PathValue("id"), limit, offset)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": nonemptyEvents(events)})
}

func (s *HTTP) sessions(w http.ResponseWriter, r *http.Request) {
	sessions, err := s.Querier.Sessions(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	if sessions == nil {
		sessions = []model.Session{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
}

func (s *HTTP) patch(w http.ResponseWriter, r *http.Request) {
	var patch model.Patch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	device, err := s.Querier.Update(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": device})
}

func (s *HTTP) merge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Into string `json:"into"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Into == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "into is required"})
		return
	}
	device, err := s.Querier.Merge(r.Context(), r.PathValue("id"), body.Into)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": device})
}

func (s *HTTP) delete(w http.ResponseWriter, r *http.Request) {
	if err := s.Querier.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *HTTP) interfaces(w http.ResponseWriter, r *http.Request) {
	ifaces, err := s.Querier.Interfaces(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	if ifaces == nil {
		ifaces = []model.Interface{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"interfaces": ifaces})
}

func (s *HTTP) stats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.Querier.Stats(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *HTTP) refresh(w http.ResponseWriter, r *http.Request) {
	if err := s.Querier.Refresh(r.Context()); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *HTTP) events(w http.ResponseWriter, r *http.Request) {
	limit, offset := pageQuery(r)
	events, err := s.Querier.Events(r.Context(), model.EventFilter{
		Type: r.URL.Query().Get("type"), DeviceID: r.URL.Query().Get("device_id"),
		Limit: limit, Offset: offset,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": nonemptyEvents(events)})
}

func (s *HTTP) stream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "stream is unavailable"})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	kind := r.URL.Query().Get("type")
	if s.Querier != nil {
		past, err := s.Querier.Events(r.Context(), model.EventFilter{
			Type: kind, AfterID: r.Header.Get("Last-Event-ID"), Limit: 200,
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		for _, event := range past {
			writeSSE(w, event)
		}
		flusher.Flush()
	}
	if s.Bus == nil {
		return
	}
	s.Counters.SSEClient(1)
	defer s.Counters.SSEClient(-1)
	ch, cancel := s.Bus.Subscribe(32)
	defer cancel()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(w, ": heartbeat\n\n")
			flusher.Flush()
		case event := <-ch:
			if kind != "" && event.Type != kind {
				continue
			}
			writeSSE(w, model.Event{
				ID: event.ID, Type: event.Type, DeviceID: event.DeviceID,
				Timestamp: event.Timestamp, Metadata: event.Metadata,
			})
			flusher.Flush()
		}
	}
}

func writeSSE(w io.Writer, event model.Event) {
	payload, _ := json.Marshal(event)
	fmt.Fprintf(w, "id: %s\nevent: %s\ndata: %s\n\n", event.ID, event.Type, payload)
}

func deviceFilter(r *http.Request) model.DeviceFilter {
	limit, offset := pageQuery(r)
	filter := model.DeviceFilter{
		Type: r.URL.Query().Get("type"), Vendor: r.URL.Query().Get("vendor"),
		Hostname: r.URL.Query().Get("hostname"), IP: r.URL.Query().Get("ip"),
		Limit: limit, Offset: offset,
	}
	if value := r.URL.Query().Get("online"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err == nil {
			filter.Online = &parsed
		}
	}
	return filter
}

func pageQuery(r *http.Request) (int, int) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	return model.Page(limit, offset)
}

func writeErr(w http.ResponseWriter, err error) {
	if errors.Is(err, model.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func nonempty(devices []model.Device) []model.Device {
	if devices == nil {
		return []model.Device{}
	}
	return devices
}

func nonemptyEvents(events []model.Event) []model.Event {
	if events == nil {
		return []model.Event{}
	}
	return events
}
