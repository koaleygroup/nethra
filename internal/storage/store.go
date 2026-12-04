// Package storage persists devices, sessions, events, and interfaces in SQLite.
package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/network"
	"github.com/koaleygroup/nethra/internal/presence"

	_ "modernc.org/sqlite"
)

const pendingLimit = 128

// Classification is optional identity evidence stored with a device.
type Classification struct {
	Vendor     string
	Type       string
	Confidence float64
	Manual     bool
	Known      bool
}

// Store is the local inventory database.
type Store struct {
	db      *sql.DB
	path    string
	mu      sync.Mutex
	seq     int64
	pending []batch
}

type batch struct {
	Device   presence.Device
	Sessions []presence.Session
	Events   []events.Event
	Class    Classification
}

// Open creates the database file, enables WAL and foreign keys, and migrates.
func Open(path string) (*Store, error) {
	resolved, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	dsn := "file:" + resolved + "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, path: resolved}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	if err := store.loadSpill(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

// Backup copies the database with SQLite VACUUM INTO, which uses the online
// backup API and can run while the daemon is writing.
func (s *Store) Backup(dest string) error {
	if s == nil {
		return errors.New("database is not open")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	_ = os.Remove(dest)
	escaped := strings.ReplaceAll(dest, "'", "''")
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`VACUUM INTO '` + escaped + `'`)
	if err != nil {
		return fmt.Errorf("backup database: %w", err)
	}
	return nil
}

// Close releases the database.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Path returns the database file.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *Store) migrate() error {
	if _, err := s.db.Exec(schemaV1); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	var version int
	err := s.db.QueryRow(`SELECT version FROM schema_migrations WHERE version = 1`).Scan(&version)
	if err == sql.ErrNoRows {
		_, err = s.db.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES (1, ?)`, formatTime(time.Now().UTC()))
	}
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	err = s.db.QueryRow(`SELECT version FROM schema_migrations WHERE version = 2`).Scan(&version)
	if err == sql.ErrNoRows {
		if _, err = s.db.Exec(schemaV2); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
		_, err = s.db.Exec(`INSERT INTO schema_migrations(version, applied_at) VALUES (2, ?)`, formatTime(time.Now().UTC()))
	}
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

// Load returns devices and sessions for a presence restore.
func (s *Store) Load() ([]presence.Device, []presence.Session, error) {
	if s == nil {
		return nil, nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, primary_mac, hostname, state, first_seen, last_seen, last_online, last_offline FROM devices WHERE merged_into = ''`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var devices []presence.Device
	for rows.Next() {
		var device presence.Device
		var first, last, online, offline sql.NullString
		if err := rows.Scan(&device.ID, &device.MAC, &device.Hostname, &device.State, &first, &last, &online, &offline); err != nil {
			return nil, nil, err
		}
		device.FirstSeen = parseTime(first.String)
		device.LastSeen = parseTime(last.String)
		device.LastOnline = parseTime(online.String)
		device.LastOffline = parseTime(offline.String)
		devices = append(devices, device)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows.Close()
	for i := range devices {
		ips, err := s.addresses(devices[i].ID)
		if err != nil {
			return nil, nil, err
		}
		devices[i].IPs = ips
	}
	sessions, err := s.sessions()
	return devices, sessions, err
}

func (s *Store) addresses(deviceID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT ip_address FROM device_addresses WHERE device_id = ? ORDER BY first_seen`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ips []string
	for rows.Next() {
		var ip string
		if err := rows.Scan(&ip); err != nil {
			return nil, err
		}
		ips = append(ips, ip)
	}
	return ips, rows.Err()
}

func (s *Store) sessions() ([]presence.Session, error) {
	rows, err := s.db.Query(`SELECT id, device_id, connected_at, disconnected_at FROM presence_sessions ORDER BY connected_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []presence.Session
	for rows.Next() {
		var session presence.Session
		var connected string
		var disconnected sql.NullString
		if err := rows.Scan(&session.ID, &session.DeviceID, &connected, &disconnected); err != nil {
			return nil, err
		}
		session.ConnectedAt = parseTime(connected)
		session.DisconnectedAt = parseTime(disconnected.String)
		sessions = append(sessions, session)
	}
	return sessions, rows.Err()
}

// SaveDevice writes one device, its sessions, and the new presence events.
// A failed write stays queued and is retried on the next call. The queue
// spills to a file beside the database instead of dropping events.
func (s *Store) SaveDevice(device presence.Device, sessions []presence.Session, raw []presence.Event, class Classification) ([]events.Event, error) {
	if s == nil || device.ID == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recoverSpill()
	item := batch{Device: device, Sessions: append([]presence.Session(nil), sessions...), Class: class}
	for _, event := range raw {
		item.Events = append(item.Events, s.number(events.Event{
			Type: event.Type, DeviceID: event.DeviceID, Timestamp: event.At.UTC(), Metadata: event.Metadata,
		}))
	}
	item.Events = append(item.Events, s.identityEvents(device.ID, class)...)
	s.pending = append(s.pending, item)
	flushed := append([]batch(nil), s.pending...)
	if err := s.flush(); err != nil {
		if len(s.pending) > pendingLimit {
			if spillErr := s.spill(); spillErr != nil {
				return nil, err
			}
		}
		return nil, err
	}
	var out []events.Event
	for _, saved := range flushed {
		out = append(out, saved.Events...)
	}
	return out, nil
}

// SyncInterfaces updates the interface table and returns added, removed, and
// state-change events.
func (s *Store) SyncInterfaces(snap network.Snapshot) ([]events.Event, error) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := map[string]network.Interface{}
	for _, iface := range snap.Interfaces {
		current[iface.Name] = iface
	}
	rows, err := s.db.Query(`SELECT name, mac_address, is_active FROM network_interfaces`)
	if err != nil {
		return nil, err
	}
	type previous struct {
		mac    string
		active bool
	}
	known := map[string]previous{}
	for rows.Next() {
		var name, mac string
		var active bool
		if err := rows.Scan(&name, &mac, &active); err != nil {
			rows.Close()
			return nil, err
		}
		known[name] = previous{mac: mac, active: active}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	now := snap.TakenAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	var emitted []events.Event
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for name, iface := range current {
		prev, ok := known[name]
		if !ok {
			emitted = append(emitted, s.number(events.Event{
				Type: "network.interface_added", Timestamp: now,
				Metadata: map[string]string{"name": name, "mac": iface.MAC},
			}))
		} else if !prev.active || prev.mac != iface.MAC {
			emitted = append(emitted, s.number(events.Event{
				Type: "network.interface_state_changed", Timestamp: now,
				Metadata: map[string]string{"name": name, "mac": iface.MAC, "active": "true"},
			}))
		}
		if _, err := tx.Exec(`
INSERT INTO network_interfaces(id, name, mac_address, is_active, last_seen, created_at, updated_at)
VALUES (?, ?, ?, 1, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET mac_address = excluded.mac_address, is_active = 1, last_seen = excluded.last_seen, updated_at = excluded.updated_at`,
			name, name, iface.MAC, formatTime(now), formatTime(now), formatTime(now)); err != nil {
			return nil, err
		}
	}
	for name, prev := range known {
		if _, ok := current[name]; ok || !prev.active {
			continue
		}
		emitted = append(emitted, s.number(events.Event{
			Type: "network.interface_removed", Timestamp: now,
			Metadata: map[string]string{"name": name, "mac": prev.mac},
		}))
		if _, err := tx.Exec(`UPDATE network_interfaces SET is_active = 0, updated_at = ? WHERE id = ?`, formatTime(now), name); err != nil {
			return nil, err
		}
	}
	for _, event := range emitted {
		if err := insertEvent(tx, event); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return emitted, nil
}

func (s *Store) identityEvents(deviceID string, class Classification) []events.Event {
	if !class.Known {
		return nil
	}
	var vendor, kind string
	var confidence float64
	var manual int
	err := s.db.QueryRow(`SELECT COALESCE(vendor, ''), device_type, confidence, is_manually_classified FROM devices WHERE id = ?`, deviceID).
		Scan(&vendor, &kind, &confidence, &manual)
	if err != nil && err != sql.ErrNoRows {
		return nil
	}
	now := time.Now().UTC()
	var out []events.Event
	if class.Vendor != "" && class.Vendor != vendor {
		out = append(out, s.number(events.Event{
			Type: "device.vendor_identified", DeviceID: deviceID, Timestamp: now,
			Metadata: map[string]string{"vendor": class.Vendor},
		}))
	}
	if class.Type != "" && class.Type != "unknown" && (class.Type != kind || class.Confidence != confidence) {
		eventType := "device.type_identified"
		if class.Manual {
			eventType = "device.classification_updated"
		}
		out = append(out, s.number(events.Event{
			Type: eventType, DeviceID: deviceID, Timestamp: now,
			Metadata: map[string]string{"type": class.Type, "confidence": fmt.Sprintf("%.2f", class.Confidence)},
		}))
	}
	return out
}

func (s *Store) flush() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, item := range s.pending {
		if err := writeDevice(tx, item); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.pending = nil
	os.Remove(s.spillPath())
	return nil
}

func writeDevice(tx *sql.Tx, item batch) error {
	device := item.Device
	now := device.LastSeen
	if now.IsZero() {
		now = time.Now().UTC()
	}
	online := device.State == presence.StateOnline || device.State == presence.StateSuspected
	vendor := item.Class.Vendor
	kind := item.Class.Type
	if kind == "" {
		kind = "unknown"
	}
	_, err := tx.Exec(`
INSERT INTO devices(
    id, primary_mac, hostname, vendor, device_type, confidence, state,
    first_seen, last_seen, last_online, last_offline, is_online, is_manually_classified, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    primary_mac = excluded.primary_mac,
    hostname = excluded.hostname,
    vendor = CASE WHEN excluded.vendor = '' THEN devices.vendor ELSE excluded.vendor END,
    device_type = CASE WHEN excluded.device_type = 'unknown' THEN devices.device_type ELSE excluded.device_type END,
    confidence = CASE WHEN excluded.device_type = 'unknown' THEN devices.confidence ELSE excluded.confidence END,
    state = excluded.state,
    last_seen = excluded.last_seen,
    last_online = excluded.last_online,
    last_offline = excluded.last_offline,
    is_online = excluded.is_online,
    is_manually_classified = CASE WHEN excluded.is_manually_classified THEN 1 ELSE devices.is_manually_classified END,
    updated_at = excluded.updated_at`,
		device.ID, device.MAC, device.Hostname, vendor, kind, item.Class.Confidence, device.State,
		formatTime(device.FirstSeen), formatTime(now), nullTime(device.LastOnline), nullTime(device.LastOffline),
		online, item.Class.Manual, formatTime(device.FirstSeen), formatTime(now),
	)
	if err != nil {
		return err
	}
	for _, ip := range device.IPs {
		family := 4
		if parsed := net.ParseIP(ip); parsed != nil && parsed.To4() == nil {
			family = 6
		}
		if _, err := tx.Exec(`
INSERT INTO device_addresses(id, device_id, interface_name, ip_address, mac_address, address_family, first_seen, last_seen)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET interface_name = excluded.interface_name, mac_address = excluded.mac_address, last_seen = excluded.last_seen`,
			device.ID+"/"+ip, device.ID, device.Interface, ip, device.MAC, family, formatTime(device.FirstSeen), formatTime(now)); err != nil {
			return err
		}
	}
	for _, session := range item.Sessions {
		if _, err := tx.Exec(`
INSERT INTO presence_sessions(id, device_id, connected_at, disconnected_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET disconnected_at = excluded.disconnected_at`,
			session.ID, session.DeviceID, formatTime(session.ConnectedAt), nullTime(session.DisconnectedAt)); err != nil {
			return err
		}
	}
	for _, event := range item.Events {
		if err := insertEvent(tx, event); err != nil {
			return err
		}
	}
	return nil
}

func insertEvent(tx *sql.Tx, event events.Event) error {
	var meta any
	if len(event.Metadata) > 0 {
		encoded, err := json.Marshal(event.Metadata)
		if err != nil {
			return err
		}
		meta = string(encoded)
	}
	var device any
	if event.DeviceID != "" {
		device = event.DeviceID
	}
	_, err := tx.Exec(`INSERT INTO device_events(id, device_id, event_type, timestamp, metadata) VALUES (?, ?, ?, ?, ?)
ON CONFLICT(id) DO NOTHING`, event.ID, device, event.Type, formatTime(event.Timestamp), meta)
	return err
}

func (s *Store) number(event events.Event) events.Event {
	if event.ID == "" {
		s.seq++
		event.ID = fmt.Sprintf("evt_%d_%d", time.Now().UTC().UnixNano(), s.seq)
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	return event
}

func (s *Store) spillPath() string { return s.path + ".spill" }

func (s *Store) spill() error {
	encoded, err := json.Marshal(s.pending)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.spillPath(), encoded, 0o600); err != nil {
		return err
	}
	s.pending = nil
	return nil
}

func (s *Store) loadSpill() error {
	s.recoverSpill()
	if len(s.pending) == 0 {
		return nil
	}
	if err := s.flush(); err != nil {
		return nil
	}
	return nil
}

func (s *Store) recoverSpill() {
	if len(s.pending) > 0 {
		return
	}
	encoded, err := os.ReadFile(s.spillPath())
	if err != nil {
		return
	}
	var pending []batch
	if err := json.Unmarshal(encoded, &pending); err != nil {
		return
	}
	s.pending = pending
}

func formatTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}

func nullTime(at time.Time) any {
	if at.IsZero() {
		return nil
	}
	return formatTime(at)
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
