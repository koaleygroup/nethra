# Nethra

**Know what's connected. Know when it connects.**

Nethra is a lightweight, self-hosted network discovery and monitoring tool written in Go. It discovers devices on your local network, identifies manufacturers and device types, and tracks presence over time.

## What you get

- Network discovery (ARP, ICMP, mDNS, IPv6 ND, optional DHCP leases)
- Device identification and presence tracking
- SQLite-backed inventory and event history
- REST API and Server-Sent Events
- Optional multi-agent hub with a web dashboard
- Optional webhook / Telegram notifications

## One binary

| Command | Role |
|---|---|
| `nethra scan\|devices\|…` | CLI: local snapshot or query a running process |
| `nethra agent` | Headless continuous discovery |
| `nethra serve` | Discovery plus a local web UI |
| `nethra hub` | Central collector for many agents |

## Quick paths

- Local UI on one machine: [Install](install.md) then `nethra serve`
- Many sites into one dashboard: [Docker](docker.md) hub + agent
- Config reference: [Configuration](configuration.md)

## Links

- [Source on GitHub](https://github.com/koaleygroup/nethra)
- [Releases](https://github.com/koaleygroup/nethra/releases)
