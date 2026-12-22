# Admin access and audit log

opsie runs as your regular user account, not as `root`.

## How privileged operations work

Checks and actions that require root privileges (reading SSH config, inspecting Docker containers, managing firewall rules, restarting systemd units, or running backups) run through a dedicated helper process started once with:

```bash
sudo -n opsie helper
```

The helper accepts only a fixed set of built-in requests and rejects arbitrary commands. It exits when you close opsie, after it finishes any change in progress. It saves the result in `/var/lib/opsie/left` (readable only by `root`) so opsie can show it the next time you open it.

### If your sudo requires a password

If passwordless `sudo` is not configured, opsie starts normally and marks privileged items as locked. To unlock them for the current session:

1. Open **Admin access** (on Overview or in Settings).
2. Select **Unlock**.
3. Enter your `sudo` password once.

## Audit log

opsie records every action to an audit log before it starts and again with its result when it finishes. Secrets (such as backup keys and tokens) are omitted.

For an app update, the log also has the images the app ran before. That is what [Roll back](docker.md#roll-back-after-an-update) uses. Actions from [scheduled updates](docker.md#scheduled-updates) are marked as made on schedule. Actions that an AI agent asked for over HTTP have the name of its app, which `audit_log` shows to agents.

View the audit log in any of these ways:

- Press `o` on the **Logs** page.
- Press `/` (Find) and search for **Actions taken**.
- Run `opsie paths` to find the file location on disk.

## Background services

When you install the optional background services (`opsie.service` for [background checks](background-checks.md) or `opsie-mcp.service` for the [MCP server](mcp.md)), opsie copies its verified release binary to `/usr/local/libexec/opsie/opsie` owned by `root`. This prevents an unprivileged account from replacing a binary that systemd runs as `root`.

Local or SSH stdio `opsie mcp` sessions run as your user account and use `sudo -n opsie helper` for privileged checks and actions.
