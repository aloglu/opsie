# Installing, updating, and removing opsie

opsie runs on Linux (`amd64` and `arm64`).

## Install

Run the install script:

```bash
curl -fsSL https://raw.githubusercontent.com/aloglu/opsie/main/install.sh | sh
```

The [install script](../install.sh) does the following:

1. Downloads the latest prebuilt Linux binary.
2. Verifies the author's SSH signature with `ssh-keygen`.
3. Installs the binary to `~/.local/bin/opsie`.

It does not require `sudo` or Go. It requires `ssh-keygen` (from `openssh-client` or `openssh`). If `~/.local/bin` is not in your `PATH`, the script tells you how to add it.

Start opsie:

```bash
opsie
```

<details>
<summary>Install from source with Go</summary>

```bash
go install github.com/aloglu/opsie/cmd/opsie@latest
```

</details>

## Update

opsie checks GitHub for new releases once a day and shows an update notice in the dashboard.

Update from the command line:

```bash
opsie update
```

Or update inside the dashboard: open **Settings → Updates → opsie** and select **Update opsie**.

When you update, opsie:

1. Displays the release notes for every version since your current version.
2. Downloads the release and verifies the author's signature.
3. Replaces the binary in place.
4. Updates installed background services (`opsie.service` and `opsie-mcp.service`) if they are enabled.

### Release signatures

All releases starting from `v1.3.1` are signed with an offline SSH key that is not stored on GitHub. Both `install.sh` and `opsie update` reject unsigned or tampered files.

To verify a release manually using the public key from [install.sh](../install.sh):

```bash
echo "opsie ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAko7Cu6rqEkb3uLmM3/g5CqPzYmNcJPhoB3qsuzetQn" > signers
ssh-keygen -Y verify -f signers -I opsie -n opsie-release -s checksums.txt.sig < checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

## Uninstall

Run:

```bash
opsie uninstall
```

opsie lists everything it will remove and asks for confirmation:

- The login summary hook (`opsie motd`).
- The background checks service (`opsie.service`) and its history (requires `sudo`). Without the service, any backup state in `/var/lib/opsie` (requires `sudo`).
- The MCP service (`opsie-mcp.service`) (requires `sudo`).
- Configuration files, audit log, and the `opsie` binary.

Optional flags:

- `--yes` — Skip the confirmation prompt.
- `--keep-settings` — Keep your `config.toml` and history for a future reinstall.

### Files kept on uninstall

opsie never deletes:

- **App backups** in `~/opsie-backups` and your **encryption key** at `~/.config/opsie/backup-key.txt`. Delete the key only if you no longer need your encrypted backups.
- **System configuration changes** you made through opsie (such as SSH or sudo rules). opsie lists these file paths during uninstall so you can review them.

If any step fails, opsie prints the error and keeps its binary so you can fix the problem and run `opsie uninstall` again.
