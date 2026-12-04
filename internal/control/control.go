// Package control is the local query API used by the nethra CLI.
//
// The daemon keeps this available when the HTTP listener is off.
// The CLI uses a Unix socket in that case, and HTTP when the listener is on.
// Both clients implement Querier, so query commands stay the same.
package control

import "context"

// Server accepts local query connections.
// Serve returns when ctx is cancelled or the listener fails.
type Server interface {
	Serve(ctx context.Context) error
}

// Status is a process summary. Inventory queries will extend Querier later.
type Status struct {
	Role    string
	Version string
}

// Querier reads daemon state for the nethra CLI.
type Querier interface {
	Status(ctx context.Context) (Status, error)
}
