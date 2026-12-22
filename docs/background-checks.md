# Background checks and alerts

opsie can monitor your server while the dashboard is closed by running an optional systemd service (`opsie.service`).

## Turning on background checks

Open **Background checks** (on **Overview** or in **Settings → Monitoring**) and select **Turn on**.

This installs `opsie.service`, which:

- Runs health checks every 30 seconds (`check_seconds`).
- Records system, app, service, and site history for charts and time travel.
- Sends alerts when problems occur and when they recover.
- Runs scheduled app backups (if configured).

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
- While a backup has an app stopped, opsie does not alert about that app, its sites, or its tunnel. If they are still down 2 minutes after the backup, opsie alerts as usual.

## Notification channels

Configure alerts in **Settings → Alerts** or under `[notify]` in `config.toml` (the service reloads changes automatically), then use **Send test**:

```toml
[notify]
ntfy_url = "https://ntfy.sh/pick-a-long-secret-name" # ntfy.sh or self-hosted ntfy URL
ntfy_token = ""                                      # optional auth token for protected ntfy
telegram_token = ""                                  # bot token from @BotFather
telegram_chat = ""                                   # target chat ID
webhook_url = ""                                     # receives JSON POST: {"title","text","lines","level"}
level = "warn"                                       # "warn" or "crit" (problems only)
logins = "new"                                       # SSH login alerts: "new", "all", or "off"
weekly = ""                                          # weekly summary schedule, e.g. "sun 18:00"
quiet_hours = "23:00-08:00"                          # suppress warnings during these hours
repeat_hours = 12                                    # reminder interval; 0 disables reminders
```

### SSH login alerts and weekly summaries

- **`logins = "new"` (default):** Alerts when someone logs in over SSH from a previously unseen IP address, showing the account and SSH key. Existing addresses are learned quietly on first run and forgotten after 90 days of inactivity.
- **`weekly = "sun 18:00"`:** Sends a weekly report covering uptime, incidents, open issues, average and peak CPU/memory, free disk space, and backup status. Use **Send summary** in Settings to preview one immediately.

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

Enable it automatically at SSH login via **Background checks → Show at login**, or run:

```bash
opsie motd --install
```

To remove it later:

```bash
opsie motd --remove
```

This adds a clearly marked block to your login shell profile (`~/.profile`, `~/.bash_profile`, `~/.zprofile`, or fish `conf.d`) without modifying the rest of the file.
