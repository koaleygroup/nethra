# Nethra

**Know what's connected. Know when it connects.**

This package is a Linux release of the `nethra` binary plus sample configs (amd64 or arm64).

## Quick start

```bash
chmod +x nethra
./nethra version
./nethra serve
```

Then open [http://127.0.0.1:8787/](http://127.0.0.1:8787/). Loopback needs no login or token.

Optional config (copy and edit):

```bash
cp configs/config.example.yaml ./config.yaml
./nethra serve --config ./config.yaml
```

## Commands

| Command | Role |
|---|---|
| `nethra scan` / `devices` / … | Local snapshot or query a running process |
| `nethra agent` | Headless continuous discovery |
| `nethra serve` | Discovery + local web UI (HTTP on by default) |
| `nethra hub` | Multi-agent collector and dashboard |

```bash
./nethra scan
./nethra agent --config ./configs/docker/agent.yaml
./nethra hub --config ./configs/docker/hub.yaml
./nethra serve status
./nethra serve backup ./nethra-backup.db
```

ARP sweeps need `CAP_NET_RAW` (or run with sufficient privileges). Without it, neighbor-table discovery still works.

## What's in this zip

- `nethra` — single binary
- `LICENSE` — MIT
- `.env.example` — Compose / env overrides
- `configs/config.example.yaml` — full config sample
- `configs/docker/` — hub and agent samples for Compose

## Links

- Site: [https://koaleygroup.github.io/nethra/](https://koaleygroup.github.io/nethra/)
- Documentation: [https://koaleygroup.github.io/nethra/docs/](https://koaleygroup.github.io/nethra/docs/)
- Source: [https://github.com/koaleygroup/nethra](https://github.com/koaleygroup/nethra)
- Releases: [https://github.com/koaleygroup/nethra/releases](https://github.com/koaleygroup/nethra/releases)
