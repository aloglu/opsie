# Configuration

You can edit every opsie setting inside the dashboard on the **Settings** page (`0`) or directly in `config.toml`.

## Using the Settings page

- The page shows eight sections: **Agents**, **Alerts**, **Backups**, **Customize**, **MCP**, **Monitoring**, **System**, and **Updates**. Each one shows its most important settings.
- Use the arrow keys to select a section, and press `enter` to open it. An open section shows all its settings, with a short note for each.
- In an open section, press `←` or `→` (or tap `<` and `>`) to change toggles, choices, and thresholds directly.
- Press `enter` on a setting to view its explanation, or to edit text values. Secrets and tokens display masked.
- Settings that list apps, logs, or ports open as a list. Press `enter` or `space` to tick each one you want.
- Colors show how a setting is: green for on, red for off, and a third color for a value of your own. A threshold that is passed now is shown in the color of a warning or a problem.
- Saving updates only that single line in `config.toml`, preserving your comments and formatting.

Under **Customize**:

- **Design:** Choose between `blocks`, `ribbon`, and `horizon`.
- **Animations:** Enable or disable smooth value and chart gliding. Turning animations off makes updates jump immediately, reducing CPU and terminal output further.
- **Graph range:** Default chart span (`live`, `1h`, `12h`, `24h`, or `7d`).
- **Refresh interval:** How often live metrics refresh (`refresh_seconds`).

## `config.toml` reference

Run `opsie paths` to find your `config.toml` path (typically `~/.config/opsie/config.toml`). Every field is optional; defaults are shown below.

```toml
refresh_seconds = 1     # Live stats refresh interval in seconds (0.5–60)
check_seconds = 30      # Health check interval in seconds (5–3600)
design = "blocks"       # Visual design: "blocks", "ribbon", or "horizon"
motion = true           # Smooth gliding animations; false jumps immediately
graphs = "1h"           # Default chart range: "live", "1h", "12h", "24h", or "7d"
apps_dir = "~/apps"     # Directory containing Docker Compose project folders

[backup]
dir = "~/opsie-backups" # Local backup directory
keep = 5                # Local backups kept per app (1–100)
encrypt_to = ""         # age public key (age1...); manage in Settings → Backups
nightly = []            # Scheduled apps, e.g. ["wiki", "chat"]; empty = manual only
skip = []               # Apps that need no backup, so opsie doesn't warn about them
every_days = 1          # Days between scheduled backups (1–30; 1 = nightly, 7 = weekly)
at = "03:30"            # Scheduled backup time (HH:MM in server time zone)
stop = true             # Stop each app while copying for clean database backups
keep_remote = 0         # Remote backups kept per app; 0 keeps all copies
ssh = ""                # SSH destination: "user@host:folder" (dedicated to this server)
ssh_port = 22           # SSH port for remote backup copy

[backup.s3]             # S3-compatible object storage (AWS, R2, B2, Wasabi, MinIO)
endpoint = ""           # Example: "https://s3.eu-central-003.backblazeb2.com"
region = ""             # Use "auto" for Cloudflare R2
bucket = ""
prefix = ""             # Bucket folder dedicated to this server
key_id = ""             # Write key; keep_remote also needs list and delete
secret = ""

[docker]
public_ports = []       # Intentionally public ports, e.g. ["game-server:27015/udp"]

[logs]
hide = []               # Left out where all logs are together, e.g. ["minecraft", "sudo"]

[images]
check = true            # Check registries for newer image digests every 6 hours

[updates]
apps = []               # Apps to update every night, e.g. ["wiki", "chat"]; empty = manual only
at = "04:30"            # Time of those updates (HH:MM in server time zone)

[agents]
claude_limits = false   # Query Anthropic for Claude plan limits using Claude Code login
openrouter_key = ""     # Single key "sk-or-..." or list ["sk-or-...", "work=sk-or-..."]
check = true            # Warn and alert when a key is low, empty, or rejected
low_percent = 10        # Low-credit warning threshold percent (0 disables)

[sites]
check = true            # Monitor all Cloudflare Tunnel hostnames over HTTPS
extra = []              # Additional URLs to monitor, e.g. ["https://example.com"]
visit_minutes = 2       # Check interval while healthy (1–60)
slow_seconds = 5        # Response time warning threshold in seconds (0.5–60)
alert_after_minutes = 2 # Duration before alerting (0–30; 0 = first failure)

[thresholds]            # Percentages (0–100), except load (per CPU core)
disk_warn = 85
disk_crit = 95
memory_warn = 90
memory_crit = 97
swap_warn = 60
load_warn = 1.5
load_crit = 3

[mcp]
listen = "127.0.0.1:7337" # Loopback/private host:port or "unix:/run/opsie-mcp/mcp.sock"
public_url = ""           # Web address that leads to opsie, e.g. "https://mcp.example.com"; "" finds it in your Cloudflare Tunnel
allow_mutate = false      # Allow routine fix tools over MCP
allow_destructive = false # Allow high-risk / lockout-risk tools over MCP
confirm_approvals = false # Approving an agent's action also takes your passkey
```

For `[notify]` alert settings, see [Background checks and alerts](background-checks.md#notification-channels).

## Live reload and legacy keys

- opsie watches `config.toml` and applies edits automatically while running.
- For `[mcp]`, changes to `public_url` and `confirm_approvals` apply immediately; changing `listen`, `allow_mutate`, or `allow_destructive` requires restarting `opsie-mcp.service`.
- Legacy keys from opsie 1.2 and earlier (`theme`, `background`, `[charts]`) are ignored safely and can be removed at any time.
