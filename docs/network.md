# Network

The **Network** page monitors server bandwidth, container traffic, public websites, Cloudflare Tunnels, IP addresses, and internet speed.

## Traffic and connections

At the top, Network charts incoming and outgoing throughput (press `h` to change the range), showing current rates and 24-hour totals. Traffic through a bond, bridge, or VLAN counts once.

Below the charts:

- **Containers:** Docker containers transferring the most data (receive and transmit rates). Away from now, it lists **Apps** instead.
- **Sites:** Every monitored public hostname (Cloudflare Tunnel hostnames plus extra URLs added in Settings), with current response time and target app. Open a site to view its response-time chart (up to 24 hours) and downtime events. The site of an app that you stopped says **app stopped** and is not a problem.
- **Connection:** Cloudflare Tunnel status, public and per-interface IP addresses (plus Tailscale IP if installed), and the **Speed test**.

Open ports and firewall rules live on the [Security](security-and-updates.md) page.

## Speed test

The built-in speed test measures your server's connection to the nearest Cloudflare data center:

1. Measures round-trip latency.
2. Runs download and upload tests across four parallel connections for up to 8 seconds (or up to 500 MB down / 250 MB up).
3. Runs only when you trigger it, and keeps the last 20 results.

One popup shows it all: **Latency**, **Download**, and **Upload** in big figures that go up as the test measures. Its head fills up as the test runs, and turns green and says "finished" when it's over. **History** lists the five tests before; opsie keeps the last 20. **Stop** ends a test without keeping it. If you close the popup, the test goes on, and the bar shows the result.

## Cloudflare Tunnel and site monitoring

If `cloudflared` runs on the server (as a Docker container or systemd service), opsie automatically reads its status page and logs without needing Cloudflare API credentials.

- Shows tunnel connection status, connected Cloudflare edge locations, and every published hostname mapped to its local app.
- Open a hostname to see if requests are failing (for example, nothing listening on the app port) and jump straight to the app.
- Flags tunnel downtime, lost connections, or unreachable local apps in the health checklist and alerts.

> [!NOTE]
> Hostname discovery works for remotely managed tunnels (started with a tunnel token). Locally configured tunnels (`config.yml`) still report tunnel health, but opsie does not parse `config.yml`.

### External HTTP checks

opsie visits each public hostname over the internet every `visit_minutes` (default: 2 minutes) to test what real visitors see:

- **Problem:** Server error (`5xx`), Cloudflare error page, connection failure, or invalid TLS certificate.
- **Warning:** Response slower than `slow_seconds` (default: 5 seconds).
- **Up:** Normal responses and login prompts (`401`).

To avoid alerts from brief container restarts, opsie re-checks a failing site every minute and alerts only after the issue lasts `alert_after_minutes` (default: 2 minutes; `0` alerts on the first failure). Each failing site appears as its own checklist item.

Add sites not behind a tunnel in **Settings → Monitoring → Sites → Extra sites** (or `[sites] extra` in `config.toml`).
