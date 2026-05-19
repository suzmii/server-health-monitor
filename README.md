# server-health-monitor

Lightweight Linux daemon that monitors server memory and CPU, sending alerts via [Gotify](https://gotify.net) when thresholds are exceeded. Designed for single-file deployment with zero dependencies.

## Features

- Monitors memory usage via `/proc/meminfo` and CPU load via `/proc/loadavg`
- Sends alerts to Gotify with the top memory-consuming processes
- Alert hysteresis: fires once per incident, not on every check
- Configurable via environment variables
- Ships with a hardened systemd unit file

## Configuration

| Env variable | Default | Description |
|---|---|---|
| `GOTIFY_TOKEN` | **required** | Gotify application token |
| `GOTIFY_URL` | `http://localhost` | Gotify server URL |
| `CHECK_INTERVAL` | `30` | Check interval in seconds |
| `MEM_THRESHOLD` | `90` | Memory usage alert threshold (%) |
| `CPU_THRESHOLD` | `80` | CPU load alert threshold (%) |
| `TOP_N` | `10` | Number of top processes to include in alert |

## Build

```bash
go build -o server-health-monitor .
```

For cross-compilation to a Linux server:

```bash
GOOS=linux GOARCH=amd64 go build -o server-health-monitor .
```

## Deploy

```bash
# Install binary
sudo mv server-health-monitor /usr/local/bin/
sudo chmod +x /usr/local/bin/server-health-monitor

# Edit the service file to set your Gotify token, then:
sudo cp server-health-monitor.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now server-health-monitor
```

Check logs:

```bash
journalctl -u server-health-monitor -f
```

## Alert example

```
Memory: 94.2% (threshold: 90%)
CPU Load: 62.1% (threshold: 80%)

Top 10 processes by memory:
PID      COMMAND             %MEM    RSS
-------  ------------------  ------  ------
23141    java                12.3%   2.1G
892      mysqld              8.7%    1.5G
1023     node                5.2%    912.3M
...
```

## License

MIT
