# Overview

**Overview** is the first page you see when you open opsie. It summarizes server health, shows charts, and lists problems that need action.

## Charts and summary line

The top of Overview displays four charts: **CPU**, **Memory**, **Network**, and **Drive**.

- Charts show the last hour by default. Press `h` (or tap the range label) to switch between `live`, `1h`, `12h`, `24h`, and `7d`.
- Columns turn amber above the warning threshold and red above the problem threshold.
- Click a chart's title or press its number key (`2`–`5`) to open its full page.
- Press `←`/`→`, click, or drag along any chart to move through time. Press `[` or `]` to jump between recorded events.
- When you view a past time, the figures, **CPU / Memory / Network by app**, and **Last 24 hours** update to match that moment.

The summary line under the charts reports current health (for example, `One problem and two warnings.`). If the main disk is filling up fast enough to run out of space within 14 days, a second line predicts when it will be full.

Without [background checks](background-checks.md) enabled, opsie has no saved history and charts show only readings collected since you opened the dashboard.

## What needs you

Below the summary line, **What needs you** lists active issues, worst first:

- **Red** indicates a problem (failed service, unhealthy container, critical disk/memory usage, down site).
- **Amber** indicates a warning (pending security updates, expiring storage, elevated load).

Overview shows the top five rows. If more exist, a sixth row opens the full list.

Warnings of the same kind share one row, such as `3 containers are open to the internet`. Open it to see each one. Problems always have their own row, and background alerts are still sent one by one.

Press `enter` on any item to see what it means and run a fix directly (such as **Restart** or **Install all**). The card also has a choice that goes to the item on its own page. Resolved items disappear on the next check.

### What changed before a problem

If something changed in the hour before a problem started, its card says so: `Before this  Updated photos · 4m earlier`. Select it to see what was done.

- The card has one change: what was done to the same app or service, or else the latest. **Details** has up to five.
- It covers actions done from opsie or by an AI agent, backups, installed packages, and restarts of the server. Changes made by hand are not known.
- opsie says what happened before the problem, not what caused it.

### Snoozing warnings

To hide a warning for 24 hours, open it and select **Snooze** (or press `z`).

- Snoozed warnings move to **Worth knowing**, where you can un-snooze them at any time.
- Snoozing a shared row hides all of its warnings. To hide only one, open it from that row.
- Problems cannot be snoozed. If a snoozed warning worsens into a problem, it returns immediately.
- Snoozing affects only the dashboard display; background alerts continue normally.

## Activity and status sections

Below **What needs you**, Overview displays:

- **CPU, Memory, and Network by app:** The Docker apps using the most resources now (or at the selected past moment). These lists need [background checks](background-checks.md). While they are off, **Worth knowing** starts with a row to turn them on.
- **Last 24 hours:** Restarts, installed packages, warnings, out-of-memory kills, backups, and busy periods. For a restart of the server, it shows how long the server was off. Open any event to jump to its time on the charts. When the charts show 7 days, this list does too.
- **Worth knowing:** Informational items that need no immediate action (such as newer Docker images or SSH key counts).
- **Everything that happened:** Complete list of recent events and opsie job runs.
- **Everything that's fine:** All health checks that passed, with their current readings.

## Health checks

opsie runs the following checks every 30 seconds (configurable via `check_seconds`):

| Check | What it verifies |
|---|---|
| CPU load, memory, swap | Load per CPU core, available memory, and swap usage against configured thresholds |
| Disks | Used space and inode usage on all real filesystems, and drives that do not respond |
| Services | Systemd units in the `failed` state |
| Containers | Unhealthy Docker containers, restart loops, crashed containers, and Docker not responding. Containers you stopped are not issues |
| Restart required | Whether an installed package update (such as a kernel) requires a reboot |
| SSH login | Whether SSH password authentication or root password login is enabled |
| SSH keys | Number of authorized SSH keys per user |
| Firewall | Whether `ufw` or `nftables` is active and how many rules exist |
| Clock | Whether network time synchronization (NTP) is enabled and synchronized |
| Passwordless sudo | Whether your user account has passwordless `sudo` access |
| Updates | Pending security updates, stale package lists, automatic update status, and services still using outdated libraries |
| Failed logins | SSH login attempts in the last 24 hours and whether `fail2ban` is active |
| Docker ports | Container ports published to the internet bypassing `ufw` (databases are flagged as problems) |
| Container logs | Docker containers with unlimited log sizes or very large log files |
| Scheduled updates | For apps with [scheduled updates](docker.md#scheduled-updates): how the last ones went, and whether the background checks that make them are running |
| Nightly backups | Whether scheduled backups ran, passed verification, and uploaded to remote storage |
| Apps without a backup | Compose apps that are not on the backup schedule and have no backup from the last 30 days |
| Tunnel | Whether `cloudflared` is running, connected, and able to reach local apps |
| Sites | Whether each tunnel hostname and extra site responds quickly with a valid TLS certificate |
| Background checks | Whether `opsie.service` is active and able to send alerts |
| New images | Whether any running container image tag has a newer digest on its registry (informational only) |
| AI agent spending | Whether any OpenRouter key is low on credits, exhausted, or rejected |

Open any check row to inspect details or take action (including restarting a service, fixing a setting, or scheduling a server reboot).
