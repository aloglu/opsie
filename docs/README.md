# opsie guides

opsie is a dashboard for your server that lives in the terminal. These pages go through it page by page.

## Start here

- [Installing, updating and removing](installing.md)
- [Using opsie](using.md): the keys, Find, the log viewer, and using it from a phone.
- [How opsie gets root](admin-access.md): what runs as you, what goes through sudo, and the audit log.

## What each page does

- [Now](overview.md): what needs you, the last 24 hours, and every check.
- [Apps](docker.md): Docker projects, containers, logs, updates, clean-up.
- [Backups](backups.md): backing up Docker apps, encryption, restoring, copies off the server.
- [System](services-and-processes.md): processes, services, timers and cron.
- [Storage](storage.md): disks, what's using the space, and what's safe to free.
- [Network](network.md): traffic, your sites and the path through your Cloudflare Tunnel, and the speed test.
- [Security](security-and-updates.md): who can get in, what's exposed, and updates.
- [AI agents](agents.md): Claude Code, Codex, Antigravity, OpenRouter and DeepSeek usage.

## Settings and alerts

- [Background checks and alerts](background-checks.md): the background service, notifications, the weekly summary and the login summary.
- [MCP server (AI agents)](mcp.md): read-only by default MCP access over Cloudflare Tunnel, Tailscale Serve, or stdio.
- [Configuration](configuration.md): `config.toml`, every setting, and the themes.

For developers: [Development](development.md) and [Design rules](design.md), and [the overhaul](overhaul/README.md) that's under way.
