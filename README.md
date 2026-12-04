# Nethra

**Know what's connected. Know when it connects.**

Nethra is a lightweight, self-hosted network discovery and monitoring daemon written in Go. It automatically discovers devices on your local network, identifies their manufacturers and device types, and tracks their presence over time.

## Features

- **Network Discovery** - Discover devices across local network interfaces.
- **Device Identification** - Identify manufacturers, hostnames, and device types.
- **Presence Tracking** - Track when devices join, leave, and reconnect.
- **Connection History** - Maintain first-seen, last-seen, and connection session records.
- **Real-time Events** - Stream network events through Server-Sent Events (SSE).
- **REST API** - Access device inventory and network statistics.
- **Persistent Storage** - SQLite-backed device and event history.
- **Self-hosted** - Runs locally without cloud dependencies.

## Architecture

Nethra uses a modular, event-driven architecture.

```text
Network Discovery
       |
       v
Device Identification
       |
       v
Presence Tracking
       |
       v
Event Processing
       |
       v
SQLite Storage
       |
       v
REST API / SSE
```

## Technology Stack

- **Language:** Go
- **Database:** SQLite
- **Discovery:** ARP, ICMP, mDNS, IPv6 Neighbor Discovery
- **API:** REST
- **Events:** Server-Sent Events (SSE)
- **Deployment:** Linux daemon

## Getting Started

*Installation and configuration instructions are coming soon.*

### Programs

| Program | Role |
|---|---|
| `nethra-agent` | Continuous discovery. No HTTP server. |
| `nethrad` | The same agent, plus a pid file and an optional HTTP listener. |
| `nethra` | Print a snapshot of this machine, or query a running daemon. |

```bash
# One snapshot of this machine
nethra scan

# Continuous headless agent
nethra-agent

# Daemon in the foreground
nethrad run

# Process status from the pid file
nethrad status
```

Device queries, HTTP, and the central hub are still interfaces. Discovery of hosts on the LAN comes next.

## Project Status

<details>
<summary>Development roadmap</summary>

- [ ] Network interface detection
- [ ] Local subnet discovery
- [ ] ARP-based device discovery
- [ ] Device inventory and identification
- [ ] Online/offline presence tracking
- [ ] Connection session history
- [ ] SQLite persistence
- [ ] mDNS discovery
- [ ] REST API
- [ ] SSE event streaming
- [ ] CLI
- [ ] Linux systemd integration
- [ ] Dashboard

</details>

Nethra is under active development. Features and interfaces are subject to change.

## License

MIT License.
