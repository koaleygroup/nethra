package storage

import (
	"strings"
	"time"

	"github.com/koaleygroup/nethra/internal/events"
	"github.com/koaleygroup/nethra/internal/model"
)

const deviceColumns = `id, primary_mac, COALESCE(hostname, ''), COALESCE(vendor, ''), device_type, confidence, state, is_online, first_seen, last_seen, last_online, last_offline, is_manually_classified, COALESCE(display_name, ''), COALESCE(aliases, ''), COALESCE(group_name, ''), COALESCE(merged_into, '')`

// Canonical returns the device id that owns mac after a manual merge.
func (s *Store) Canonical(mac string) (string, bool) {
	if s == nil || mac == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var id string
	err := s.db.QueryRow(`SELECT device_id FROM mac_merges WHERE mac = ?`, mac).Scan(&id)
	if err != nil || id == "" || id == mac {
		return "", false
	}
	return id, true
}

// MergeDevices attaches fromID's MAC to intoID. Later sightings of the
// source MAC update the target device. The source row stays for history
// and is hidden from the device list.
func (s *Store) MergeDevices(fromID, intoID string) (model.Device, error) {
	if s == nil {
		return model.Device{}, model.ErrNotFound
	}
	if fromID == "" || intoID == "" || fromID == intoID {
		return model.Device{}, model.ErrNotFound
	}
	from, err := s.GetDevice(fromID)
	if err != nil {
		return model.Device{}, err
	}
	if _, err := s.GetDevice(intoID); err != nil {
		return model.Device{}, err
	}
	if from.MergedInto != "" {
		return model.Device{}, model.ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return model.Device{}, err
	}
	defer tx.Rollback()
	now := formatTime(time.Now().UTC())
	if _, err := tx.Exec(`INSERT INTO mac_merges(mac, device_id) VALUES (?, ?)
ON CONFLICT(mac) DO UPDATE SET device_id = excluded.device_id`, from.MAC, intoID); err != nil {
		return model.Device{}, err
	}
	if _, err := tx.Exec(`UPDATE devices SET merged_into = ?, updated_at = ? WHERE id = ?`, intoID, now, fromID); err != nil {
		return model.Device{}, err
	}
	rows, err := tx.Query(`SELECT ip_address, interface_name, mac_address, address_family, first_seen, last_seen FROM device_addresses WHERE device_id = ?`, fromID)
	if err != nil {
		return model.Device{}, err
	}
	type addr struct {
		ip, iface, mac, first, last string
		family                      int
	}
	var addrs []addr
	for rows.Next() {
		var item addr
		if err := rows.Scan(&item.ip, &item.iface, &item.mac, &item.family, &item.first, &item.last); err != nil {
			rows.Close()
			return model.Device{}, err
		}
		addrs = append(addrs, item)
	}
	rows.Close()
	for _, item := range addrs {
		var exists int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM device_addresses WHERE device_id = ? AND ip_address = ?`, intoID, item.ip).Scan(&exists); err != nil {
			return model.Device{}, err
		}
		if exists > 0 {
			if _, err := tx.Exec(`DELETE FROM device_addresses WHERE id = ?`, fromID+"/"+item.ip); err != nil {
				return model.Device{}, err
			}
			continue
		}
		if _, err := tx.Exec(`UPDATE device_addresses SET id = ?, device_id = ? WHERE id = ?`, intoID+"/"+item.ip, intoID, fromID+"/"+item.ip); err != nil {
			return model.Device{}, err
		}
	}
	if _, err := tx.Exec(`UPDATE presence_sessions SET device_id = ? WHERE device_id = ?`, intoID, fromID); err != nil {
		return model.Device{}, err
	}
	if _, err := tx.Exec(`UPDATE device_events SET device_id = ? WHERE device_id = ?`, intoID, fromID); err != nil {
		return model.Device{}, err
	}
	event := s.number(events.Event{
		Type: "device.merged", DeviceID: intoID, Timestamp: time.Now().UTC(),
		Metadata: map[string]string{"from": fromID, "to": intoID},
	})
	if err := insertEvent(tx, event); err != nil {
		return model.Device{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Device{}, err
	}
	s.mu.Unlock()
	device, err := s.GetDevice(intoID)
	s.mu.Lock()
	return device, err
}

func splitAliases(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func joinAliases(value string) string {
	return strings.Join(splitAliases(value), ",")
}
