package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/model"
)

// ListDevices returns a filtered page of devices.
func (s *Store) ListDevices(filter model.DeviceFilter) ([]model.Device, error) {
	if s == nil {
		return nil, nil
	}
	limit, offset := model.Page(filter.Limit, filter.Offset)
	var where []string
	var args []any
	if filter.Online != nil {
		where = append(where, "d.is_online = ?")
		if *filter.Online {
			args = append(args, 1)
		} else {
			args = append(args, 0)
		}
	}
	if filter.Type != "" {
		where = append(where, "d.device_type = ?")
		args = append(args, filter.Type)
	}
	if filter.Vendor != "" {
		where = append(where, "d.vendor = ?")
		args = append(args, filter.Vendor)
	}
	if filter.Hostname != "" {
		where = append(where, "d.hostname LIKE ?")
		args = append(args, "%"+filter.Hostname+"%")
	}
	if filter.IP != "" {
		where = append(where, "EXISTS (SELECT 1 FROM device_addresses a WHERE a.device_id = d.id AND a.ip_address = ?)")
		args = append(args, filter.IP)
	}
	where = append(where, "d.merged_into = ''")
	query := `SELECT ` + deviceColumns + ` FROM devices d`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY d.last_seen DESC LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var devices []model.Device
	for rows.Next() {
		device, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, device)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range devices {
		ips, err := s.addresses(devices[i].ID)
		if err != nil {
			return nil, err
		}
		devices[i].IPs = ips
	}
	return devices, nil
}

