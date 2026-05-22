# proxy-initiator

Superserver that redirects traffic to on-demand child processes, e.g. proxies and port forwards. Can show connection stats in a system tray.

Each listener waits for an incoming TCP connection, then starts the configured child process on first use and keeps it running for subsequent connections. The child process is restarted automatically if it exits.

## Use cases

- SSH SOCKS5 tunnels (`ssh -D`) started on first browser request, not at login.
- Any TCP proxy or port-forward tool that accepts a port as an argument.

## Installation

```
go install github.com/diafour/proxy-initiator/cmd/proxy-initiator@latest
go install github.com/diafour/proxy-initiator/cmd/proxy-initiator-ui@latest
```

Or build from source:

```
task build:prod   # outputs to dist/
```

## Usage

```
proxy-initiator -c config.yaml
proxy-initiator-ui -c config.yaml   # same, with system tray icon and stats
```

## Config

```yaml
listeners:
  # {port} is replaced with a free port chosen by the OS.
  # proxy-initiator listens on 'listen' and forwards to 127.0.0.1:{port}.
  - name: "work-vpn"
    listen: "127.0.0.1:1080"
    command: "ssh -D {port} -N user@bastion.example.com"
    timeout: 30s

  # If the child process always listens on a fixed port, use proxyPort instead.
  # {port} substitution is not required in that case.
  - name: "home"
    listen: "127.0.0.1:1081"
    command: "ssh -N -L 8888:internal.host:80 user@home.example.com"
    proxyPort: 8888
    timeout: 15s
```

| Field | Required | Description |
|---|---|---|
| `listen` | yes | Address this listener binds to |
| `command` | yes | Child process command. Use `{port}` for dynamic port assignment |
| `name` | no | Label shown in logs and tray. Defaults to `listen` |
| `proxyPort` | no | Fixed port the child listens on. Skips `{port}` substitution |
| `timeout` | no | How long to wait for the child to start accepting. Default: `15s` |

## System tray (proxy-initiator-ui)

`proxy-initiator-ui` runs the same logic with a tray icon that shows per-listener status and live transfer rates:

```
work-vpn [running] · in 1.2 MB/s · out 0.3 KB/s
home [inactive]
---
Reload config
Quit
```

The **Reload config** menu item re-reads the config file without restarting the application.

## Testing

Use the included `hack/test-conn` tool to verify a SOCKS proxy is reachable:

```
go run ./hack/test-conn --proxy socks5://127.0.0.1:1080 --url https://example.com
```

## License

[MIT](LICENSE)
