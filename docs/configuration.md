# Configuration

Load order: **flags > environment (`NETHRA_*`) > YAML file > defaults**.

Search paths for the config file when `--config` is omitted:

1. `./config.yaml`
2. `./configs/config.yaml`
3. `/etc/nethra/config.yaml`

Start from [`configs/config.example.yaml`](https://github.com/koaleygroup/nethra/blob/main/configs/config.example.yaml).

## Storage

Empty `storage.path` uses `/var/lib/nethra/nethra.db` when that directory is writable, otherwise `$XDG_DATA_HOME/nethra/nethra.db` or `~/.local/share/nethra/nethra.db`.

## API (`nethra serve`)

| Setting | Notes |
|---|---|
| `api.enabled` | `serve` forces this on unless you pass `--http=false` |
| `api.host` / `api.port` | Default `127.0.0.1:8787` |
| `api.token` | Required when the host is not loopback |

## Uplink (`nethra agent`)

| Setting | Notes |
|---|---|
| `uplink.enabled` | Off by default |
| `uplink.url` | Hub base URL |
| `uplink.token` | Push-only API key from the hub UI |
| `uplink.agent_id` | Stable agent id (defaults to hostname if empty) |

## Hub (`nethra hub`)

| Setting | Notes |
|---|---|
| `hub.host` / `hub.port` | Default `127.0.0.1:8788` |
| `hub.bootstrap_user` / `hub.bootstrap_password` | First admin only when no users exist |
| `hub.driver` | `sqlite` (default) or `postgres` |
| `hub.dsn` | Required for Postgres; agents stay on SQLite |

## Daemon paths (`nethra serve`)

| Setting | Notes |
|---|---|
| `daemon.pid_file` | Empty → `$XDG_RUNTIME_DIR/nethra/nethra.pid` |
| `control.socket` | Empty → `$XDG_RUNTIME_DIR/nethra/nethra.sock` |

## Notifications

Webhook and Telegram stay off until a destination is set. Failures are logged.
