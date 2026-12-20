# Configuration

You can edit every opsie setting inside the dashboard on the **Settings** page (`0`) or directly in `config.toml`.

## Using the Settings page

- Settings are grouped into alphabetical sections (**Agents**, **Alerts**, **Backups**, **Customize**, **MCP**, **Monitoring**, **System**, **Updates**).
- Unchanged values display **default**. Secrets and tokens display masked.
- Press `←` or `→` (or tap `<` and `>`) to adjust toggles, choices, and thresholds directly.
- Press `enter` to open any setting, view its explanation, or edit text values.
- Saving updates only that single line in `config.toml`, preserving your comments and formatting.

Under **Customize**:

- **Design:** Choose between `blocks`, `ribbon`, and `horizon`.
- **Animations:** Enable or disable smooth value and chart gliding. Turning animations off makes updates jump immediately, reducing CPU and terminal output further.
- **Graph range:** Default chart span (`live`, `12h`, or `24h`).
- **Refresh interval:** How often live metrics refresh (`refresh_seconds`).

## `config.toml` reference

Run `opsie paths` to find your `config.toml` path (typically `~/.config/opsie/config.toml`). Every field is optional; defaults are shown below.

```toml
refresh_seconds = 1     # Live stats refresh interval in seconds (0.5–60)
check_seconds = 30      # Health check interval in seconds (5–3600)
design = "blocks"       # Visual design: "blocks", "ribbon", or "horizon"
motion = true           # Smooth gliding animations; false jumps immediately
graphs = "live"         # Default chart range: "live", "12h", or "24h"
apps_dir = "~/apps"     # Directory containing Docker Compose project folders

[backup]
dir = "~/opsie-backups" # Local backup directory
keep = 5                # Local backups kept per app (1–100)
encrypt_to = ""         # age public key (age1...); manage in Settings → Backups
nightly = []            # Scheduled apps, e.g. ["wiki", "chat"]; empty = manual only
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

[images]
check = true            # Check registries for newer image digests every 6 hours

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
secret = ""               # OAuth 2.1 passphrase (set via Settings → MCP or `opsie mcp --init`)
allow_mutate = false      # Allow routine fix tools over MCP
allow_destructive = false # Allow high-risk / lockout-risk tools over MCP
```

For `[notify]` alert settings, see [Background checks and alerts](background-checks.md#notification-channels).

## Live reload and legacy keys

- opsie watches `config.toml` and applies edits automatically while running.
- For `[mcp]`, passphrase (`secret`) changes apply immediately; changing `listen`, `allow_mutate`, or `allow_destructive` requires restarting `opsie-mcp.service`.
- Legacy keys from opsie 1.2 and earlier (`theme`, `background`, `[charts]`) are ignored safely and can be removed at any time.
