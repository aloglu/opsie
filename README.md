# opsie

opsie is a terminal dashboard for Linux servers. It monitors CPU, memory, disks, network, Docker containers, systemd services, backups, and security settings. It checks the server for problems every 30 seconds and lets you fix issues without typing shell commands.

opsie adapts to your screen size. You can use it in a wide desktop terminal or from a phone over SSH. No `Ctrl` or `Alt` shortcuts are required, and you can tap or click every item.

## Quick start

opsie runs on Linux (`amd64` and `arm64`).

```bash
curl -fsSL https://raw.githubusercontent.com/aloglu/opsie/main/install.sh | sh
```

Start the dashboard:

```bash
opsie
```

The [install script](install.sh) downloads the latest release, verifies the author's signature, and installs the binary to `~/.local/bin`. It does not require `sudo` or Go. To update later, run `opsie update`. To remove opsie, run `opsie uninstall`.

See [Installing, updating, and removing](docs/installing.md) for other install options and signature verification.

## Designs

opsie includes three visual designs. Every design shows the same data and uses the same keys. Switch designs at any time in **Settings → Customize → Design** or in `config.toml`.

### Blocks (default)
![opsie Blocks design overview](docs/images/blocks-overview.png)

### Ribbon
![opsie Ribbon design overview](docs/images/ribbon-overview.png)

### Horizon
![opsie Horizon design overview](docs/images/horizon-overview.png)

## Features

- **Problem-first overview:** Failed services, unhealthy containers, full disks, pending restarts, and down sites appear at the top with plain explanations and fix actions.
- **Time travel:** Move or drag along charts to inspect CPU, memory, network, disk, and per-app spikes over the last 7 days (24 hours per app).
- **Fast search:** Press `/` on any page to find any app, service, action, log, or setting.
- **Docker apps:** View live stats and logs, open a container shell, clean unused images, and run updates that back up the app first and verify health after restart, by hand or every night.
- **Backups and migration:** Back up Docker apps manually or on a schedule, encrypt with `age`, verify archives, copy to SSH or S3-compatible storage, and restore a single app or a full server.
- **Services and processes:** Manage systemd units, timers, and cron jobs, inspect logs, and stop or lower the priority of runaway processes.
- **Storage and network:** Explore folder sizes, free safe disk space, track public sites and Cloudflare Tunnels, inspect open ports, and run a speed test.
- **Security and updates:** Review failed logins, active SSH sessions, SSH keys, firewall rules, and install system or container updates.
- **AI agents and MCP:** Track local Claude Code, Codex, Antigravity, and OpenRouter usage, or expose read-only-by-default server access to AI agents over MCP, with dangerous actions approved from your phone.
- **Background checks and alerts:** Run an optional systemd service (`opsie.service`) that records history and sends alerts to ntfy, Telegram, or a webhook.

## Documentation

| Area | Guide |
|---|---|
| Getting started | [Installing](docs/installing.md) · [Using opsie](docs/using.md) · [Admin access](docs/admin-access.md) |
| Dashboard pages | [Overview](docs/overview.md) · [CPU, memory, and services](docs/services-and-processes.md) · [Apps (Docker)](docs/docker.md) · [Storage](docs/storage.md) · [Network](docs/network.md) · [Security and updates](docs/security-and-updates.md) · [AI agents](docs/agents.md) |
| Operations | [Backups](docs/backups.md) · [Background checks and alerts](docs/background-checks.md) · [MCP server](docs/mcp.md) · [Configuration](docs/configuration.md) |
| Contributing | [Development](docs/development.md) · [Design rules](docs/design.md) · [Interface specification](docs/behaviour.md) · [Designs](internal/design/README.md) |

See [docs/README.md](docs/README.md) for the full documentation index.

## License

Released under the [MIT License](https://github.com/aloglu/opsie/blob/e07883e4e69b5504eba9ea2a3c728a295982e0b3/LICENSE).
