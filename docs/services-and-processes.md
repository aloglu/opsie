# CPU, memory, and services

## CPU

The **CPU** page shows processor utilization (press `h` to change the range) and system load.

- **Cores:** Displays each CPU core's current usage. On servers with more than 8 cores, it shows the busiest cores.
- **Processes:** Lists the 20 busiest processes by CPU, with memory usage and the systemd service or Docker container each belongs to. Open **N more** to view the rest.

Open any process to view its command line and start time, or to:

- Ask it to stop (`SIGTERM`) or force-stop it (`SIGKILL`).
- Lower its scheduling priority (`renice`) so other workloads run first.
- Jump directly to its parent systemd service or Docker container.

### Process safety

Before sending a signal, opsie verifies that the process start time matches (preventing signals to a reused PID). opsie refuses to signal PID 1, kernel threads, its own session, or the main process of critical system services.

## Memory

The **Memory** page shows RAM usage over time alongside a **Breakdown**:

- **Processes:** Memory held directly by running processes.
- **Files in memory:** Files stored in RAM-backed `tmpfs` mounts (such as `/tmp` and `/dev/shm`). These stay in RAM until deleted or rebooted and do not appear under any process. **Folders in memory** lists each mount and its size.
- **Kernel:** Memory used by the Linux kernel itself.
- **Cache:** Disk files cached in RAM for speed. Linux reclaims cache automatically when applications need memory, so cache does not count as used memory.
- **Free** and **Swap:** Unused RAM and active swap space.

**Processes** lists the top memory consumers, largest first.

### Out-of-memory kills

When the Linux kernel terminates a process because memory ran out during the past 7 days, **Out of memory** appears on the Memory page (requires admin access to read the kernel log).

Each entry shows which process was killed, how many times, and whether it hit:

- **Its own limit** (for example, a Docker container memory limit) — increase the limit in its Compose file.
- **Server-wide exhaustion** — move Overview's chart to the kill timestamp to see which workload filled memory.

## Services

The **Services** page lists everything running on the server, with failing items first:

- **Apps:** Docker Compose projects and standalone containers. See [Apps (Docker)](docker.md).
- **System services:** Running systemd services, busiest first (CPU where 100% equals one core, memory, and uptime). A failed service appears above the lists, with everything else on this page that needs you. Open a service to view its 24-hour CPU and memory chart, restart, reload, start, stop, enable or disable at boot, clear a failure, or view its journal log (`l` jumps straight to logs).
- **Not running:** Services configured to start at boot that are currently stopped.
- **Scheduled jobs:** Systemd timers and cron jobs sorted by next run time. You can trigger systemd timers immediately. Cron entries read `/etc/crontab`, `/etc/cron.d`, user crontabs, and `cron.daily`-style directories and are view-only. If the `cron` daemon is not installed or stopped, opsie warns you because those cron files will not run.

### Protected services

opsie refuses to stop or disable services and sockets required to keep the server reachable (SSH, networking, DNS, D-Bus, `systemd-logind`, and `systemd-journald`); it allows restarting them only. Restarting Docker requires confirmation because it temporarily stops all containers.

## Server power and clock

Open **Settings → System** (or press `/` and search) for host-level controls:

- **Restart:** Displays uptime, OS, kernel, CPU cores, and RAM. Restart immediately (with a 10-second cancellable countdown) or schedule a time such as `04:00`. You can cancel a scheduled restart until it runs.
- **Shut down:** Shut down immediately (with the same countdown) or at a time. Only one of the two can be scheduled: scheduling a shutdown replaces a scheduled restart, and the other way round. Shutting down warns you that most cloud VPS instances require the provider's web console to boot again.
- **Clock:** Search and set the server's time zone (for example, `Istanbul` or `Europe/Istanbul`) while previewing the local time, and enable network time sync (NTP). Cron jobs, nightly backups, and scheduled restarts follow the server time zone.
