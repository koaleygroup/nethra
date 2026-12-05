# Nethra

**Know what's connected. Know when it connects.**

Nethra is a lightweight, self-hosted network discovery and monitoring daemon written in Go. It automatically discovers devices on your local network, identifies their manufacturers and device types, and tracks their presence over time.

**Site:** [https://koaleygroup.github.io/nethra/](https://koaleygroup.github.io/nethra/) · **Docs:** [https://koaleygroup.github.io/nethra/docs/](https://koaleygroup.github.io/nethra/docs/) · **Source:** [github.com/koaleygroup/nethra](https://github.com/koaleygroup/nethra)

## Features

- **Network Discovery** - Discover devices across local network interfaces.
- **Device Identification** - Identify manufacturers, hostnames, and device types.
- **Presence Tracking** - Track when devices join, leave, and reconnect.
- **Connection History** - Maintain first-seen, last-seen, and connection session records.
- **Real-time Events** - Stream network events through Server-Sent Events (SSE).
- **REST API** - Access device inventory and network statistics.
- **Persistent Storage** - SQLite-backed device and event history.
- **Self-hosted** - Runs locally without cloud dependencies.

## One binary

| Command | Role |
|---|---|
| `nethra scan\|devices\|…` | CLI snapshot / query |
| `nethra agent` | Headless continuous discovery |
| `nethra serve` | Discovery + local web UI |
| `nethra hub` | Multi-agent collector |

```bash
make build
./bin/nethra scan
./bin/nethra serve   # http://127.0.0.1:8787/
```

Full usage, config, Docker, and systemd: see the [documentation](https://koaleygroup.github.io/nethra/docs/).

## Development

```bash
make test
make docs        # builds MkDocs into ./site
make docs-serve  # local preview
make dist                 # linux amd64 zip (uses packaging/README.md)
make dist GOARCH=arm64    # linux arm64 zip
```

CI builds Linux amd64 and arm64 zips on `main`/`master` and on `v*` tags. Tag pushes also publish a GitHub Release and deploy docs to GitHub Pages. Each release zip includes the binary, a short usage README, `LICENSE`, `.env.example`, and `configs/` samples.

> Nethra is under active development. Features and interfaces are subject to change.

## License

MIT License.