// GetDevice returns one device.
func (s *Store) GetDevice(id string) (model.Device, error) {
	if s == nil || id == "" {
		return model.Device{}, model.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT `+deviceColumns+` FROM devices WHERE id = ?`, id)
	if err != nil {
		return model.Device{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return model.Device{}, model.ErrNotFound
	}
	device, err := scanDevice(rows)
	if err != nil {
		return model.Device{}, err
	}
	if err := rows.Close(); err != nil {
		return model.Device{}, err
	}
	ips, err := s.addresses(device.ID)
	if err != nil {
		return model.Device{}, err
	}
	device.IPs = ips
	return device, nil
}

// ListSessions returns presence sessions for a device.
func (s *Store) ListSessions(deviceID string) ([]model.Session, error) {
	if s == nil {
		return nil, nil
	}
	if _, err := s.GetDevice(deviceID); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, device_id, connected_at, disconnected_at FROM presence_sessions WHERE device_id = ? ORDER BY connected_at`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var sessions []model.Session
	for rows.Next() {
		var session model.Session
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

// ListEvents returns a page of events. AfterID resumes just after that event.
func (s *Store) ListEvents(filter model.EventFilter) ([]model.Event, error) {
	if s == nil {
		return nil, nil
	}
	limit, offset := model.Page(filter.Limit, filter.Offset)
	var where []string
	var args []any
	if filter.DeviceID != "" {
		where = append(where, "device_id = ?")
		args = append(args, filter.DeviceID)
	}
	if filter.Type != "" {
		where = append(where, "event_type = ?")
		args = append(args, filter.Type)
	}
	if filter.AfterID != "" {
		where = append(where, "rowid > COALESCE((SELECT rowid FROM device_events WHERE id = ?), 0)")
		args = append(args, filter.AfterID)
	}
	query := `SELECT id, COALESCE(device_id, ''), event_type, timestamp, metadata FROM device_events`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY rowid LIMIT ? OFFSET ?"
	args = append(args, limit, offset)
	s.mu.Lock()
	defer s.mu.Unlock()
	return queryEvents(s.db, query, args...)
}

// ListInterfaces returns recorded interfaces.
func (s *Store) ListInterfaces() ([]model.Interface, error) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT name, COALESCE(mac_address, ''), is_active, last_seen FROM network_interfaces ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Interface
	for rows.Next() {
		var iface model.Interface
		var seen sql.NullString
		var active int
		if err := rows.Scan(&iface.Name, &iface.MAC, &active, &seen); err != nil {
			return nil, err
		}
		iface.Active = active != 0
		iface.LastSeen = parseTime(seen.String)
		out = append(out, iface)
	}
	return out, rows.Err()
}

// Stats counts devices and events.
func (s *Store) Stats() (model.Stats, error) {
	if s == nil {
		return model.Stats{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var stats model.Stats
	err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(is_online), 0), COALESCE(SUM(CASE WHEN is_online = 0 THEN 1 ELSE 0 END), 0) FROM devices WHERE merged_into = ''`).Scan(&stats.Devices, &stats.Online, &stats.Offline)
	if err != nil {
		return stats, err
	}
	err = s.db.QueryRow(`SELECT COUNT(*) FROM device_events`).Scan(&stats.Events)
	return stats, err
}

// UpdateDevice applies an operator patch and records a classification event
// when the device type changes.
func (s *Store) UpdateDevice(id string, patch model.Patch) (model.Device, error) {
	if s == nil {
		return model.Device{}, model.ErrNotFound
	}
	if _, err := s.GetDevice(id); err != nil {
		return model.Device{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if patch.Hostname != nil {
		if _, err := s.db.Exec(`UPDATE devices SET hostname = ?, updated_at = ? WHERE id = ?`, *patch.Hostname, formatTime(time.Now().UTC()), id); err != nil {
			return model.Device{}, err
		}
	}
	if patch.DisplayName != nil {
		if _, err := s.db.Exec(`UPDATE devices SET display_name = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(*patch.DisplayName), formatTime(time.Now().UTC()), id); err != nil {
			return model.Device{}, err
		}
	}
	if patch.Aliases != nil {
		if _, err := s.db.Exec(`UPDATE devices SET aliases = ?, updated_at = ? WHERE id = ?`, joinAliases(*patch.Aliases), formatTime(time.Now().UTC()), id); err != nil {
			return model.Device{}, err
		}
	}
	if patch.Group != nil {
		if _, err := s.db.Exec(`UPDATE devices SET group_name = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(*patch.Group), formatTime(time.Now().UTC()), id); err != nil {
			return model.Device{}, err
		}
	}
	if patch.Type != nil {
		if _, err := s.db.Exec(`UPDATE devices SET device_type = ?, confidence = 1, is_manually_classified = 1, updated_at = ? WHERE id = ?`, *patch.Type, formatTime(time.Now().UTC()), id); err != nil {
			return model.Device{}, err
		}
		event := s.number(events.Event{
			Type: "device.classification_updated", DeviceID: id, Timestamp: time.Now().UTC(),
			Metadata: map[string]string{"type": *patch.Type, "confidence": "1.00"},
		})
		tx, err := s.db.Begin()
		if err != nil {
			return model.Device{}, err
		}
		if err := insertEvent(tx, event); err != nil {
			tx.Rollback()
			return model.Device{}, err
		}
		if err := tx.Commit(); err != nil {
			return model.Device{}, err
		}
	}
	rows, err := s.db.Query(`SELECT `+deviceColumns+` FROM devices WHERE id = ?`, id)
	if err != nil {
		return model.Device{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		return model.Device{}, model.ErrNotFound
	}
	device, err := scanDevice(rows)
	if err != nil {
		return model.Device{}, err
	}
	rows.Close()
	ips, err := s.addresses(id)
	if err != nil {
		return model.Device{}, err
	}
	device.IPs = ips
	return device, nil
}

// DeleteDevice removes a device and its dependent rows.
func (s *Store) DeleteDevice(id string) error {
	if s == nil {
		return model.ErrNotFound
	}
	if _, err := s.GetDevice(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{
		`DELETE FROM device_events WHERE device_id = ?`,
		`DELETE FROM presence_sessions WHERE device_id = ?`,
		`DELETE FROM device_addresses WHERE device_id = ?`,
		`DELETE FROM mac_merges WHERE device_id = ? OR mac = ?`,
		`DELETE FROM devices WHERE id = ?`,
	} {
		args := []any{id}
		if strings.Contains(query, "OR mac") {
			args = append(args, id)
		}
		if _, err := tx.Exec(query, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanDevice(rows *sql.Rows) (model.Device, error) {
	var device model.Device
	var confidence float64
	var online, manual int
	var first, last, onlineAt, offlineAt sql.NullString
	var aliases string
	err := rows.Scan(&device.ID, &device.MAC, &device.Hostname, &device.Vendor, &device.Type, &confidence, &device.State, &online, &first, &last, &onlineAt, &offlineAt, &manual, &device.DisplayName, &aliases, &device.Group, &device.MergedInto)
	if err != nil {
		return device, err
	}
	device.Confidence = confidence
	device.Online = online != 0
	device.Manual = manual != 0
	device.FirstSeen = parseTime(first.String)
	device.LastSeen = parseTime(last.String)
	device.LastOnline = parseTime(onlineAt.String)
	device.LastOffline = parseTime(offlineAt.String)
	device.Aliases = splitAliases(aliases)
	return device, nil
}

func queryEvents(db *sql.DB, query string, args ...any) ([]model.Event, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Event
	for rows.Next() {
		var event model.Event
		var stamp string
		var meta sql.NullString
		if err := rows.Scan(&event.ID, &event.DeviceID, &event.Type, &stamp, &meta); err != nil {
			return nil, err
		}
		event.Timestamp = parseTime(stamp)
		if meta.Valid && meta.String != "" {
			if err := json.Unmarshal([]byte(meta.String), &event.Metadata); err != nil {
				return nil, fmt.Errorf("event metadata: %w", err)
			}
		}
		out = append(out, event)
	}
	return out, rows.Err()
}
