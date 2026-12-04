// Package uplink is the agent-side client for nethra-hub.
//
// Run stays off the discovery path. When the hub cannot be reached the
// client retries on its own and local discovery continues.
package uplink

import (
	"context"

	"github.com/koaleygroup/nethra/internal/hub"
)

// Client maintains the connection to a hub.
// Run returns when ctx is cancelled or the client gives up.
type Client interface {
	Run(ctx context.Context) error
}

// Announcer publishes this agent's identity and networks.
type Announcer interface {
	Announce(ctx context.Context, reg hub.Registration) error
}
