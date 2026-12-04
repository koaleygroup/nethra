package storage

import (
	"github.com/koaleygroup/nethra/internal/model"
)

// Topology groups current devices by the interface recorded on an address.
// A device seen on two interfaces appears in both groups.
func (s *Store) Topology() ([]model.TopologyGroup, error) {
	if s == nil {
		return []model.TopologyGroup{}, nil
	}
	devices, err := s.ListDevices(model.DeviceFilter{Limit: 1000})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	order := []string{}
	grouped := map[string][]model.Device{}
	for _, device := range devices {
		names, err := s.interfaceNames(device.ID)
		if err != nil {
			return nil, err
		}
		if len(names) == 0 {
			names = []string{"unassigned"}
		}
		for _, name := range names {
			if _, ok := grouped[name]; !ok {
				order = append(order, name)
			}
			grouped[name] = append(grouped[name], device)
		}
	}
	out := make([]model.TopologyGroup, 0, len(order))
	for _, name := range order {
		out = append(out, model.TopologyGroup{Name: name, Devices: grouped[name]})
	}
	return out, nil
}

func (s *Store) interfaceNames(deviceID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT DISTINCT COALESCE(interface_name, '') FROM device_addresses WHERE device_id = ? ORDER BY 1`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if name == "" {
			name = "unassigned"
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// Activity counts stored events by type.
func (s *Store) Activity() ([]model.ActivityCount, error) {
	if s == nil {
		return []model.ActivityCount{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT event_type, COUNT(*) FROM device_events GROUP BY event_type ORDER BY COUNT(*) DESC, event_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ActivityCount{}
	for rows.Next() {
		var item model.ActivityCount
		if err := rows.Scan(&item.Type, &item.Count); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
