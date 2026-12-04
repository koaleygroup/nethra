// Package hub is the shared vocabulary for nethra-hub.
//
// The hub is a separate process in this repository. Agents register with it
// across networks. Each agent keeps its own inventory and keeps discovering
// while the hub is unreachable. The hub catches up after the link returns.
package hub

import "time"

// Agent is one nethra-agent or nethrad process.
type Agent struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Version string    `json:"version,omitempty"`
	SeenAt  time.Time `json:"seen_at,omitempty"`
}

// Registration is the announcement an agent sends when it connects.
type Registration struct {
	Agent    Agent    `json:"agent"`
	Networks []string `json:"networks"`
}
