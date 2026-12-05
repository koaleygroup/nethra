// Package hub is the shared vocabulary for nethra-hub.
//
// The hub is a separate process in this repository. Operators provision agents
// in the admin UI, mint push-only API keys, and bind users to agents. Agents
// authenticate with those keys to announce themselves and push inventory.
package hub

import "time"

const (
	RoleAdmin = "admin"
	RoleUser  = "user"

	sessionCookie = "nethra_session"
	sessionTTL    = 7 * 24 * time.Hour
)

// Agent is one provisioned nethra-agent or nethrad process.
type Agent struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Version     string    `json:"version,omitempty"`
	Location    string    `json:"location,omitempty"`
	Description string    `json:"description,omitempty"`
	Networks    []string  `json:"networks,omitempty"`
	SeenAt      time.Time `json:"seen_at,omitempty"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
}

// Registration is the announcement an agent sends when it connects.
type Registration struct {
	Agent    Agent    `json:"agent"`
	Networks []string `json:"networks"`
}

// User is an admin-dashboard account.
type User struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

// AgentToken is a push-only credential metadata row (never includes plaintext).
type AgentToken struct {
	ID         string     `json:"id"`
	AgentID    string     `json:"agent_id"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// MintedToken is returned once when a push key is created or rotated.
type MintedToken struct {
	Token AgentToken `json:"token"`
	Key   string     `json:"key"`
}
