# Docker

Use host networking so ARP and neighbor discovery see the LAN. Add `CAP_NET_RAW`. Do not run a privileged container.

## Single container (`serve`)

```bash
docker run --network host --cap-add NET_RAW \
  -v /etc/nethra:/etc/nethra:ro \
  -v nethra-data:/var/lib/nethra \
  nethra serve --config /etc/nethra/config.yaml
```

## Compose (hub + agent)

Repo files:

- `docker-compose.yml`
- `.env.example`
- `configs/docker/hub.yaml`
- `configs/docker/agent.yaml`

### Setup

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

```bash
docker compose logs -f hub agent
docker compose down
```

### Notes

- Both services use `network_mode: host` (no Compose `ports:` mapping).
- Hub bind: `NETHRA_HUB_HOST:NETHRA_HUB_PORT` (default `0.0.0.0:8788`).
- Hub dashboard auth uses username/password sessions.
- Agent push keys authorize only `register`, `heartbeat`, and `push`.
- Environment variables override YAML.

### Port overrides (`.env`)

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
