# Overview

opsie opens on **Overview**. The charts are at the top. The line under them says how things are, like "One problem and two warnings." When the main disk is filling up fast enough to be full within two weeks, the line under it says when.

**What needs you** is under it, worst first: each failed service, unhealthy container or pending restart on a row of its own, red for a problem and amber for a warning, with what's wrong. Five are there, and the last row opens the rest. Open one for what it means and what you can do about it, like **Restart** for a failed service or **Install all**; anything that changes the server asks first. It opens right there; **Open Memory**, or whichever page it belongs to, goes to that page. When you've dealt with one, it's gone at the next check. 

**Snooze** (`z`, in a warning's details) puts it off for a day. It moves down to **Worth knowing**, where you can open it to bring it back. Problems can't be put off, and a warning that becomes one is back at once. It's only put off here: alerts still go out as before.

**The charts** are of CPU, memory, network and drive, each with its reading. They're live; `h` shows the last 12 or 24 hours. A tap on a name, or the number beside it, goes to its page. `←` `→`, or dragging along a chart, move through the day, and `[` `]` go to when something happened: the readings, **CPU by app** and what's marked under **Last 24 hours** are then of that time, so you can see what a spike was. With [background checks](background-checks.md) off there's no history, so the charts show the time since you opened opsie. Past its warning line a column is amber, and past the problem line red.

**CPU by app** has the apps that used the most at that time. **Last 24 hours** lists the last day's restarts, warnings, backups and the busiest stretch; opening one goes to when it was.

**Worth knowing** is news that needs nothing from you, like a newer image or who can log in. **Everything that happened** has all that **Last 24 hours** had no room for, and **Everything that's fine** names the checks that found nothing, with what each one saw.

## The checks

| Check | Looks at |
|---|---|
| CPU load, memory, swap | load per core and available memory against your thresholds |
| Disks | space and inodes on every real filesystem |
| Services | systemd units in the failed state |
| Containers | unhealthy containers, restart loops, containers that exited with an error |
| Restart | whether an installed update (usually a kernel) is waiting for a reboot, and which packages |
| SSH login | whether passwords or root password logins are allowed |
| SSH keys | how many keys can log in, per user |
| Firewall | whether ufw or nftables is active, and how many rules it has |
| Clock | whether network time sync is on and synchronized |
| Passwordless sudo | whether your account gets root without a password |
| Updates | security updates waiting, stale package lists, whether automatic updates are on, services still running replaced libraries |
| Failed logins | SSH login attempts in the last day, and whether anything slows guessing down |
| Docker ports | each container with ports open to the internet, which ufw can't filter (databases count as problems) |
| Container logs | logs with no size limit, and logs that have grown large |
| Nightly backups | whether last night's backups were made, checked and copied off the server |
| Tunnel | whether cloudflared runs and is connected, and whether the apps behind its hostnames answer |
| Sites | whether each public hostname, and any extra site, answers visitors quickly and with a valid certificate |
| Background checks | whether the background service is on and checking, and whether alerts get through |
| New images | containers whose image tag now points at a newer image (news, never an alert) |

Open any line to see what it means and what you can do about it: restart a failed service or clear its failure, restart or start a container, turn on time sync, or restart or shut down the server, now or at a time like 04:00 (each asks first, and one that's set can be cancelled until it happens).
