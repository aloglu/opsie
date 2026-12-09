# MCP server (AI agents)

`opsie mcp` exposes your server's health, metrics, containers, services, logs, security posture, updates, and backups over the [Model Context Protocol (MCP)](https://modelcontextprotocol.io) so AI agents can inspect and help troubleshoot your server.

By default, `opsie mcp` is **strictly read-only** — agents can inspect everything and change nothing.

## Connecting remotely via Cloudflare Tunnel (recommended)

1. Generate a bearer token (saved automatically to `[mcp].token` in `config.toml`):
   ```bash
   opsie mcp --init-token
   ```
2. Start the localhost-only Streamable HTTP server (use `sudo opsie mcp --http` if you want Docker, firewall, SSH, apt, and backup visibility):
   ```bash
   sudo opsie mcp --http
   ```
   By default it binds strictly to `127.0.0.1:7337` and refuses non-loopback addresses so it can never be exposed directly to the internet.
3. In **Cloudflare Zero Trust → Networks → Tunnels**, add a public hostname (for example `mcp.example.com`) pointing to `http://127.0.0.1:7337`, and protect it with a **Cloudflare Access** policy.
4. Point your MCP client at `https://mcp.example.com/mcp` with the header:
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
