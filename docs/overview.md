# Now

opsie opens on **Now**. When something needs you, the title says how many things do, and a banner below it, in the color of the worst, names them: the worst first, then the rest. It's one item like any other: open it for **Needs you**, the list of all of them, problems before warnings, each with a mark that says how bad it is: ✗ for a problem, ▲ for a warning. Open one for what it means and what you can do about it, like **Restart** for a failed service or **Install 2 updates**; anything that changes the server asks first. Going back goes to the list, and from there to Now. When you've dealt with one, it's gone from the list at the next check.

**Tomorrow** (`z`, in a warning's details) puts it off for a day. It moves down to **Worth knowing**, where you can open it to bring it back. Problems can't be put off, and a warning that becomes one is back at once. It's only put off here: alerts still go out as before.

Below that is **The last 24 hours**: CPU, memory, network and disks on one scale of time, each with its reading now and its highest. Under them, **What happened** lists the latest of the last day's restarts, warnings, backups and the busiest stretch, with when; open it for all of them. With [background checks](background-checks.md) off there's no history, so the charts show the time since you opened opsie. Open a chart for its **last hour, 24 hours and 7 days**, each with its scale, its times, its average, and its highest with when it was; a disk that creeps up slowly gets a zoomed scale so the climb shows. CPU also lists its **busiest** stretches of the week: the longest it spent at 80% or more. With no history yet, a chart shows what opsie has seen since it opened and offers **Turn on background checks**.

**Worth knowing** is news that needs nothing from you, like a newer image or who can log in. **Fine** names the checks that found nothing; open it for what each one saw.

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
