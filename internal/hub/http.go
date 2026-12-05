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

// Handler serves the hub API with session auth for the admin UI and
// push-only API keys for agent register/heartbeat/push.
func Handler(db *DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid login"})
			return
		}
		user, err := db.AuthenticateUser(body.Username, body.Password)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
			return
		}
		sid, expires, err := db.CreateSession(user.ID, time.Now())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookie,
			Value:    sid,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Expires:  expires,
		})
		writeJSON(w, http.StatusOK, map[string]any{"user": user})
	})
	mux.HandleFunc("POST /api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil {
			_ = db.DeleteSession(c.Value)
		}
		http.SetCookie(w, &http.Cookie{
			Name:     sessionCookie,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
		})
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user": user})
	})
	mux.HandleFunc("GET /api/v1/users", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if user.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		users, err := db.ListUsers()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if users == nil {
			users = []User{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": users})
	})
	mux.HandleFunc("POST /api/v1/users", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if user.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid user"})
			return
		}
		if body.Role == "" {
			body.Role = RoleUser
		}
		created, err := db.CreateUser(body.Username, body.Password, body.Role)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"user": created})
	})
	mux.HandleFunc("POST /api/v1/users/{id}/agents/{agentID}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if user.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		if err := db.BindAgent(r.PathValue("id"), r.PathValue("agentID")); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("DELETE /api/v1/users/{id}/agents/{agentID}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if user.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		if err := db.UnbindAgent(r.PathValue("id"), r.PathValue("agentID")); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/register", func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := requirePush(w, r, db)
		if !ok {
			return
		}
		var reg Registration
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&reg); err != nil || reg.Agent.ID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid registration"})
			return
		}
		if reg.Agent.ID != agentID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "token does not match agent"})
			return
		}
		if err := db.Announce(reg, time.Now()); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := requirePush(w, r, db)
		if !ok {
			return
		}
		var body struct {
			AgentID string `json:"agent_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil || body.AgentID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid heartbeat"})
			return
		}
		if body.AgentID != agentID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "token does not match agent"})
			return
		}
		if err := db.Heartbeat(body.AgentID, time.Now()); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/push", func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := requirePush(w, r, db)
		if !ok {
			return
		}
		var push Push
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&push); err != nil || push.AgentID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid push"})
			return
		}
		if push.AgentID != agentID {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "token does not match agent"})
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
	mux.HandleFunc("POST /api/v1/agents", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		var body struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Location    string `json:"location"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid agent"})
			return
		}
		agent, err := db.CreateAgent(body.Name, body.Location, body.Description, body.ID, user.ID, time.Now())
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		minted, err := db.MintAgentToken(agent.ID, time.Now())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"agent": agent, "token": minted.Token, "key": minted.Key})
	})
	mux.HandleFunc("GET /api/v1/agents", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		agents, err := db.Agents(ids)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if agents == nil {
			agents = []Agent{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"agents": agents})
	})
	mux.HandleFunc("GET /api/v1/agents/{id}/tokens", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		agentID := r.PathValue("id")
		if allowed, err := db.UserCanAccess(user, agentID); err != nil || !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		tokens, err := db.ListAgentTokens(agentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if tokens == nil {
			tokens = []AgentToken{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})
	})
	mux.HandleFunc("POST /api/v1/agents/{id}/tokens", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		agentID := r.PathValue("id")
		if allowed, err := db.UserCanAccess(user, agentID); err != nil || !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		minted, err := db.MintAgentToken(agentID, time.Now())
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"token": minted.Token, "key": minted.Key})
	})
	mux.HandleFunc("DELETE /api/v1/agents/{id}/tokens/{tokenID}", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		agentID := r.PathValue("id")
		if allowed, err := db.UserCanAccess(user, agentID); err != nil || !allowed {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
			return
		}
		if err := db.RevokeAgentToken(agentID, r.PathValue("tokenID"), time.Now()); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/status", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		agents, err := db.Agents(ids)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		devices, err := db.DevicesFiltered("", ids)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"role": "hub", "version": r.URL.Query().Get("version"), "devices": len(devices), "online": len(agents)})
	})
	mux.HandleFunc("GET /api/v1/devices", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		agentFilter := r.URL.Query().Get("agent")
		if agentFilter != "" {
			if allowed, err := db.UserCanAccess(user, agentFilter); err != nil || !allowed {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
				return
			}
			ids = []string{agentFilter}
			agentFilter = ""
		}
		devices, err := db.DevicesFiltered(agentFilter, ids)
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
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if !deviceAccess(w, r, db, user, r.PathValue("id")) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sessions": []model.Session{}})
	})
	mux.HandleFunc("GET /api/v1/devices/{id}/history", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if !deviceAccess(w, r, db, user, r.PathValue("id")) {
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
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		if !deviceAccess(w, r, db, user, r.PathValue("id")) {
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
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		agentFilter := r.URL.Query().Get("agent")
		if agentFilter != "" {
			if allowed, err := db.UserCanAccess(user, agentFilter); err != nil || !allowed {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
				return
			}
			ids = []string{agentFilter}
			agentFilter = ""
		}
		events, err := db.EventsFiltered(agentFilter, r.URL.Query().Get("device_id"), r.URL.Query().Get("type"), 100, ids)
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
		if _, ok := requireSession(w, r, db); !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"interfaces": []model.Interface{}})
	})
	mux.HandleFunc("GET /api/v1/networks/stats", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		devices, _ := db.DevicesFiltered("", ids)
		writeJSON(w, http.StatusOK, model.Stats{Devices: len(devices)})
	})
	mux.HandleFunc("GET /api/v1/topology", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		devices, err := db.DevicesFiltered("", ids)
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
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		counts, err := db.ActivityFiltered(ids)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"activity": counts})
	})
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		user, ok := requireSession(w, r, db)
		if !ok {
			return
		}
		ids, err := db.BoundAgentIDs(user)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		devices, err := db.DevicesFiltered("", ids)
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
		if _, ok := requireSession(w, r, db); !ok {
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

func requireSession(w http.ResponseWriter, r *http.Request, db *DB) (User, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		unauthorized(w)
		return User{}, false
	}
	user, err := db.UserBySession(c.Value, time.Now())
	if err != nil {
		unauthorized(w)
		return User{}, false
	}
	return user, true
}

func requirePush(w http.ResponseWriter, r *http.Request, db *DB) (string, bool) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		unauthorized(w)
		return "", false
	}
	agentID, _, err := db.LookupPushToken(strings.TrimPrefix(auth, "Bearer "), time.Now())
	if err != nil {
		unauthorized(w)
		return "", false
	}
	return agentID, true
}

func deviceAccess(w http.ResponseWriter, r *http.Request, db *DB, user User, deviceID string) bool {
	agentID, _, ok := strings.Cut(deviceID, "|")
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": model.ErrNotFound.Error()})
		return false
	}
	allowed, err := db.UserCanAccess(user, agentID)
	if err != nil || !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return false
	}
	return true
}

func unauthorized(w http.ResponseWriter) {
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
