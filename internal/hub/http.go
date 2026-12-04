package hub

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/metrics"
	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/ui"
)

// Push is one catch-up or live batch from an agent.
type Push struct {
	AgentID string         `json:"agent_id"`
	Cursor  string         `json:"cursor,omitempty"`
	Events  []model.Event  `json:"events"`
	Devices []model.Device `json:"devices"`
}

// Handler serves the hub API. A non-empty token is required on every route
// except health.
func Handler(db *DB, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/register", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		var reg Registration
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&reg); err != nil || reg.Agent.ID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid registration"})
			return
		}
		if err := db.Register(reg, time.Now()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		var body struct {
			AgentID string `json:"agent_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || body.AgentID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid heartbeat"})
			return
		}
		if err := db.Heartbeat(body.AgentID, time.Now()); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/push", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		var push Push
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&push); err != nil || push.AgentID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid push"})
			return
		}
		cursor, err := db.Ingest(push.AgentID, push.Devices, push.Events)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if cursor == "" {
			cursor = push.Cursor
		}
		writeJSON(w, http.StatusOK, map[string]string{"cursor": cursor})
	})
	mux.HandleFunc("GET /api/v1/agents", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		agents, err := db.Agents()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if agents == nil {
			agents = []Agent{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
	})
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		agents, err := db.Agents()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		devices, err := db.Devices("")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"role": "hub", "version": r.URL.Query().Get("version"), "devices": len(devices), "online": len(agents)})
	})
	mux.HandleFunc("GET /api/v1/devices", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		devices, err := db.Devices(r.URL.Query().Get("agent"))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if devices == nil {
			devices = []model.Device{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
	})
	mux.HandleFunc("GET /api/v1/devices/{id}/sessions", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sessions": []model.Session{}})
	})
	mux.HandleFunc("GET /api/v1/devices/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		events, err := db.Events("", r.PathValue("id"), "", 100)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if events == nil {
			events = []model.Event{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
	})
	mux.HandleFunc("GET /api/v1/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		device, err := db.Device(r.PathValue("id"))
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, model.ErrNotFound) {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"device": device})
	})
	mux.HandleFunc("GET /api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		events, err := db.Events(r.URL.Query().Get("agent"), r.URL.Query().Get("device_id"), r.URL.Query().Get("type"), 100)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if events == nil {
			events = []model.Event{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"events": events})
	})
	mux.HandleFunc("GET /api/v1/interfaces", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"interfaces": []model.Interface{}})
	})
	mux.HandleFunc("GET /api/v1/networks/stats", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		devices, _ := db.Devices("")
		writeJSON(w, http.StatusOK, model.Stats{Devices: len(devices)})
	})
	mux.HandleFunc("GET /api/v1/topology", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		devices, err := db.Devices("")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		order := []string{}
		grouped := map[string][]model.Device{}
		for _, device := range devices {
			name := device.AgentID
			if name == "" {
				name = "unassigned"
			}
			if _, ok := grouped[name]; !ok {
				order = append(order, name)
			}
			grouped[name] = append(grouped[name], device)
		}
		groups := make([]model.TopologyGroup, 0, len(order))
		for _, name := range order {
			groups = append(groups, model.TopologyGroup{Name: name, Devices: grouped[name]})
		}
		writeJSON(w, http.StatusOK, map[string]any{"groups": groups})
	})
	mux.HandleFunc("GET /api/v1/reports/activity", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		counts, err := db.Activity()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"activity": counts})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		devices, err := db.Devices("")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		online := 0
		for _, device := range devices {
			if device.Online {
				online++
			}
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(metrics.PromText("hub", len(devices), online, len(devices)-online, 0, 0, 0, 0, 0, 0, 0)))
	})
	mux.HandleFunc("POST /api/v1/discovery/refresh", func(w http.ResponseWriter, r *http.Request) {
		if !allowed(r, token) {
			unauthorized(w)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
	})
	pages := ui.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/ui" || strings.HasPrefix(r.URL.Path, "/ui/") {
			pages.ServeHTTP(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func allowed(r *http.Request, token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return true
	}
	return r.Header.Get("Authorization") == "Bearer "+token
}

func unauthorized(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
