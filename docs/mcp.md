# MCP server (AI agents)

`opsie mcp` exposes your server to AI agents over the [Model Context Protocol (MCP)](https://modelcontextprotocol.io).

- **Off by default:** Nothing listens until you enable it.
- **Read-only by default:** Only inspection tools are enabled unless you explicitly allow actions.
- **Built-in OAuth 2.1:** Remote HTTP clients sign in through a browser approval page with a [passkey](#3-add-a-passkey)—no password, custom headers, or external identity provider required.
- **You approve what's dangerous:** An agent that connects from elsewhere waits for your [Approve or Deny](#approving-actions-on-your-phone) on your phone.

## 1. Enable the server

Skip Steps 1 to 3 if you only connect **locally** or **over SSH** (stdio mode).

Installing `opsie-mcp.service` requires a release build of opsie.

### Option A: From the dashboard (recommended)

1. Open `opsie` and go to **Settings → MCP → Remote access**.
2. Select **Turn on**. opsie selects `unix:/run/opsie-mcp/mcp.sock` if `cloudflared` runs in Docker (or `127.0.0.1:7337` otherwise) and starts `opsie-mcp.service`.
3. Use **Listen address** directly below to change where opsie listens.

### Option B: From the command line

```bash
opsie mcp --install-service
```

This installs and starts the systemd service. opsie prompts for your `sudo` password if needed.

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

## 3. Add a passkey

You connect every AI app with a passkey: Face ID, Touch ID, Windows Hello, or a password manager such as 1Password. There is no password. Without a passkey, no app can connect.

1. Go to **Settings → MCP → Passkeys** and select **Add passkey**.
2. Open the link where you want to keep the passkey. The link works once, for 10 minutes. Do not share it.
3. Give the passkey a name and select **Create passkey**.

- You can add more than one. A second one, kept somewhere else, helps if you lose the first.
- If you lose all of them, remove them in **Settings → MCP → Passkeys** and add a new one.
- Passkeys belong to one web address. opsie finds it in your Cloudflare Tunnel's routes. For anything else, such as Tailscale Serve, set **Settings → MCP → Web address**. If the address changes, remove the passkeys and add new ones.

## 4. Connect an AI client

Replace `https://mcp.example.com/mcp` with your remote URL. When your browser opens the approval page, verify the requesting client, redirect target, and allowed permissions, then approve with your passkey. opsie sends an alert when an app is connected.

In **local** and **SSH stdio** modes, `opsie mcp` uses `sudo -n opsie helper` for privileged checks. If passwordless `sudo` is not configured, `admin_available` is `false`.

### Claude (Web, Desktop, Mobile)

1. Go to **Settings → Connectors → Add custom connector**.
2. Enter `https://mcp.example.com/mcp` and click **Connect**.
3. Approve with your passkey on the approval page.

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

## 5. Permissions, revocation, and safety limits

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
allow_mutate = false       # Routine fixes: restart apps/services, backups, apt updates, block IPs
allow_destructive = false  # High-risk: reboot, shut down, SSH/sudo/firewall edits, restore/delete backups, prune
confirm_approvals = false  # Approving an action also takes your passkey
```

For stdio or foreground runs, you can also pass `--allow-mutate` or `--allow-destructive`.

### Approving actions on your phone

When an agent that connects over HTTP asks for something dangerous, opsie does nothing yet and sends you a notification: *Claude wants to delete a backup*. In ntfy it has **Approve** and **Deny** buttons. Telegram and webhooks get a link to a page with the same buttons.

opsie asks for:

- Every destructive action.
- Every firewall change, including routine ones such as blocking an address.
- Starting, stopping, enabling, or disabling the service of the firewall, `fail2ban`, `crowdsec`, or opsie itself, restarting `opsie-mcp.service`, and starting `debug-shell`.
- A third backup of the same app in a day. Each new backup can delete the oldest one.

What to expect:

- **Approve:** opsie does it and sends you the result.
- **Deny:** Nothing is done. The agent cannot ask for the same thing again for an hour.
- **No answer in 10 minutes:** Nothing is done.
- **No way to ask you:** Nothing is done. You need a [notification channel](background-checks.md#notification-channels) and a web address (see [Add a passkey](#3-add-a-passkey)).
- An agent can have 3 requests waiting, and make 12 an hour.

The notification holds the code that approves the action. Anyone who can read your ntfy topic can approve, so protect the topic with a login or use a long secret name. To rule that out, turn on **Settings → MCP → Confirm approvals**: **Approve** then opens a page that also takes your passkey. **Deny** stays one tap.

Actions in the dashboard, and agents that run `opsie mcp` locally or over SSH, do not ask. They already have your account on the server.

### Revoking access

Select **Disconnect apps** in **Settings → MCP → Passkeys**. Every app stops working immediately, without restarting `opsie-mcp.service`, and requests that wait for your approval end. Connect the apps you want again with your passkey.

Removing a passkey does not disconnect apps, unless it is the only one.

### Built-in guardrails

- Every MCP action is logged to the [audit log](admin-access.md#audit-log) with secrets redacted and the name of the app. An action you denied or did not answer is logged as failed.
- The logs that agents read do not show the links that approve an action or add a passkey.
- `service_action` refuses whole-system targets such as `reboot.target` (reboots require `allow_destructive` via the dedicated maintenance action).
- Firewall blocking refuses your active SSH IP and ranges broader than `/8` (IPv4) or `/16` (IPv6).
- Critical connectivity services (such as SSH) cannot be stopped.
- New apps can register 20 times per IP per hour. Behind a reverse proxy other than Cloudflare, make the proxy add the client IP to the end of `X-Forwarded-For`. opsie uses only the last address there.
