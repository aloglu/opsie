# MCP server (AI agents)

`opsie mcp` lets AI agents inspect your server over the [Model Context Protocol (MCP)](https://modelcontextprotocol.io).

By default, `opsie mcp` is **read-only**. Nothing starts or opens until you turn it on.

Remote HTTP connections use standard **MCP OAuth 2.1**. Your AI client signs in through your browser using a single passphrase. You do not need custom headers or a third-party identity provider.

---

## 1. Set up the server

If you plan to connect **locally** or **over SSH** (stdio mode), skip Steps 1 and 2 and go straight to Step 3.

Installing the background service requires a release build of `opsie`.

### Option A: From the dashboard (recommended)

1. Open `opsie` and go to **Settings → MCP → Remote access**.
2. Select **Turn on**. `opsie` automatically chooses `unix:/run/opsie-mcp/mcp.sock` if `cloudflared` runs in Docker (or `127.0.0.1:7337` otherwise), generates a 6-word OAuth passphrase, and starts `opsie-mcp.service`.
3. **Listen address** and **Passphrase** now appear directly below **Remote access**. Open **Listen address** if you need to change where it listens, and open **Passphrase** to copy, rotate, or set a custom passphrase.

### Option B: From the command line

1. Generate and save an OAuth passphrase:
   ```bash
   opsie mcp --init
   ```
2. Install and start the background service:
   ```bash
   opsie mcp --install-service
   ```
   `opsie` prompts for your sudo password if needed.

- To run in the foreground instead, use `sudo opsie mcp --http`.
- To stop and remove the service later, run `opsie mcp --remove-service`.

---

## 2. Expose remotely (optional)

`opsie mcp --http` binds only to loopback (`127.0.0.1` or `::1`), a private interface IP, or a Unix domain socket (`unix:/run/opsie-mcp/mcp.sock`). Use a tunnel to reach it remotely.

### Cloudflare Tunnel (host `cloudflared`)

1. In **Cloudflare One → Networks → Connectors → Cloudflare Tunnels**, open your tunnel and add a **Published application** (for example `mcp.example.com`).
2. Set **Service URL** to `http://127.0.0.1:7337` (do not add `/mcp` here).
3. Do **not** protect this hostname with Cloudflare Access. `opsie` handles OAuth 2.1 directly, and a Cloudflare Access login page blocks MCP discovery.

### Cloudflare Tunnel (Docker `cloudflared`)

When `cloudflared` runs inside a Docker bridge container, `127.0.0.1` points to the container itself, not the host. Use a **Unix domain socket** instead (no firewall rules or hardcoded bridge IPs needed):

1. If `opsie` didn't already set `unix:/run/opsie-mcp/mcp.sock` automatically when you turned on **Remote access**, set it in **Settings → MCP → Listen address** (or set `listen = "unix:/run/opsie-mcp/mcp.sock"` under `[mcp]` in `config.toml` and restart `opsie-mcp.service`).
2. Mount `/run/opsie-mcp` into your `cloudflared` container:
   - In `opsie`, open **Settings → MCP → Remote access** and select **Connect tunnel** (adds `/run/opsie-mcp:/run/opsie-mcp:ro` to your compose file, keeps a backup, and restarts `cloudflared`), **or**
   - Add it manually to your `cloudflared` `compose.yaml` and run `docker compose up -d`:
     ```yaml
     volumes:
       - /run/opsie-mcp:/run/opsie-mcp:ro
     ```
3. In **Cloudflare One → Networks → Connectors → Cloudflare Tunnels**, open your tunnel, add a **Published application** (for example `mcp.example.com`), and set **Service URL** to `unix:/run/opsie-mcp/mcp.sock`.
4. Do **not** protect this hostname with Cloudflare Access.

### Tailscale Serve

```bash
tailscale serve --bg http://127.0.0.1:7337
```

Your remote endpoint is `https://<your-node>.<tailnet>.ts.net/mcp`.

---

## 3. Connect your AI agent

Replace `https://mcp.example.com/mcp` with your remote URL. When your browser opens the approval page, check who's asking, where approving takes you back to, and what agents may do on the server. Then enter your **OAuth passphrase** once and approve. **Cancel** tells the app no.

For **Local** and **Over SSH** stdio modes, `opsie mcp` uses `sudo -n opsie helper` for privileged checks (Docker, firewall, SSH, updates, backups). Configure passwordless sudo for your account if you want full access in stdio mode; otherwise `admin_available` is `false`.

### Claude (Web, Desktop, Mobile)

1. Go to **Settings → Connectors → Add custom connector**.
2. Enter `https://mcp.example.com/mcp` and click **Connect**.
3. Sign in with your opsie OAuth passphrase when the approval page opens.

### Claude Code

- **Remote HTTP (OAuth 2.1):**
  ```bash
  claude mcp add --transport http opsie https://mcp.example.com/mcp
  ```
- **Local (on the same server, no OAuth needed):**
  ```bash
  claude mcp add opsie -- opsie mcp
  ```
- **Over SSH (from another machine, no tunnel needed):**
  ```bash
  claude mcp add opsie -- ssh my-server opsie mcp
  ```

### Codex

- **Remote HTTP (OAuth 2.1):**
  ```bash
  codex mcp add opsie --url https://mcp.example.com/mcp
  ```
- **Local (on the same server):**
  ```bash
  codex mcp add opsie -- opsie mcp
  ```
- **Over SSH:**
  ```bash
  codex mcp add opsie -- ssh my-server opsie mcp
  ```

### Antigravity

Edit `~/.gemini/config/mcp_config.json`, add one of the entries below, and reload Antigravity (you can inspect active servers under **Additional Options (...) → MCP Servers**):

- **Remote HTTP (OAuth 2.1):**
  ```json
  {
    "mcpServers": {
      "opsie": {
        "url": "https://mcp.example.com/mcp"
      }
    }
  }
  ```
- **Local (on the same server):**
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
- **Over SSH:**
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

---

## 4. Permissions and revoking access

By default, only **14 read-only tools** are exposed:

- **Health and system:** `server_overview`, `system_metrics`, `processes_list`, `storage_status`
- **Services and Docker:** `docker_status`, `docker_logs`, `services_status`, `service_logs`
- **Network and security:** `network_status`, `security_status`, `updates_status`
- **Backups, agents, and audit:** `backups_status`, `agents_usage`, `audit_log`

To enable actions, toggle them in **Settings → MCP** (which asks first, and restarts `opsie-mcp.service` if remote access is on) or edit `config.toml` and restart the service:

```toml
[mcp]
listen = "127.0.0.1:7337"
secret = "amber-creek-fossil-orbit-velvet-cedar"
allow_mutate = false       # routine fixes: restart containers/services, backups, apt updates, block IPs
allow_destructive = false  # high-risk: reboot, shut down, SSH/sudo/firewall changes, restore/delete backups, prune
```

For stdio or foreground runs, you can also pass `--allow-mutate` or `--allow-destructive` on the command line.

To revoke all connected clients immediately, rotate your passphrase in **Settings → MCP → Passphrase** (or run `opsie mcp --init`). Passphrase changes take effect immediately without restarting `opsie-mcp.service`.

Every action an agent runs is recorded in opsie's **Audit log** with secrets redacted.

Some things are refused whatever the permissions are:

- Starting, stopping or enabling what's about the whole server through `service_action`, like `reboot.target`. Restarting and shutting down have actions of their own, which need `allow_destructive`.
- Blocking an address someone is logged in from, or a range wider than `/8` (`/16` for IPv6).
- Stopping what keeps the server reachable, like SSH.

The sign-in page takes five passphrases from one address in 15 minutes; after that it asks to wait. Behind a proxy other than Cloudflare, have it add the visitor's address to `X-Forwarded-For`.
