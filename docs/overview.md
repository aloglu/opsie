# Now

opsie opens on **Now**, whose title says how many things need you. They come first, the worst at the top, with a mark that says how bad it is: ✗ for a problem, ▲ for a warning. The selected one is opened up, with what it means and buttons for what you can do about it:

- `⏎` does the first thing it offers, like **Restart** for a failed service or **Install 2 updates**. Anything that changes the server asks first.
- `w` shows its details, with everything else you can do about it.
- `z`, **Tomorrow**, puts a warning off for a day. It moves down to **Worth knowing**, where you can open it to bring it back. Problems can't be put off, and a warning that becomes one is back at once. It's only put off here: alerts still go out as before.

Below that is **The last 24 hours**: CPU, memory, network and disks on one scale of time, each with its reading now and its highest. The line under them marks **What happened**: restarts, warnings, backups and the busiest stretch; open it for the list. With [background checks](background-checks.md) off there's no history, so the charts show the time since you opened opsie. Open a chart for its **last 24 hours and 7 days**, with the low, average and high; a disk that creeps up slowly gets a zoomed scale so the climb shows.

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

Open any line to see what it means and what you can do about it: restart a failed service or clear its failure, restart or start a container, turn on time sync, or restart the server, now or at a quiet time like 04:00 (either asks first, and a scheduled restart can be cancelled until it happens).
