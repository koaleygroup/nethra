# Install

## Release binary (Linux amd64 / arm64)

1. Download the zip for your architecture from [Releases](https://github.com/koaleygroup/nethra/releases):
   - `nethra-linux-amd64-vX.Y.Z.zip`
   - `nethra-linux-arm64-vX.Y.Z.zip`
2. Unpack and make the binary executable:

```bash
unzip nethra-linux-amd64-vX.Y.Z.zip   # or nethra-linux-arm64-…
cd nethra-linux-amd64-vX.Y.Z
chmod +x nethra
./nethra version
```

3. Copy a config sample if you need one:

```bash
cp configs/config.example.yaml /etc/nethra/config.yaml
# or ./config.yaml / ./configs/config.yaml
```

## Build from source

```bash
git clone https://github.com/koaleygroup/nethra.git
cd nethra
make build
./bin/nethra version
```

## Capabilities

ARP sweeps need `CAP_NET_RAW`. Without it, neighbor-table discovery still runs and the sweep is reported as a warning.

## Next step

- One box with a browser UI: `nethra serve` → [Commands](commands.md)
- Hub + remote agents: [Docker](docker.md)
