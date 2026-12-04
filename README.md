# Netwatch

**Know what's connected. Know when it connects.**

Netwatch is a lightweight, self-hosted network discovery and monitoring daemon written in Go. It automatically discovers devices on your local network, identifies their manufacturers and device types, and tracks their presence over time.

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

Netwatch uses a modular, event-driven architecture.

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

### Planned usage

```bash
# Start Netwatch
netwatch start

# List discovered devices
netwatch devices

# Show network events
netwatch events

# Display daemon status
netwatch status
```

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

Netwatch is under active development. Features and interfaces are subject to change.

## License

MIT License.
