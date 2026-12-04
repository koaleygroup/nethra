// Package model is the read model shared by the socket, HTTP API, and CLI.
package model

import (
	"errors"
	"time"
)

// ErrNotFound is returned when a device id is unknown.
var ErrNotFound = errors.New("device not found")

// Device is one inventory row.
type Device struct {
	ID          string    `json:"id"`
	AgentID     string    `json:"agent_id,omitempty"`
	MAC         string    `json:"primary_mac"`
	Hostname    string    `json:"hostname,omitempty"`
	Vendor      string    `json:"vendor,omitempty"`
	Type        string    `json:"device_type"`
	Confidence  float64   `json:"confidence"`
	State       string    `json:"state"`
	Online      bool      `json:"is_online"`
	IPs         []string  `json:"ip_addresses,omitempty"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	LastOnline  time.Time `json:"last_online,omitempty"`
	LastOffline time.Time `json:"last_offline,omitempty"`
	Manual      bool      `json:"is_manually_classified"`
	DisplayName string    `json:"display_name,omitempty"`
	Aliases     []string  `json:"aliases,omitempty"`
	Group       string    `json:"group,omitempty"`
	MergedInto  string    `json:"merged_into,omitempty"`
}

// Session is one presence period.
type Session struct {
	ID             string    `json:"id"`
	DeviceID       string    `json:"device_id"`
	ConnectedAt    time.Time `json:"connected_at"`
	DisconnectedAt time.Time `json:"disconnected_at,omitempty"`
}

// Event is one stored change.
type Event struct {
	ID        string            `json:"id"`
	Type      string            `json:"type"`
	DeviceID  string            `json:"device_id,omitempty"`
	Timestamp time.Time         `json:"timestamp"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// Interface is one recorded network interface.
type Interface struct {
	Name     string    `json:"name"`
	MAC      string    `json:"mac_address,omitempty"`
	Active   bool      `json:"is_active"`
	LastSeen time.Time `json:"last_seen,omitempty"`
}

// Stats summarizes the inventory.
type Stats struct {
	Devices int `json:"devices"`
	Online  int `json:"online"`
	Offline int `json:"offline"`
	Events  int `json:"events"`
}

// DeviceFilter selects a page of devices.
type DeviceFilter struct {
	Online   *bool
	Type     string
	Vendor   string
	Hostname string
	IP       string
	Limit    int
	Offset   int
}

// TopologyGroup is the devices seen on one interface.
type TopologyGroup struct {
	Name    string   `json:"name"`
	Devices []Device `json:"devices"`
}

// ActivityCount is how many events share one type.
type ActivityCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// EventFilter selects a page of events.
type EventFilter struct {
	DeviceID string
	Type     string
	AfterID  string
	Limit    int
	Offset   int
}

// Patch updates operator-owned device fields.
type Patch struct {
	Hostname    *string `json:"hostname,omitempty"`
	Type        *string `json:"device_type,omitempty"`
	DisplayName *string `json:"display_name,omitempty"`
	Aliases     *string `json:"aliases,omitempty"`
	Group       *string `json:"group,omitempty"`
}

// Page bounds a list. Limit defaults to 100 and caps at 1000.
func Page(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
