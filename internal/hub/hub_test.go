package hub

import (
	"encoding/json"
	"testing"
	"time"
)

func TestRegistrationRoundTrip(t *testing.T) {
	in := Registration{
		Agent: Agent{
			ID:      "agent-1",
			Name:    "home",
			Version: "dev",
			SeenAt:  time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC),
		},
		Networks: []string{"192.168.1.0/24"},
	}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Registration
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.Agent.ID != in.Agent.ID || out.Agent.Name != in.Agent.Name || out.Agent.Version != in.Agent.Version {
		t.Fatalf("agent = %+v", out.Agent)
	}
	if !out.Agent.SeenAt.Equal(in.Agent.SeenAt) {
		t.Fatalf("seen_at = %s", out.Agent.SeenAt)
	}
	if len(out.Networks) != 1 || out.Networks[0] != "192.168.1.0/24" {
		t.Fatalf("networks = %v", out.Networks)
	}
}
