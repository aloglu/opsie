# MCP server (AI agents)

`opsie mcp` exposes your server's health, metrics, containers, services, logs, security posture, updates, and backups over the [Model Context Protocol (MCP)](https://modelcontextprotocol.io) so AI agents can inspect and help troubleshoot your server.

By default, `opsie mcp` is **strictly read-only** — agents can inspect everything and change nothing.

You can configure everything from the **Settings → MCP server** card inside the `opsie` dashboard (generate a bearer token, change the localhost address, toggle routine/destructive permissions, and turn the background service on or off), or from the command line below.

## Connecting remotely via Cloudflare Tunnel (recommended)

1. Generate a bearer token (saved automatically to `[mcp].token` in `config.toml`):
   ```bash
   opsie mcp --init-token
   ```
2. Start the localhost-only Streamable HTTP server (use `sudo opsie mcp --http` for full Docker, firewall, SSH, apt, and backup visibility):
   ```bash
   sudo opsie mcp --http
   ```
   Or install it as a background systemd service so it stays running across reboots:
   ```bash
   sudo opsie mcp --install-service
   ```
   (Remove it anytime with `sudo opsie mcp --remove-service`.)

   By default it binds strictly to `127.0.0.1:7337` and refuses non-loopback addresses so it can never be exposed directly to the internet.
3. In **Cloudflare Zero Trust → Networks → Tunnels**, add a public hostname (for example `mcp.example.com`) with **Service Type:** `HTTP` and **URL:** `127.0.0.1:7337` (no `/mcp` path).
4. *(Optional extra layer)* If you also protect `mcp.example.com` with **Cloudflare Access**, create a **Service Token** in Cloudflare Zero Trust (**Access → Service Auth → Service Tokens**), add a **Service Auth** policy allowing that token on your Access application, and pass `CF-Access-Client-Id` and `CF-Access-Client-Secret` headers alongside `Authorization`.
5. Point your MCP client at `https://mcp.example.com/mcp` with the header:
   ```
   Authorization: Bearer <your-token>
   ```

## Connecting via Tailscale Serve

```bash
opsie mcp --init-token
sudo opsie mcp --http
tailscale serve --bg http://127.0.0.1:7337
```

Then connect your MCP client to `https://<your-node>.<tailnet>.ts.net/mcp` with `Authorization: Bearer <your-token>`.

## Connecting locally or over SSH (stdio)

For agents running directly on the server (or over SSH), run `opsie mcp` without `--http`:

```json
{
  "mcpServers": {
    "opsie": {
      "command": "opsie",
      "args": ["mcp"]
    }
  }
}
```

Or from your laptop over SSH:

```json
{
  "mcpServers": {
    "my-server": {
      "command": "ssh",
      "args": ["my-server", "opsie", "mcp"]
    }
  }
}
```

## Available read-only tools

- `server_overview` — health checklist (problems first), uptime, CPU/memory/swap/load
- `system_metrics` — live CPU, memory, disks, disk I/O, network rates, interfaces, and optional 24h–7d history
- `docker_status` & `docker_logs` — containers, live stats, disk usage, unused images, and container logs
- `services_status` & `service_logs` — systemd services, failed units, timers, and journal logs
- `processes_list` — top processes by CPU or memory
- `storage_status` — filesystems, cleanable space, and folder size breakdown
- `network_status` — interfaces, Cloudflare Tunnels, monitored sites, and speed tests
- `security_status` — SSH config, keys, failed/accepted logins, fail2ban, listening ports, firewall rules, sudo
- `updates_status` — pending apt/security updates, reboot status, stale services
- `backups_status` — app backups, nightly schedule/runs, and offsite destinations
- `agents_usage` — Claude Code, Codex, Antigravity usage and API spend
- `audit_log` — recent actions recorded by opsie

## Enabling opt-in actions

By default, **zero action tools** are exposed. You can opt in via CLI flags or `[mcp]` in `config.toml`:

```toml
[mcp]
listen = "127.0.0.1:7337"
token = "opsie_..."
allow_mutate = false       # routine fixes (restart containers/services, backups, apt updates, block IPs)
allow_destructive = false  # high-risk actions (reboot, SSH/sudo/firewall changes, restore/delete backups, prune)
```

- **Routine fixes (`--allow-mutate` or `allow_mutate = true`)** enable `docker_action`, `service_action`, `backup_action`, `maintenance_action`, and `security_action` for safe day-to-day operations while blocking destructive actions.
- **Destructive actions (`--allow-destructive` or `allow_destructive = true`)** additionally permit reboots, container removal/pruning, backup restore/delete, and SSH/sudo/UFW changes.
- Every action an agent takes is recorded in opsie's Audit log (visible in the dashboard) with secrets automatically redacted.
