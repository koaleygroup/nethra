package control

import (
	"context"

	"github.com/koaleygroup/nethra/internal/metrics"
	"github.com/koaleygroup/nethra/internal/model"
	"github.com/koaleygroup/nethra/internal/storage"
)

// Inventory serves Querier from the local database.
type Inventory struct {
	DB        *storage.Store
	Role      string
	Version   string
	OnRefresh func()
	Counters  *metrics.Counters
	Queue     func() int64
}

// Status reports the process and inventory counts.
func (inv *Inventory) Status(context.Context) (Status, error) {
	status := Status{Role: inv.Role, Version: inv.Version}
	if inv == nil || inv.DB == nil {
		return status, nil
	}
	stats, err := inv.DB.Stats()
	if err != nil {
		return status, err
	}
	status.Devices = stats.Devices
	status.Online = stats.Online
	status.Offline = stats.Offline
	status.Events = stats.Events
	if inv.Counters != nil {
		snap := inv.Counters.Snapshot()
		status.Cycles = snap.Cycles
		status.LastCycleMS = snap.LastCycle.Milliseconds()
		status.Observations = snap.Observations
		status.SSEClients = snap.SSEClients
		status.DatabaseErrors = snap.DatabaseErrors
	}
	if inv.Queue != nil {
		status.QueueDepth = inv.Queue()
	}
	return status, nil
}

// Devices lists a page of devices.
func (inv *Inventory) Devices(_ context.Context, filter model.DeviceFilter) ([]model.Device, error) {
	return inv.DB.ListDevices(filter)
}

// Device returns one device.
func (inv *Inventory) Device(_ context.Context, id string) (model.Device, error) {
	return inv.DB.GetDevice(id)
}

// History returns events for one device.
func (inv *Inventory) History(_ context.Context, id string, limit, offset int) ([]model.Event, error) {
	if _, err := inv.DB.GetDevice(id); err != nil {
		return nil, err
	}
	return inv.DB.ListEvents(model.EventFilter{DeviceID: id, Limit: limit, Offset: offset})
}

// Sessions returns presence sessions for one device.
func (inv *Inventory) Sessions(_ context.Context, id string) ([]model.Session, error) {
	return inv.DB.ListSessions(id)
}

// Events returns a page of events.
func (inv *Inventory) Events(_ context.Context, filter model.EventFilter) ([]model.Event, error) {
	return inv.DB.ListEvents(filter)
}

// Interfaces returns recorded interfaces.
func (inv *Inventory) Interfaces(context.Context) ([]model.Interface, error) {
	return inv.DB.ListInterfaces()
}

// Stats returns inventory counts.
func (inv *Inventory) Stats(context.Context) (model.Stats, error) {
	return inv.DB.Stats()
}

// Refresh asks the daemon to take another snapshot.
func (inv *Inventory) Refresh(context.Context) error {
	if inv != nil && inv.OnRefresh != nil {
		inv.OnRefresh()
	}
	return nil
}

// Update applies an operator patch.
func (inv *Inventory) Update(_ context.Context, id string, patch model.Patch) (model.Device, error) {
	return inv.DB.UpdateDevice(id, patch)
}

// Delete removes a device.
func (inv *Inventory) Delete(_ context.Context, id string) error {
	return inv.DB.DeleteDevice(id)
}

// Merge attaches one device MAC to another.
func (inv *Inventory) Merge(_ context.Context, fromID, intoID string) (model.Device, error) {
	return inv.DB.MergeDevices(fromID, intoID)
}

// Topology groups devices by interface.
func (inv *Inventory) Topology(context.Context) ([]model.TopologyGroup, error) {
	return inv.DB.Topology()
}

// Activity counts events by type.
func (inv *Inventory) Activity(context.Context) ([]model.ActivityCount, error) {
	return inv.DB.Activity()
}
