package metrics

import (
	"fmt"
	"strings"
	"time"
)

// PromText renders the same counters status reports, in Prometheus text format.
func PromText(role string, devices, online, offline, events, cycles, observations, dbErrors, sse int, lastCycle time.Duration, queue int64) string {
	role = sanitizeLabel(role)
	var b strings.Builder
	gauge(&b, "nethra_devices", "Devices in the inventory.", role, devices)
	gauge(&b, "nethra_devices_online", "Devices currently online.", role, online)
	gauge(&b, "nethra_devices_offline", "Devices currently offline.", role, offline)
	gauge(&b, "nethra_events", "Stored events.", role, events)
	gauge(&b, "nethra_discovery_cycles", "Completed interface snapshots.", role, cycles)
	fmt.Fprintf(&b, "# HELP nethra_discovery_last_cycle_seconds Duration of the last interface snapshot.\n# TYPE nethra_discovery_last_cycle_seconds gauge\nnethra_discovery_last_cycle_seconds{role=%q} %g\n", role, lastCycle.Seconds())
	gauge(&b, "nethra_observations", "Accepted device observations.", role, observations)
	gauge(&b, "nethra_database_errors", "Failed inventory writes.", role, dbErrors)
	gauge(&b, "nethra_sse_clients", "Connected event streams.", role, sse)
	fmt.Fprintf(&b, "# HELP nethra_queue_dropped Observations dropped because the discovery queue was full.\n# TYPE nethra_queue_dropped counter\nnethra_queue_dropped{role=%q} %d\n", role, queue)
	return b.String()
}

func gauge(b *strings.Builder, name, help, role string, value int) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n%s{role=%q} %d\n", name, help, name, name, role, value)
}

func sanitizeLabel(role string) string {
	role = strings.TrimSpace(role)
	if role == "" {
		return "nethra"
	}
	for _, r := range role {
		if r < 'a' || r > 'z' {
			return "nethra"
		}
	}
	return role
}
