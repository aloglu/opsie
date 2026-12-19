# CPU, memory and services

## CPU

The chart is how busy the processors are, live or over the last 12 or 24 hours (`h`), with the load. Beside it is each **core**; with more than eight, the busiest. **Processes** has the twenty busiest, with the memory each holds and the service or container it's part of, and **N more** opens the rest.

Open a process for its command line and start time, to ask it to stop or force it to, or to lower its priority so it yields to everything else. If it belongs to a service or container, there's a link straight to that, since stopping the service is usually the better move.

opsie checks the process is still the same one before signalling it (a reused PID won't be hit), and won't touch PID 1, kernel threads, its own session, or the main process of a service the server needs.

## Memory

Beside the day's chart, **Where it is** adds up to all of it: what the **processes** hold of their own, **files in memory**, the **kernel**'s own, the **cache**, and what's **free**, with swap if there is any. Files in memory are tmpfs folders like `/tmp` and `/dev/shm`: no process holds them, so the list of processes won't show them, and they stay until they're deleted or the server restarts. **Folders kept in memory** names each with what's in it. The cache is files read from disk and kept in case they're needed again; it's given back the moment something needs the room, so it doesn't count as in use.

**Processes** are the same as on CPU, biggest first.

**Killed for running out** is there when Linux ended a process in the last week because there was no memory left: whose it was, how often, and whether it reached a limit of its own (a container's, say) or the whole server ran out. Open one for each time it happened. If it was its own limit, raise it in its compose file; if the server ran out, what was killed isn't always what filled it, so move Overview's chart to that time to see what used the memory. It comes from the kernel's log, so it needs admin access.

## Services

The **Services** page has everything that runs here, what's in trouble first:

- Your **apps**, the Docker projects and containers, a tile each: see [Apps](docker.md).
- **System services**, systemd's view: failed ones first, then what's running, the busiest first, with its CPU (100% is one core), its memory and how long it's been up. Open one for its last day of CPU and memory, and to restart, reload, start or stop it, choose whether it starts at boot, clear a failure, or read its **log** from the journal. `l` goes straight to the log of what's selected.
- **Enabled, not running**: services that start at boot but aren't up now.
- **Scheduled jobs**: timers and cron together, by when they run next. Timers can be run right away. Cron's are the jobs in `/etc/crontab`, `/etc/cron.d`, users' own crontabs and the `cron.daily`-style folders, each with its schedule in words, who it runs as and the file it's in, in its details; they're for looking only. If cron isn't installed or isn't running, it says so, since then none of them run: Debian leaves these files around even when systemd timers do the work.

opsie won't stop or disable the services that keep the server reachable (SSH, networking, DNS, dbus, logind, the journal), nor the sockets they listen with; it only restarts them. Restarting Docker asks first, because it briefly stops every container.

## The server itself

In **Settings → System**:

- **Restart or shut down** says how long the server has been up, its system, kernel, cores and memory. Restart it now, at 04:00 or at a time you choose, or shut it down now or at a time. Restarting or shutting down now counts down for ten seconds after you say yes, and either can be cancelled until a set time comes. Shutting down stops every app, and on most servers you rent only the provider's control panel can turn it back on, so opsie says that before it asks.
- **Clock**: change the time zone (type a city like `Istanbul` or the full name like `Europe/Istanbul`; opsie shows the time there as you type) and turn on time sync when it's off. Cron jobs, the nightly backups and set restarts follow the zone.

Both are also in Find (`/`). Who's logged in is on [Security](security-and-updates.md).
