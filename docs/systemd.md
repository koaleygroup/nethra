# systemd

`deploy/nethra.service` is a `Type=simple` unit for `nethra serve`.

It:

- keeps `CAP_NET_RAW`
- writes state under `/var/lib/nethra` (`StateDirectory=nethra`)
- logs to the journal
- does not fork

Install sketch:

```bash
install -m 755 nethra /usr/local/bin/nethra
install -d /etc/nethra
cp configs/config.example.yaml /etc/nethra/config.yaml
install -m 644 deploy/nethra.service /etc/systemd/system/nethra.service
systemctl daemon-reload
systemctl enable --now nethra
```

Adjust `User=` / `Group=` and paths to match your host.
