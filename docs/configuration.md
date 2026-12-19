# Configuration

The **Settings** page changes everything below from inside opsie: pick a theme, paste an ntfy topic or a Telegram token, set quiet hours or thresholds. Each value is checked as you type, and saving changes only that line of `config.toml`, keeping your comments and the rest of the file as they were. Tokens show masked. Its sections are in alphabetical order. **Customize** is how opsie looks: its theme, background and charts. **Changed from default** lists every setting that isn't its default, each of which is also in its own section; values that are defaults are dim everywhere. Under **opsie**, **Version** shows which opsie is running and whether a newer one is out; open it to check now instead of waiting for the daily check, and to update; **Keys** shows every key, and **Quit opsie** closes it.


`opsie paths` shows where `config.toml` lives. Every setting is optional:

```toml
refresh_seconds = 2     # how often live stats update
check_seconds = 30      # how often the health checks run
design = "classic"      # how everything is drawn; Settings lists the designs
theme = "dusk"          # dusk, or one of your own; see below
background = "auto"     # auto asks the terminal; or say dark or light
apps_dir = "~/apps"     # where your apps' folders are

[charts]
style = "bars"          # bars, braille, line or dense
cpu = "same"            # a style of its own for one reading, or the same as the rest
memory = "same"
network = "same"
disk = "same"
levels = true           # columns past a warning in its color; false for one color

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
deepseek_key = ""       # show a DeepSeek account's balance
check = true            # warn and alert when a key runs low, runs out or is refused
low_percent = 10        # percent of a key's limit or the account's credits left that counts as low; 0 for never
low_balance = 1         # a balance, in the account's currency, that counts as low; 0 for never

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
secret = ""               # OAuth 2.1 passphrase (set via Settings -> MCP server or `opsie mcp --init`)
allow_mutate = false      # allow routine fix tools over MCP
allow_destructive = false # allow high-risk / lockout-risk tools over MCP
```

### Themes

opsie comes with one theme, `dusk`, made for the redesign. `opsie themes` shows each theme you have: its card, its statuses, its chart colors and how a reading turns past its warning.

Colors in a theme have jobs, and every page uses them the same way:

- **accent** is the selection, and **nav** is what you can press: the page you're on, keys and links.
- **ok**, **info**, **warn** and **danger** say how things are, and nothing else uses them.
- Charts have a hierarchy. The reading that matters most is **primary**, the one beside it (out next to in, written next to read) is **secondary**, and the rest is grey.
- A reading with a warning line, like how busy the CPU is or how full a disk is, is **primary** up to the line, **warn** past it and **danger** past the problem line. A chart's column, or a bar, is one color all the way, for how high it went, so the times something went past its line stand out whole. To have every chart one color, turn **Warning colors** off under Customize in the settings (`levels = false` under `[charts]`). A number is plain until it passes the warning, then **warn**, then **danger**. The thresholds are the ones under `[thresholds]`; the agents' limits warn at 70% used and are a problem at 90%.
- **parts** tell the parts of a whole apart, like the folders filling a disk or where the memory goes. A part keeps its color everywhere it shows up, so the bar and the list under it read as one.

A theme is a file. To make your own, copy [`dusk.toml`](../internal/tui/themes/dusk.toml) to `~/.config/opsie/themes/<name>.toml`, change what you like, and pick it in **Settings → Theme** or with `theme = "<name>"`. Every key is optional: what your theme leaves out is dusk's. `[colors]` is for dark terminals and `[light]` for light ones; a color you give in `[colors]` but not in `[light]` is made from the dark one, deepened until it reads on white. `corners` is `round`, `square` or `double`, and `bars` is `thin`, `solid` or `block`. A theme that can't be read falls back to dusk, and a `theme` setting from before the redesign (like `dracula`) quietly means dusk.

The selected line has a bar at its left edge in the theme's accent, over a band a little lighter than your terminal's background (a little darker on a light one): a lift of the background, not a color, so it reads the same in any terminal. The page you're on, in the rail or along the bottom of a phone, and the group of settings you're in have the same band. When the selection is a whole section (a disk, an agent), it gets the bar and its title takes the color, but nothing is drawn over the chart or bar inside.

The colors are fitted to your terminal's background, which opsie asks the terminal about. If your terminal doesn't answer, they're moved to a middle brightness that reads on both but is duller, and the band is a solid grey one with dark text on it; set `background` to `dark` or `light` to fix that.

### Charts

`[charts]` picks how the charts are drawn. `style` is for all of them, and `cpu`, `memory`, `network` and `disk` give one reading a style of its own:

| Style | What it draws |
|---|---|
| `bars` | solid bars, one reading to a column |
| `braille` | a fine dotted line |
| `line` | a drawn line, rounded when the theme's corners are |
| `dense` | bars at twice the detail: two readings to a column, in half-height steps |

`memory` covers swap too, and `disk` covers what the disks read and write and how full they are. The styles apply to the live charts and to the last day and week. A chart one row tall is always bars. In every style a column whose reading passed its warning is the warning's color, top to bottom; `levels = false` keeps every chart one color. The styles other than `bars` are drawn with [ntcharts](https://github.com/NimbleMarkets/ntcharts).

Text and the background stay your terminal's own. Changes to `config.toml` are picked up while opsie runs (for `[mcp]`, passphrase changes take effect immediately, while `listen` and permission changes require restarting `opsie-mcp.service`).
