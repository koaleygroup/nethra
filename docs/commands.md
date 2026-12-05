# Commands

All modes live in one binary: `nethra`.

## CLI

Print a local snapshot or query a running `serve` process / hub:

```bash
nethra scan
nethra scan --output json
nethra scan --repeat 2 --interval 30s
nethra scan --daemon          # ask a running serve process to refresh
nethra devices
nethra devices --online
nethra device show aa:bb:cc:dd:ee:ff
nethra events
nethra interfaces
nethra status
nethra --hub http://127.0.0.1:8788 devices
nethra config validate
nethra version
```

Query commands use the serve HTTP listener when `api.enabled` is true, otherwise the local control socket. A non-loopback HTTP bind requires `api.token`.

## `nethra agent`

Headless continuous discovery. No HTTP listener and no control socket. Point `uplink` at a hub when you want a central copy; discovery keeps running if the hub is down.

```bash
nethra agent --config /etc/nethra/config.yaml
nethra agent --once
```

## `nethra serve`

Local discovery plus a web UI. HTTP is **on by default**.

```bash
nethra serve
nethra serve --config /etc/nethra/config.yaml
nethra serve status
nethra serve stop
nethra serve backup /var/backups/nethra.db
```

Open `http://127.0.0.1:8787/` (default). Loopback binds need no login or token. A non-loopback bind requires `api.token` (paste it into the Token field in the UI).

## `nethra hub`

Stores a copy of each agent's devices and events. Provision agents in the UI and mint push-only API keys.

```bash
nethra hub --config /etc/nethra/config.yaml
```

Default listen address comes from `hub.host` / `hub.port` (example: `127.0.0.1:8788`). Sign in with a dashboard user. Bootstrap the first admin with `hub.bootstrap_user` / `hub.bootstrap_password` (or the matching `NETHRA_HUB_BOOTSTRAP_*` env vars) when the user table is empty.

## Metrics

When HTTP is enabled, `GET /metrics` is available on both `serve` and `hub`.
