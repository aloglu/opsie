# MCP server (AI agents)

`opsie mcp` lets AI agents inspect your server over the [Model Context Protocol (MCP)](https://modelcontextprotocol.io).

By default, `opsie mcp` is **read-only**. Nothing starts or opens until you turn it on.

---

## 1. Set up the server

### Option A: From the dashboard (recommended)

1. Open `opsie` and go to **Settings → MCP server**.
2. Open **Bearer token** and select **Generate a token**. Copy the token.
3. Open **Background service** and select **Turn on MCP service**.

`opsie-mcp.service` now listens on `http://127.0.0.1:7337` (localhost only).

### Option B: From the command line

1. Generate and save a bearer token:
   ```bash
   opsie mcp --init-token
   ```
2. Install and start the background service:
   ```bash
   sudo opsie mcp --install-service
   ```
   *(To run in the foreground instead, use `sudo opsie mcp --http`. To remove the service, run `sudo opsie mcp --remove-service`.)*

---

## 2. Expose remotely (optional)

`opsie mcp --http` only binds to loopback (`127.0.0.1` or `::1`). Use a tunnel to reach it remotely.

### Cloudflare Tunnel

1. In **Cloudflare Zero Trust → Networks → Tunnels**, add a **Public Hostname** (for example `mcp.example.com`).
2. Set **Service Type** to `HTTP` and **URL** to `127.0.0.1:7337` (do not add `/mcp` here).
3. **Important about Cloudflare Access:**
   - **Simplest:** Do **not** put a Cloudflare Access OAuth/login app on this hostname. `opsie` already requires the Bearer token on every request. (A Cloudflare Access OAuth app intercepts the `Authorization` header and returns `401 invalid_token` before requests reach `opsie`.)
   - **Double lock (optional):** If you also want Cloudflare Access, create a **Service Token** (**Access → Service Auth → Service Tokens**), add a **Service Auth** policy to the Access application, and pass `CF-Access-Client-Id` and `CF-Access-Client-Secret` alongside `Authorization: Bearer <token>`.

### Tailscale Serve

```bash
tailscale serve --bg http://127.0.0.1:7337
```

Your remote endpoint is `https://<your-node>.<tailnet>.ts.net/mcp`.

---

## 3. Connect your AI agent

Replace `https://mcp.example.com/mcp` and `<token>` with your URL and Bearer token.

### Claude Code

- **Remote HTTP:**
  ```bash
  claude mcp add --transport http opsie https://mcp.example.com/mcp \
    --header "Authorization: Bearer <token>"
  ```
- **Local (on the same server, no token needed):**
  ```bash
  claude mcp add opsie -- opsie mcp
  ```
- **Over SSH (from another machine, no tunnel needed):**
  ```bash
  claude mcp add opsie -- ssh my-server opsie mcp
  ```

### Codex

- **Remote HTTP:**
  ```bash
  export OPSIE_MCP_TOKEN="<token>"
  codex mcp add opsie --url https://mcp.example.com/mcp \
    --bearer-token-env-var OPSIE_MCP_TOKEN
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

Add to `~/.gemini/config/mcp_config.json`:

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

## 4. Permissions

By default, only **14 read-only tools** are exposed (`server_overview`, `system_metrics`, `docker_status`, `docker_logs`, `services_status`, `service_logs`, `processes_list`, `storage_status`, `network_status`, `security_status`, `updates_status`, `backups_status`, `agents_usage`, `audit_log`).

To enable actions, toggle them in **Settings → MCP server** (then restart the MCP service) or edit `config.toml`:

```toml
[mcp]
listen = "127.0.0.1:7337"
token = "opsie_..."
allow_mutate = false       # routine fixes: restart containers/services, backups, apt updates, block IPs
allow_destructive = false  # high-risk: reboot, SSH/sudo/firewall changes, restore/delete backups, prune
```

Every action an agent runs is recorded in opsie's **Audit log** with secrets redacted.
