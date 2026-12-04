// Package control is the local query API used by the nethra CLI.
//
// The daemon keeps a Unix socket available when the HTTP listener is off.
// Both transports serve Querier.
package control

import (
	"context"

	"github.com/koaleygroup/nethra/internal/model"
)

// Server accepts local query connections.
// Serve returns when ctx is cancelled or the listener fails.
type Server interface {
	Serve(ctx context.Context) error
}

// Status is a process summary.
type Status struct {
	Role           string `json:"role"`
	Version        string `json:"version"`
	Devices        int    `json:"devices"`
	Online         int    `json:"online"`
	Offline        int    `json:"offline"`
	Cycles         int    `json:"cycles"`
	LastCycleMS    int64  `json:"last_cycle_ms"`
	Observations   int    `json:"observations"`
	Events         int    `json:"events"`
	QueueDepth     int64  `json:"queue_depth"`
	SSEClients     int    `json:"sse_clients"`
	DatabaseErrors int    `json:"database_errors"`
}

// Querier reads daemon state.
type Querier interface {
	Status(context.Context) (Status, error)
	Devices(context.Context, model.DeviceFilter) ([]model.Device, error)
	Device(context.Context, string) (model.Device, error)
	History(context.Context, string, int, int) ([]model.Event, error)
	Sessions(context.Context, string) ([]model.Session, error)
	Events(context.Context, model.EventFilter) ([]model.Event, error)
	Interfaces(context.Context) ([]model.Interface, error)
	Stats(context.Context) (model.Stats, error)
	Refresh(context.Context) error
	Update(context.Context, string, model.Patch) (model.Device, error)
	Delete(context.Context, string) error
	Merge(context.Context, string, string) (model.Device, error)
	Topology(context.Context) ([]model.TopologyGroup, error)
	Activity(context.Context) ([]model.ActivityCount, error)
}

// Request is one socket query.
type Request struct {
	Op     string             `json:"op"`
	ID     string             `json:"id,omitempty"`
	Filter model.DeviceFilter `json:"filter,omitempty"`
	Events model.EventFilter  `json:"events,omitempty"`
	Limit  int                `json:"limit,omitempty"`
	Offset int                `json:"offset,omitempty"`
	Patch  model.Patch        `json:"patch,omitempty"`
	Into   string             `json:"into,omitempty"`
}

// Response is one socket answer.
type Response struct {
	Error      string            `json:"error,omitempty"`
	Status     *Status           `json:"status,omitempty"`
	Devices    []model.Device    `json:"devices,omitempty"`
	Device     *model.Device     `json:"device,omitempty"`
	Events     []model.Event     `json:"events,omitempty"`
	Sessions   []model.Session   `json:"sessions,omitempty"`
	Interfaces []model.Interface `json:"interfaces,omitempty"`
	Stats      *model.Stats      `json:"stats,omitempty"`
}
