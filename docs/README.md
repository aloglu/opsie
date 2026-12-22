# opsie documentation

Each guide covers one area of opsie.

## Start here

- [Installing, updating, and removing](installing.md) — Install the binary, verify signatures, update, or uninstall.
- [Using opsie](using.md) — Keys, touch controls, charts, time travel, Find, Logs, phone layout, and designs.
- [Admin access](admin-access.md) — How opsie runs privileged checks and actions, and how the audit log works.

## Dashboard pages

- [Overview](overview.md) — Problem summary, charts, events, and all health checks.
- [CPU, memory, and services](services-and-processes.md) — Processes, memory breakdown, out-of-memory kills, systemd units, scheduled jobs, and server power controls.
- [Apps (Docker)](docker.md) — Docker Compose projects, containers, shells, logs, safe and scheduled updates, public ports, and cleanup.
- [Storage](storage.md) — 7-day disk trends, folder usage explorer, safe space cleanup, and Docker disk usage.
- [Network](network.md) — Traffic charts, container bandwidth, website monitoring, Cloudflare Tunnel status, and speed tests.
- [Security and updates](security-and-updates.md) — Failed logins, SSH sessions and keys, firewall rules, open ports, and system updates.
- [AI agents](agents.md) — Usage, plan limits, and spending alerts for Claude Code, Codex, Antigravity, and OpenRouter.

## Background services and settings

- [Backups](backups.md) — Manual and nightly backups, verification, `age` encryption, SSH and S3 remote copies, and server migration.
- [Background checks and alerts](background-checks.md) — The `opsie.service` daemon, notifications, history recording, and the `opsie motd` login summary.
- [MCP server](mcp.md) — Connect AI agents to opsie over OAuth 2.1 HTTP or stdio.
- [Configuration](configuration.md) — The Settings page and the full `config.toml` reference.

## Developer guides

- [Development](development.md) — Build, test, preview, benchmark, architecture overview, and signed releases.
- [Design rules](design.md) — Behavioral rules enforced by tests across all designs.
- [Interface specification](behaviour.md) — Detailed layout, key, and motion behavior shared by all designs.
- [Visual designs](../internal/design/README.md) — How designs are isolated and how to add or remove one.
