# Configuration

The **Settings** page changes everything below from inside opsie: paste an ntfy topic or a Telegram token, set quiet hours or thresholds. Each value is checked as you type, and saving changes only that line of `config.toml`, keeping your comments and the rest of the file as they were. Tokens show masked. Settings you haven't changed say **default**. They're all on the page, in sections by what they're about, in alphabetical order: agents, alerts, backups, and so on. `←` and `→` (or a tap on its arrows) change the selected one where there are values to go through, like on and off or a threshold; `enter` opens it, to choose or type there. The first row of **Updates** shows which opsie is running and whether a newer one is out; open it to check now instead of waiting for the daily check, and to update. Under **Customize**, **Design** is how everything is drawn, **Animations** has figures and charts glide to each new reading (off, they jump, which takes about half as much of the CPU and sends much less to a phone), and **Refresh interval** is how often CPU, memory and network are read.

`opsie paths` shows where `config.toml` lives. Every setting is optional:

```toml
refresh_seconds = 1     # how often live stats update
check_seconds = 30      # how often the health checks run
design = "blocks"       # how everything is drawn; Settings lists the designs
motion = true           # figures and charts glide to each new reading; false: they jump
graphs = "live"         # what the graphs show: "live", or the last "12h" or "24h"
apps_dir = "~/apps"     # where your apps' folders are

[backup]
dir = "~/opsie-backups" # where app backups go
keep = 5                # backups kept per app
encrypt_to = ""         # an age public key; set it in Settings → Backups
nightly = []            # apps backed up on a schedule, like ["wiki"]; none means only when you ask
every_days = 1          # days between those backups: 1 is every night, 7 once a week
at = "03:30"            # when
stop = true             # stop each app while it's copied
keep_remote = 0         # copies of each app kept off the server; 0 keeps them all
ssh = ""                # copy backups to user@host:folder, a folder of this server's own
ssh_port = 22

[backup.s3]             # or to S3-compatible storage
endpoint = ""           # like "https://s3.eu-central-003.backblazeb2.com"
region = ""             # "auto" for R2
bucket = ""
prefix = ""             # a folder in the bucket, this server's own
key_id = ""             # a key that can write; keep_remote also needs list and delete
secret = ""

[docker]
public_ports = []       # ports meant to be public, like ["game-server:27015/udp"]

[images]
check = true            # ask registries about newer images every 6 hours

[agents]
claude_limits = false   # ask Anthropic for the Claude plan's limits, with Claude Code's login
openrouter_key = ""     # show what an OpenRouter key has spent; several as ["sk-or-…", "work=sk-or-…"], a name before = is optional
check = true            # warn and alert when a key runs low, runs out or is refused
low_percent = 10        # percent of a key's limit or the account's credits left that counts as low; 0 for never

[sites]
check = true            # visit every tunnel hostname
extra = []              # more addresses, like ["https://example.com"]
visit_minutes = 2       # how often each site is visited while it's fine
slow_seconds = 5
alert_after_minutes = 2 # how long a site stays down or slow before it alerts; 0 = first bad visit

[thresholds]            # percentages, except load (per CPU core)
disk_warn = 85
disk_crit = 95
memory_warn = 90
memory_crit = 97
swap_warn = 60
load_warn = 1.5
load_crit = 3

[mcp]
listen = "127.0.0.1:7337" # loopback/private host:port or unix:/run/opsie-mcp/mcp.sock (for Cloudflare Tunnel / Tailscale Serve)
secret = ""               # OAuth 2.1 passphrase (set via Settings -> MCP or `opsie mcp --init`)
allow_mutate = false      # allow routine fix tools over MCP
allow_destructive = false # allow high-risk / lockout-risk tools over MCP
```

Changes to `config.toml` are picked up while opsie runs (for `[mcp]`, passphrase changes take effect immediately, while `listen` and permission changes require restarting `opsie-mcp.service`).

`theme`, `background` and `[charts]` from opsie 1.2 and before do nothing now, and can stay in the file or go.
