// Package api is the optional HTTP listener.
//
// nethrad starts a Server when API serving is enabled. nethra-agent does not.
// A nil server leaves discovery running with HTTP off, which is how an agent
// hands the UI to nethra-hub instead of serving one on the LAN.
package api

import "context"

// Server serves the local HTTP API and the SSE stream.
// Serve returns when ctx is cancelled or the listener fails.
type Server interface {
	Serve(ctx context.Context) error
}
