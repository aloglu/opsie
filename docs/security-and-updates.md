# Security and updates

## Security

The **Security** page has who's trying to get in, who can, and what stops the rest. Its chart is the last day's failed logins, and the line under it says whether anyone got in with something other than a key listed here.

- **Who's trying**: the busiest addresses, with how often, when last and as whom. Open one to block it.
- **Who got in**: who's logged in now and from where, then the last SSH logins and the key each used. End any session but your own.
- **Keys**: every key that can log in, with when it was last used and the one you're using marked. Add a key by pasting it; opsie checks it's a public key and shows its fingerprint before saving. Remove keys, except the one you're logged in with.
- **Protection**: turn SSH password login off (only once you have a key, so you can't lock yourself out), allow root only with a key or not at all, switch passwordless sudo on or off, turn the firewall on (SSH is allowed first), and fail2ban, which opsie can install and point at the SSH log.
- **Open ports**: every port something listens on, and whether it's open, blocked by the firewall, or only reachable from the server itself. Ports Docker publishes are called out, because Docker bypasses ufw. **Open port** allows one in the firewall.
- **Firewall rules**: ufw's. Block an address or a range (up to a `/8`, and not one you're connected from), delete a rule. The rule that lets SSH in can't be deleted.

SSH changes go into one file, `/etc/ssh/sshd_config.d/0-opsie.conf`, which sorts before the others so its values win. opsie checks the result with `sshd -t` before reloading, confirms with `sshd -T` that sshd uses the new values, and puts the old file back if anything fails. sudo changes are checked with `visudo` the same way.

## Updates

**Settings → Updates** has opsie's own version, the apps with a newer image, and the system's packages, security updates first. Check for updates, install one or all of them (config files you've changed are kept, nothing is removed), and turn on automatic security updates. When an update needs the server to restart, that's there too (now, or at a time you pick), and so are services still running a library an update replaced: restart one on its own, or all of them one after another with **Restart all**. That leaves out Docker, which is restarted on its own because it stops every container for a moment; what connections to the server go through, like cloudflared, Tailscale, WireGuard and the network itself, also restarted on its own because it could drop yours; and the few that only update with a restart of the server.
