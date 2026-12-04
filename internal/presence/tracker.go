// Package presence tracks device identity, online state, and sessions.
// A device is identified by its MAC address. IP addresses are attributes.
package presence

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/koaleygroup/nethra/internal/discovery"
)

const (
	StateDiscovered = "discovered"
	StateOnline     = "online"
	StateSuspected  = "suspected_offline"
	StateOffline    = "offline"

	EventDiscovered      = "device.discovered"
	EventJoined          = "device.joined"
	EventLeft            = "device.left"
	EventReturned        = "device.returned"
	EventIPChanged       = "device.ip_changed"
	EventHostnameChanged = "device.hostname_changed"
)

// Device is one MAC and its current presence.
type Device struct {
	ID          string
	MAC         string
	Hostname    string
	IPs         []string
	Interface   string
	State       string
	FirstSeen   time.Time
	LastSeen    time.Time
	LastOnline  time.Time
	LastOffline time.Time
}

// Session is one continuous period of presence.
type Session struct {
	ID             string
	DeviceID       string
	ConnectedAt    time.Time
	DisconnectedAt time.Time
}

// Event is a presence transition.
type Event struct {
	Type     string
	DeviceID string
	At       time.Time
	Metadata map[string]string
}

// Tracker applies observations and the offline timers.
// It is safe for concurrent Observe and Advance calls.
type Tracker struct {
	SuspectedAfter time.Duration
	OfflineAfter   time.Duration
	Now            func() time.Time

	mu       sync.Mutex
	devices  map[string]*record
	sessions []Session
	nextID   int
}

type record struct {
	Device
	holdUntil time.Time
	sessionID string
}

// NewTracker returns an empty tracker. offlineAfter must be at least suspectedAfter.
func NewTracker(suspectedAfter, offlineAfter time.Duration) *Tracker {
	return &Tracker{
		SuspectedAfter: suspectedAfter,
		OfflineAfter:   offlineAfter,
		devices:        map[string]*record{},
	}
}

// Observe updates the device for obs and returns the transitions it caused.
func (t *Tracker) Observe(obs discovery.Observation) []Event {
	if t == nil {
		return nil
	}
	now := t.clock(obs.SeenAt)
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(obs.MAC) == 0 {
		return t.touchByIP(obs, now)
	}
	id := obs.MAC.String()
	rec := t.devices[id]
	if rec == nil {
		rec = &record{Device: Device{
			ID: id, MAC: id, State: StateDiscovered,
			FirstSeen: now, LastSeen: now, Interface: obs.Interface,
		}}
		t.devices[id] = rec
		events := []Event{{Type: EventDiscovered, DeviceID: id, At: now}}
		events = append(events, t.markOnline(rec, now, true)...)
		t.noteAttrs(rec, obs, &events, now)
		return events
	}
	rec.LastSeen = now
	rec.holdUntil = time.Time{}
	var events []Event
	switch rec.State {
	case StateOffline:
		events = append(events, Event{Type: EventReturned, DeviceID: id, At: now})
		events = append(events, t.markOnline(rec, now, true)...)
	case StateOnline:
		rec.LastOnline = now
	default:
		events = append(events, t.markOnline(rec, now, rec.sessionID == "")...)
	}
	if obs.Interface != "" {
		rec.Interface = obs.Interface
	}
	t.noteAttrs(rec, obs, &events, now)
	return events
}

