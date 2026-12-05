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
- **Discovery:** ARP, ICMP, mDNS, IPv6 Neighbor Discovery, and optional DHCP lease files
- **Notifications:** optional webhook and Telegram, off unless configured
- **Metrics:** `GET /metrics` on `nethra serve` and `nethra hub` when HTTP is enabled
- **Hub database:** SQLite by default. Set `hub.driver` to `postgres` and `hub.dsn` to store the hub copy in PostgreSQL. Agents stay on SQLite.
- **Topology:** `GET /api/v1/topology` groups devices by interface. On the hub, groups are agents. `GET /api/v1/reports/activity` counts events by type. The admin UI shows both on the Topology page.
- **API:** REST
- **Events:** Server-Sent Events (SSE)
- **Deployment:** Linux daemon

## Getting Started

```bash
make build
./bin/nethra scan
./bin/nethra agent
./bin/nethra serve
```

CI builds a Linux amd64 zip on `main`/`master` and on `v*` tags. Tag pushes also publish a GitHub Release. The zip contains the `nethra` binary, `README.md`, `LICENSE`, `.env.example`, and `configs/` samples. Locally: `make dist`.

Copy `configs/config.example.yaml` to `./config.yaml`, `./configs/config.yaml`, or `/etc/nethra/config.yaml`. Empty `storage.path` uses `/var/lib/nethra/nethra.db` when that directory is writable, otherwise `$XDG_DATA_HOME/nethra/nethra.db`.

### Commands

| Command | Role |
|---|---|
| `nethra scan\|devices\|…` | Print a snapshot of this machine, or query a running serve process or hub. |
| `nethra agent` | Continuous discovery. No HTTP server and no control socket. |
| `nethra serve` | Discovery plus a pid file, a Unix control socket, and a local web UI (HTTP on by default). |
| `nethra hub` | Store a copy of many agents. Agents keep discovering while the hub is down. |

```bash
nethra scan
nethra scan --output json
nethra devices
nethra device show aa:bb:cc:dd:ee:ff
nethra events
nethra status
nethra scan --daemon
nethra --hub http://127.0.0.1:8788 devices

nethra agent
nethra serve
nethra serve status
nethra serve backup /var/backups/nethra.db
nethra hub
```

`nethra` query commands use the serve HTTP listener when `api.enabled` is true and the control socket otherwise. A non-loopback serve HTTP bind requires `api.token`. `nethra agent` never listens.

When HTTP is enabled, `nethra serve` and `nethra hub` serve the admin UI at `/`. On the hub, sign in with a dashboard user; provision agents there and mint push-only API keys. On `nethra serve`, loopback binds need no login or token; paste `api.token` into the Token field when the listener is not on loopback.

ARP sweeps need `CAP_NET_RAW`. Without it, neighbor-table discovery still runs and the sweep is reported as a warning.

### systemd

`deploy/nethra.service` is a `Type=simple` unit. It keeps `CAP_NET_RAW`, writes state under `/var/lib/nethra` (`StateDirectory=nethra`), and logs to the journal. It does not fork.

### Docker

Run with the host network so ARP and neighbor discovery see the LAN. Add `CAP_NET_RAW`. Do not use a privileged container.

```bash
docker run --network host --cap-add NET_RAW \
  -v /etc/nethra:/etc/nethra:ro \
  -v nethra-data:/var/lib/nethra \
  nethra serve --config /etc/nethra/config.yaml
```

### Docker Compose (hub + agent)

Use the provided compose stack for continuous monitoring with a central hub and one local agent.

Files:

- `docker-compose.yml`
- `.env.example`
- `configs/docker/hub.yaml`
- `configs/docker/agent.yaml`

Setup:

```bash
cp .env.example .env
# edit bootstrap admin password / host / port
docker compose up --build -d hub
```

1. Open `http://127.0.0.1:8788/` and sign in with the bootstrap admin.
2. On **Agents**, register an agent (`name`, location/room, description, optional stable id).
3. Copy the one-time push API key.
4. Put the key and matching agent id in `.env`:

```bash
NETHRA_UPLINK_AGENT_ID=home-agent-1
NETHRA_UPLINK_TOKEN=nethra_...
```

5. Start the agent:

```bash
docker compose up -d agent
```

Stop:

```bash
docker compose down
```

Watch logs:

```bash
docker compose logs -f hub agent
```

Notes:

- Both containers use `network_mode: host` so discovery reaches your LAN.
- There is no Compose `ports:` mapping. With host networking, the hub binds
  directly on the host at `NETHRA_HUB_HOST:NETHRA_HUB_PORT`
  (default `0.0.0.0:8788`).
- Both containers add `CAP_NET_RAW` for ARP and related discovery probes.
- Hub dashboard auth uses username/password sessions (`NETHRA_HUB_BOOTSTRAP_*` creates the first admin).
- Agent push keys authenticate only `register`, `heartbeat`, and `push`.
- Env vars beat YAML. Compose passes the `NETHRA_*` values from `.env`.

Port / bind overrides (`.env`):

```bash
# Local-only hub
NETHRA_HUB_HOST=127.0.0.1
NETHRA_HUB_PORT=8788
NETHRA_UPLINK_URL=http://127.0.0.1:8788

# LAN-exposed hub on a custom port
NETHRA_HUB_HOST=0.0.0.0
NETHRA_HUB_PORT=8789
NETHRA_UPLINK_URL=http://127.0.0.1:8789
```

```bash
docker compose up -d --build
```

---

> Nethra is under active development. Features and interfaces are subject to change.

## License

MIT License.
