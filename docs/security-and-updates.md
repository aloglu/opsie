# Security and updates

## Security

The **Security** page shows who is trying to log in, who currently has access, and what protects the server.

The top chart shows failed SSH login attempts over the last 24 hours. The summary line states whether anyone logged in without using an authorized SSH key.

### Sections

- **Who's trying:** IP addresses with the most failed login attempts, showing count (each attempt counts once), last attempt, and target usernames. Open an address to block it in the firewall.
- **Who got in:** Currently active sessions with source IP addresses, followed by recent SSH logins and the key each used. You can terminate any active session except your own.
- **Keys:** Authorized SSH public keys, showing last-used time and marking the key for your current session. Paste a public key to add it (opsie validates the key and displays its fingerprint before saving). You can remove any key except the one you are logged in with.
- **Protection:** Toggle key hardening settings directly:
  - Disable SSH password authentication (available only after at least one SSH key is installed, preventing lockout).
  - Restrict root SSH login to key-only or disabled.
  - Enable or disable passwordless `sudo`.
  - Enable the `ufw` firewall (automatically allows SSH first).
  - Install and configure `fail2ban` for SSH.
- **Open ports:** Every listening port on the server, showing whether it is exposed, blocked by the firewall, open to a private network only (including Tailscale), or bound to localhost only. Docker-published ports are marked clearly because Docker bypasses `ufw`. Select **Open port** to add a firewall allow rule.
- **Firewall rules:** Active `ufw` rules. Block an IP address or CIDR range (up to `/8` for IPv4 or `/16` for IPv6; opsie refuses to block your own IP), or delete rules (the SSH allow rule cannot be deleted).

### Safe configuration edits

- SSH changes are written to `/etc/ssh/sshd_config.d/0-opsie.conf`. Before reloading `sshd`, opsie validates the configuration with `sshd -t`, verifies active settings with `sshd -T`, and rolls back automatically on any error.
- `sudo` changes are validated with `visudo` before saving.

## Updates

Open **Settings → Updates** to manage all updates in one place:

- **opsie:** Shows the running version and checks for new signed releases. Open to check now or update.
- **Apps:** Lists Docker containers whose image tags have newer digests available.
- **System packages:** Lists pending `apt` updates with security updates first. You can check for updates, install one or all packages (keeping modified config files and removing nothing) while watching what `apt` prints, and enable unattended security upgrades.
- **Pending restart:** Shown when an update (such as a kernel upgrade) requires a server reboot. Restart immediately or schedule a time.
- **Outdated libraries:** Lists running services still holding libraries replaced by an update. Restart services individually or select **Restart all**. opsie skips services that could interrupt your connection or all apps (`docker`, `cloudflared`, `tailscale`, `wireguard`, networking) so you can restart them intentionally, as well as core services that require a full reboot.
