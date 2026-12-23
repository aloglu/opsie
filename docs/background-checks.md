# Background checks and alerts

opsie can monitor your server while the dashboard is closed by running an optional systemd service (`opsie.service`).

## Turning on background checks

Open **Background checks** (on **Overview** or in **Settings → Monitoring**) and select **Turn on**.

This installs `opsie.service`, which:

- Runs health checks every 30 seconds (`check_seconds`).
- Records system, app, service, and site history for charts and time travel.
- Sends alerts when problems occur and when they recover.
- Pings a service outside the server, which alerts you if the server goes down (optional).
- Runs scheduled app [backups](backups.md#scheduled-backups) and [updates](docker.md#scheduled-updates) (if configured).

The service runs as `root` from a root-owned copy of the binary at `/usr/local/libexec/opsie/opsie`, keeping its status and history in `/var/lib/opsie`. `opsie update` refreshes this binary automatically.

## Alert behavior

To avoid noisy notifications:

- An issue must fail on **two consecutive checks** before alerting, and pass on two consecutive checks before sending a recovery notice.
- On service startup, existing issues are grouped into one summary message.
- Escalations (a warning becoming a problem) alert immediately. Ongoing issues remind you every `repeat_hours` (default: 12 hours; `0` disables reminders).
- A problem that improves to a warning for 10 checks (5 minutes) and then gets worse again alerts again.
- During `quiet_hours`, only **problems** are sent; warnings wait until quiet hours end.
- Each notification channel is tracked on its own. If one channel fails, opsie retries that channel only. Login alerts and weekly summaries wait up to 24 hours for a channel that is down.
- If a check cannot run, opsie does not report its earlier issues as recovered.
- If Docker is enabled but does not respond, opsie sends one alert for Docker instead of one for each app.
- While a backup has an app stopped, opsie does not alert about that app, its sites, or its tunnel. If they are still down 2 minutes after the backup, opsie alerts as usual. The same applies while a scheduled update has an app stopped.
- If you stop an app, opsie does not alert about its site and does not visit it until the app runs again. This works for sites that a Cloudflare Tunnel leads to a container on this server, by its name, its Compose service, or a network alias. If the app crashes, or its container is removed (`docker compose down`), opsie alerts as usual.
- [Scheduled updates](docker.md#scheduled-updates) send one message a night, and only if there is something to tell.

## What an alert looks like

```text
🔴 📦 minecraft keeps restarting
The container keeps crashing and Docker keeps restarting it (14 times so far).
Its logs usually say why.

Image: itzg/minecraft-server. Status: restarting.

In opsie: Logs, Restart

Server: harbor
```

- **The title says what happened.** The first picture is how bad it is: 🔴 needs you now, 🟡 needs a look, 🟢 is fine again, 🔵 is good to know. The second picture is what it is about, such as 📦 an app, 💽 a disk, 🌐 a site, or 🔑 a login.
- **The first line is the most important fact.** Open the alert to read the rest: the details, what opsie can do about it, and which server it is from.
- **One problem is one notification.** Its reminders and its recovery take the place of the first alert, so a problem that is over does not stay red on your phone. The recovery says what was wrong and for how long. This works in the browser and on Android, with an ntfy server from version 2.16 and the Android app from version 1.22.2. On an iPhone, and in Telegram, each one is a new message.
- **Several problems at once are one message.** The title names the worst one and says how many more there are. What there is to say about the worst one comes first, then the others.

## Notification channels

Configure alerts in **Settings → Alerts** or under `[notify]` in `config.toml` (the service reloads changes automatically), then use **Send test**:

```toml
[notify]
ntfy_url = "https://ntfy.sh/pick-a-long-secret-name" # ntfy.sh or self-hosted ntfy URL
ntfy_token = ""                                      # optional auth token for protected ntfy
telegram_token = ""                                  # bot token from @BotFather
telegram_chat = ""                                   # target chat ID
webhook_url = ""                                     # receives a JSON POST; see "Webhook"
level = "warn"                                       # "warn" or "crit" (problems only)
logins = "new"                                       # SSH login alerts: "new", "all", or "off"
weekly = ""                                          # weekly summary schedule, e.g. "sun 18:00"
quiet_hours = ""                                     # suppress warnings in these hours, e.g. "23:00-08:00"
repeat_hours = 12                                    # reminder interval; 0 disables reminders
heartbeat_url = ""                                   # asked for every minute; see "Server-down alert"
```

### Webhook

opsie sends this to `webhook_url`:

| Field | Content |
|---|---|
| `title` | What happened, without the pictures |
| `text` | The whole message with its title, for services that show only this field |
| `lines` | The most important facts |
| `details` | The rest |
| `level` | `crit`, `warn`, `ok`, or `info` |
| `about` | What it is about, such as `app`, `disk`, `site`, `login`, or `agent` |
| `server` | The server it is from |
| `thread` | The same for all messages about one problem; empty if there is only one message |
| `link` | A page about it, such as the one that [approves an AI agent's action](mcp.md#approving-actions-on-your-phone); usually empty |

### Server-down alert

opsie runs on your server, so it cannot alert you when the whole server is down. A service outside your server can. This alert is optional.

1. Make a check at a service such as [healthchecks.io](https://healthchecks.io), Better Stack (heartbeat), or an Uptime Kuma on another machine (push monitor). Set its period to 1 minute and its grace time to about 5 minutes.
2. Copy its ping address to **Settings → Alerts → Server-down alert** (`heartbeat_url` under `[notify]`).
3. Select **Send test** and make sure that the service received the ping.

While background checks are on, opsie asks for that address every minute. When the pings stop, the service alerts you.

- **The service must send its alerts through something that is not on this server.** For example, an ntfy server that you host here goes down with the server. opsie warns you if the ping address itself is on this server.
- If opsie cannot reach the service for 5 minutes, **Background checks** shows a warning.
- Keep the address private. Anyone who has it can report that your server is up.
- If you turn off background checks, pause the check at the service too. If you do not, the service alerts you.

### SSH login alerts and weekly summaries

- **`logins = "new"` (default):** Alerts when someone logs in over SSH from a previously unseen IP address, showing the account and the SSH key, and what to do if it was not you. Existing addresses are learned quietly on first run and forgotten after 90 days of inactivity.
- **`weekly = "sun 18:00"`:** Sends a weekly report. Its title says how the week was, and its first lines say what needs attention now. Open it for incidents, average and peak CPU and memory, free disk space, backups, and uptime. Use **Send summary** in Settings to preview one immediately.

## Recorded history

When `opsie.service` runs, it records compact metrics every minute in `/var/lib/opsie`:

| Data | Retention | Typical size | Purpose |
|---|---|---|---|
| System CPU, RAM, swap, load, network, disk | 8 days | ~1.5 MB | Overview, CPU, Memory, Network, and Storage charts |
| Per-app CPU, memory, and network | 24 hours | ~2–3 MB | App detail charts and time-travel rankings |
| Per-service CPU and memory | 24 hours | ~2–3 MB | Systemd service detail charts |
| Site HTTP response times | 24 hours | ~250 KB (10 sites) | Site latency and downtime charts |

To keep dashboard startup fast, opsie maintains binary sidecar files (`metrics.bin`, `apps.bin`, `services.bin`) beside the `.jsonl` logs. The dashboard memory-maps (`mmap`) these sidecars directly without parsing JSON, falling back transparently to `.jsonl` if a sidecar is missing or older.

Per-app and per-service metrics are read directly from Linux control groups (cgroups) in milliseconds rather than calling `docker stats` or `systemctl`. Note:

- Containers using `network_mode: host` have no isolated container network counters.
- Servers running cgroups v1 record per-app CPU only.

## Login summary (`opsie motd`)

`opsie motd` prints a short server status summary (overall health, uptime, memory, disk, and up to three active issues) in a few milliseconds by reading the latest background check state.

Enable it automatically at SSH login via **Settings → Customize → Login summary**, or run:

```bash
opsie motd --install
```

To remove it later:

```bash
opsie motd --remove
```

The setting is **on** only while the block is there and the opsie it runs still exists. Terminals that are already open do not show the summary; it appears at the next login.

This adds a clearly marked block to the profile of the shell you log in with (`~/.profile`, `~/.bash_profile`, `~/.zprofile`, or fish `conf.d`) without modifying the rest of the file.
