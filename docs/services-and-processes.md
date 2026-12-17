# System

The **System** page has what runs on the server: anything that failed first, then where the memory goes, the busiest processes, the services, timers and cron jobs, and the server itself, with its uptime, OS, kernel and who's logged in.

## Memory

**Memory** is one bar of where it all goes, so it adds up: what the **processes** hold of their own, **files in memory**, the **kernel**'s own, the **cache**, and what's **free**. Files in memory are tmpfs folders like `/tmp` and `/dev/shm`: no process holds them, so sorting processes by memory won't find them, and they stay until they're deleted or the server restarts. opsie names each one with what's in it. The cache is files read from disk and kept in case they're needed again; it's given back the moment something needs the room, so it doesn't count as in use. The process list says how much the processes it doesn't show hold between them.

## Services

opsie shows systemd's view: failed services first, then what's running with its memory and uptime, the timers with when they run next, and enabled services that aren't running right now. Open one to restart, reload, start or stop it, choose whether it starts at boot, clear a failure, or read its **log** from the journal in the same live viewer containers use. Timers can be run right away.

Below the timers, **Cron** lists the jobs in `/etc/crontab`, `/etc/cron.d`, users' own crontabs and the `cron.daily`-style folders, each with its schedule in words, when it runs next, who it runs as and the file it's in. It's for looking only. If cron isn't installed or isn't running, it says so, since then none of them run: Debian leaves these files around even when systemd timers do the work.

opsie won't stop or disable the services that keep the server reachable (SSH, networking, DNS, dbus, logind, the journal); it only restarts them. Restarting Docker asks first, because it briefly stops every container.

## Processes

**Busiest by CPU** lists the ten busiest processes, or by memory (`s`, or tap **Sort by memory**); **Show more** lists up to sixty. Each is shown with the service or container each one belongs to. Open one to see its command line and start time, ask it to stop or force it to, or lower its priority so it yields to everything else. If it belongs to a service or container, there's a link straight to that, since stopping the service is usually the better move.

opsie checks the process is still the same one before signalling it (a reused PID won't be hit), and won't touch PID 1, kernel threads, its own session, or the main process of a service the server needs.

## The server

**This server**, at the bottom of System, says when the server started, its time and zone, OS, kernel, cores, memory and who's logged in.

- **Started** opens **Power**: restart the server now, at 04:00 or at a time you choose, or shut it down now or at a time. Restarting or shutting down now counts down for ten seconds after you say yes, and either can be cancelled until a set time comes. Shutting down stops every app, and on most servers you rent only the provider's control panel can turn it back on, so opsie says that before it asks. A set restart or shutdown shows here and on Security until it happens.
- **Time** opens **Clock**: change the time zone (type a city like `Istanbul` or the full name like `Europe/Istanbul`; opsie shows the time there as you type) and turn on time sync when it's off. Cron jobs, the nightly backups and set restarts follow the zone.

Restarting and shutting down are also in Find (`/`), and on Security, under **Waiting for a restart**, when an update needs one. When more than one service still runs code an update replaced, **Restart N services** there restarts them one after another. It leaves out Docker, which is restarted on its own because it stops every container for a moment; what connections to the server go through, like cloudflared, Tailscale, WireGuard and the network itself, also restarted on its own because it could drop yours; and the few that only update with a restart of the server.
