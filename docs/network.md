# Network

The **Network** page charts what came in and went out, live or over the last 12 or 24 hours (`h`), each with its rate and the day's total. Under it:

- **Who uses it**: the containers that move the most, in and out.
- **Sites**: every public address, the tunnel's and the ones you added in Settings, with how fast it answered and the app it leads to. Open one for how fast it answered over the last day, and when it was down.
- **The way in**: the tunnel, with its connections and how long it's been up; the server's **addresses**, public and of each interface, and Tailscale's when it's there; and the **speed test**.

The speed test measures the server's connection against the nearest Cloudflare data center: the round trip, then download and upload on four connections each, for eight seconds or until it has moved 500 MB down and 250 MB up, whichever comes first. It only runs when you ask, shows its progress as it goes, and remembers the last twenty results.

The ports that are open are on [Security](security-and-updates.md), with the firewall's rules.

## Cloudflare Tunnel

If `cloudflared` runs here, as a container or a systemd service, the page shows it (and each app shows the hostnames that lead to it): whether it's connected and to which Cloudflare locations, and every public hostname with the app it leads to. opsie reads these from cloudflared's own log and status page, so it needs no Cloudflare account access. Open a hostname to see whether requests to it are failing and why ("nothing is listening on the app's port"), and jump to its app. The checklist warns when the tunnel stops, loses its connection, or can't reach an app behind it, so background checks alert you when a site goes down.

opsie also **visits each hostname** every `visit_minutes` (two by default, under **Settings → Monitoring → Sites → Check interval**), from the internet through Cloudflare, the way a visitor would. A site that answers with a server error, a Cloudflare error page, nothing at all, or a bad certificate is a problem; one that takes longer than `slow_seconds` is a warning. A single bad visit is usually a blip, like a container restarting, so opsie visits a failing site again every minute and only counts it once the trouble has lasted `alert_after_minutes` (two by default, under **Settings → Monitoring → Sites → Alert delay**); until then the checklist shows it as "checking again" and no alert goes out. Each failing site gets its own line in the checklist, so a second site going down alerts again. A login page (401) counts as up. Add sites that aren't behind the tunnel under **Settings → Monitoring → Sites → Extra sites**.

Hostnames show up for tunnels managed from the Cloudflare dashboard (the ones started with a token). A tunnel configured with a local `config.yml` still gets its status, but opsie doesn't read the file.
