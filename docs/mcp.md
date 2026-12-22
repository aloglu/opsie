# MCP server (AI agents)

`opsie mcp` exposes your server to AI agents over the [Model Context Protocol (MCP)](https://modelcontextprotocol.io).

- **Off by default:** Nothing listens until you enable it.
- **Read-only by default:** Only inspection tools are enabled unless you explicitly allow actions.
- **Built-in OAuth 2.1:** Remote HTTP clients sign in through a browser approval page using a single passphrase—no custom headers or external identity provider required.

## 1. Enable the server

Skip Steps 1 and 2 if you only connect **locally** or **over SSH** (stdio mode).

Installing `opsie-mcp.service` requires a release build of opsie.

### Option A: From the dashboard (recommended)

1. Open `opsie` and go to **Settings → MCP → Remote access**.
2. Select **Turn on**. opsie selects `unix:/run/opsie-mcp/mcp.sock` if `cloudflared` runs in Docker (or `127.0.0.1:7337` otherwise), generates a 6-word OAuth passphrase, and starts `opsie-mcp.service`.
3. Use **Listen address** and **Passphrase** directly below to inspect, copy, rotate, or customize them.

### Option B: From the command line

1. Generate and save an OAuth passphrase:
   ```bash
   opsie mcp --init
   ```
2. Install and start the systemd service:
   ```bash
   opsie mcp --install-service
   ```
   opsie prompts for your `sudo` password if needed.

Other commands:

- Run in the foreground: `sudo opsie mcp --http`
- Stop and remove the service: `opsie mcp --remove-service`

## 2. Expose remotely (optional)

`opsie mcp --http` binds only to loopback (`127.0.0.1` / `::1`), a private IP, or a Unix socket (`unix:/run/opsie-mcp/mcp.sock`). Expose it through a tunnel.

### Cloudflare Tunnel (host `cloudflared`)

1. In **Cloudflare One → Networks → Connectors → Cloudflare Tunnels**, add a **Published application** (for example, `mcp.example.com`).
2. Set **Service URL** to `http://127.0.0.1:7337` (do not include `/mcp`).
3. Do **not** enable Cloudflare Access on this hostname. opsie handles OAuth 2.1 directly, and a Cloudflare Access login page blocks MCP discovery.

### Cloudflare Tunnel (Docker `cloudflared`)

Inside a Docker bridge container, `127.0.0.1` points to the container rather than the host. Use a Unix domain socket instead:

1. Ensure `listen` is set to `unix:/run/opsie-mcp/mcp.sock` in **Settings → MCP → Listen address** (set automatically when you turn on Remote access while `cloudflared` runs in Docker).
2. Mount `/run/opsie-mcp` read-only into your `cloudflared` container:
   - Open **Settings → MCP → Remote access** and select **Connect tunnel** (adds the mount to your Compose file with a backup and restarts `cloudflared`), **or**
   - Add the volume manually to `compose.yaml` and run `docker compose up -d`:
     ```yaml
     volumes:
       - /run/opsie-mcp:/run/opsie-mcp:ro
     ```
3. In Cloudflare One, create a **Published application** with **Service URL** set to `unix:/run/opsie-mcp/mcp.sock`.
4. Do **not** enable Cloudflare Access on this hostname.

### Tailscale Serve

```bash
tailscale serve --bg http://127.0.0.1:7337
```

Your remote MCP endpoint is `https://<your-node>.<tailnet>.ts.net/mcp`.

## 3. Connect an AI client

Replace `https://mcp.example.com/mcp` with your remote URL. When your browser opens the approval page, verify the requesting client, redirect target, and allowed permissions, then enter your passphrase to approve.

In **local** and **SSH stdio** modes, `opsie mcp` uses `sudo -n opsie helper` for privileged checks. If passwordless `sudo` is not configured, `admin_available` is `false`.

### Claude (Web, Desktop, Mobile)

1. Go to **Settings → Connectors → Add custom connector**.
2. Enter `https://mcp.example.com/mcp` and click **Connect**.
3. Sign in with your opsie OAuth passphrase on the approval page.

### Claude Code

```bash
# Remote HTTP (OAuth 2.1)
claude mcp add --transport http opsie https://mcp.example.com/mcp

# Local (same server)
claude mcp add opsie -- opsie mcp

# Over SSH (from another machine)
claude mcp add opsie -- ssh my-server opsie mcp
```

### Codex

```bash
# Remote HTTP (OAuth 2.1)
codex mcp add opsie --url https://mcp.example.com/mcp

# Local (same server)
codex mcp add opsie -- opsie mcp

# Over SSH (from another machine)
codex mcp add opsie -- ssh my-server opsie mcp
```

### Antigravity

Add one of the following entries to `~/.gemini/config/mcp_config.json` and reload Antigravity:

**Remote HTTP (OAuth 2.1):**

```json
{
  "mcpServers": {
    "opsie": {
      "url": "https://mcp.example.com/mcp"
    }
  }
}
```

**Local (same server):**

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

**Over SSH:**

```json
{
  "mcpServers": {
    "opsie": {
      "command": "ssh",
      "args": ["my-server", "opsie", "mcp"]
    }
  }
}
```

## 4. Permissions, revocation, and safety limits

### Default read-only tools (14)

- **Health and system:** `server_overview`, `system_metrics`, `processes_list`, `storage_status`
- **Services and Docker:** `docker_status`, `docker_logs`, `services_status`, `service_logs`
- **Network and security:** `network_status`, `security_status`, `updates_status`
- **Backups, agents, and audit:** `backups_status`, `agents_usage`, `audit_log`

### Enabling actions

Toggle permissions in **Settings → MCP** (prompts for confirmation and restarts `opsie-mcp.service`) or edit `config.toml` and restart the service:

```toml
[mcp]
listen = "127.0.0.1:7337"
secret = "amber-creek-fossil-orbit-velvet-cedar"
allow_mutate = false       # Routine fixes: restart apps/services, backups, apt updates, block IPs
allow_destructive = false  # High-risk: reboot, shut down, SSH/sudo/firewall edits, restore/delete backups, prune
```

For stdio or foreground runs, you can also pass `--allow-mutate` or `--allow-destructive`.

### Revoking access

Rotate the passphrase in **Settings → MCP → Passphrase** (or run `opsie mcp --init`). All active OAuth tokens become invalid immediately without restarting `opsie-mcp.service`.

### Built-in guardrails

- Every MCP action is logged to the [audit log](admin-access.md#audit-log) with secrets redacted.
- `service_action` refuses whole-system targets such as `reboot.target` (reboots require `allow_destructive` via the dedicated maintenance action).
- Firewall blocking refuses your active SSH IP and ranges broader than `/8` (IPv4) or `/16` (IPv6).
- Critical connectivity services (such as SSH) cannot be stopped.
- The OAuth sign-in page rate-limits failed passphrases to 5 attempts per IP per 15 minutes. Behind a reverse proxy other than Cloudflare, make the proxy add the client IP to the end of `X-Forwarded-For`. opsie uses only the last address there.