// Advance moves stale devices to suspected and then offline.
func (t *Tracker) Advance(now time.Time) []Event {
	if t == nil {
		return nil
	}
	if now.IsZero() {
		now = t.clock(time.Time{})
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var events []Event
	for _, rec := range t.devices {
		if rec.State == StateOffline {
			continue
		}
		if !rec.holdUntil.IsZero() && now.Before(rec.holdUntil) {
			continue
		}
		rec.holdUntil = time.Time{}
		idle := now.Sub(rec.LastSeen)
		if rec.State == StateOnline && t.SuspectedAfter > 0 && idle >= t.SuspectedAfter {
			rec.State = StateSuspected
		}
		if rec.State != StateOffline && t.OfflineAfter > 0 && idle >= t.OfflineAfter {
			rec.State = StateOffline
			rec.LastOffline = now
			t.closeSession(rec, now)
			events = append(events, Event{Type: EventLeft, DeviceID: rec.ID, At: now})
		}
	}
	return events
}

// Restore loads devices and open sessions. Online devices are held for one
// offline period so a restart does not close their sessions immediately.
func (t *Tracker) Restore(devices []Device, sessions []Session, now time.Time) {
	if t == nil {
		return
	}
	if now.IsZero() {
		now = t.clock(time.Time{})
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	open := map[string]Session{}
	for _, session := range sessions {
		if n := sessionNumber(session.ID); n > t.nextID {
			t.nextID = n
		}
		if session.DisconnectedAt.IsZero() {
			open[session.DeviceID] = session
		}
		t.sessions = append(t.sessions, session)
	}
	for _, device := range devices {
		rec := &record{Device: device}
		if session, ok := open[device.ID]; ok {
			rec.sessionID = session.ID
		}
		if device.State == StateOnline || device.State == StateSuspected || device.State == StateDiscovered {
			rec.holdUntil = now.Add(t.OfflineAfter)
		}
		t.devices[device.ID] = rec
	}
}

// Devices returns a copy of the inventory.
func (t *Tracker) Devices() []Device {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Device, 0, len(t.devices))
	for _, rec := range t.devices {
		item := rec.Device
		item.IPs = append([]string(nil), rec.IPs...)
		out = append(out, item)
	}
	return out
}

// Sessions returns a copy of every session, including closed ones.
func (t *Tracker) Sessions() []Session {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Session(nil), t.sessions...)
}

func (t *Tracker) markOnline(rec *record, now time.Time, openSession bool) []Event {
	rec.State = StateOnline
	rec.LastOnline = now
	rec.LastSeen = now
	var events []Event
	if openSession || rec.sessionID == "" {
		t.nextID++
		id := sessionID(t.nextID)
		rec.sessionID = id
		t.sessions = append(t.sessions, Session{ID: id, DeviceID: rec.ID, ConnectedAt: now})
		events = append(events, Event{Type: EventJoined, DeviceID: rec.ID, At: now})
	}
	return events
}

func (t *Tracker) closeSession(rec *record, now time.Time) {
	if rec.sessionID == "" {
		return
	}
	for i := range t.sessions {
		if t.sessions[i].ID == rec.sessionID && t.sessions[i].DisconnectedAt.IsZero() {
			t.sessions[i].DisconnectedAt = now
			break
		}
	}
	rec.sessionID = ""
}

func (t *Tracker) noteAttrs(rec *record, obs discovery.Observation, events *[]Event, now time.Time) {
	if obs.IP != nil {
		ip := obs.IP.String()
		if !contains(rec.IPs, ip) {
			previous := stringsJoin(rec.IPs)
			rec.IPs = append(rec.IPs, ip)
			if previous != "" {
				*events = append(*events, Event{
					Type: EventIPChanged, DeviceID: rec.ID, At: now,
					Metadata: map[string]string{"from": previous, "to": stringsJoin(rec.IPs)},
				})
			}
		}
	}
	if obs.Hostname != "" && obs.Hostname != rec.Hostname {
		from := rec.Hostname
		rec.Hostname = obs.Hostname
		if from != "" {
			*events = append(*events, Event{
				Type: EventHostnameChanged, DeviceID: rec.ID, At: now,
				Metadata: map[string]string{"from": from, "to": obs.Hostname},
			})
		}
	}
}

func (t *Tracker) touchByIP(obs discovery.Observation, now time.Time) []Event {
	if obs.IP == nil {
		return nil
	}
	ip := obs.IP.String()
	for _, rec := range t.devices {
		if !contains(rec.IPs, ip) {
			continue
		}
		rec.LastSeen = now
		rec.holdUntil = time.Time{}
		if rec.State == StateOffline {
			events := []Event{{Type: EventReturned, DeviceID: rec.ID, At: now}}
			return append(events, t.markOnline(rec, now, true)...)
		}
		if rec.State != StateOnline {
			return t.markOnline(rec, now, false)
		}
		rec.LastOnline = now
		return nil
	}
	return nil
}

func (t *Tracker) clock(at time.Time) time.Time {
	if !at.IsZero() {
		return at
	}
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

func sessionID(n int) string {
	return "ses_" + itoa(n)
}

func sessionNumber(id string) int {
	rest, ok := strings.CutPrefix(id, "ses_")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return 0
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [16]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func stringsJoin(list []string) string {
	out := ""
	for i, item := range list {
		if i > 0 {
			out += ","
		}
		out += item
	}
	return out
}
