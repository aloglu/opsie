# Installing, updating and removing opsie

## Install

opsie runs on Linux (amd64 and arm64).

```bash
curl -fsSL https://raw.githubusercontent.com/aloglu/opsie/main/install.sh | sh
```

The [script](../install.sh) downloads the prebuilt binary from the latest release, checks that opsie's author signed it, and puts it in `~/.local/bin`. It doesn't need sudo or Go, but it does need `ssh-keygen` (in the package `openssh-client`, or `openssh`), and it tells you if that folder isn't on your PATH yet.

Then run `opsie`.

<details>
<summary>Installing with Go instead</summary>

```bash
go install github.com/aloglu/opsie/cmd/opsie@latest
```
</details>

## Updating

opsie checks for a new release once a day and shows it in the checklist. To install it:

```bash
opsie update
```

It shows what changed in every release since yours, installs the newest one if opsie's author signed it, swaps the binary in place, and refreshes installed background services (`opsie.service` and `opsie-mcp.service`). From inside the dashboard, open the update item and choose **Update opsie**; it restarts into the new version when it's done.

### Signatures

Releases from v1.3.1 on are signed with a key that isn't on GitHub, so whoever gets into the GitHub account can't have your server install something else. Both `install.sh` and `opsie update` refuse what isn't signed, with no way round it. To check one yourself, with the key in [install.sh](../install.sh):

```bash
echo "opsie ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAko7Cu6rqEkb3uLmM3/g5CqPzYmNcJPhoB3qsuzetQn" > signers
ssh-keygen -Y verify -f signers -I opsie -n opsie-release -s checksums.txt.sig < checksums.txt
sha256sum --ignore-missing -c checksums.txt
```

## Uninstall

```bash
opsie uninstall
```

It lists what it's about to remove and asks first: the login summary, the background checks service with its history (`opsie.service`), the MCP background service (`opsie-mcp.service`) (the services need sudo), your settings, the audit log, and opsie itself. `--yes` skips the question, and `--keep-settings` leaves your settings and history for a later install.

Some things are yours and stay:

- **App backups** in `~/opsie-backups`, and the **key** that opens encrypted ones (`~/.config/opsie/backup-key.txt`). Without the key those backups can never be opened, so delete it only when you delete them.
- **Server settings you changed through opsie**, such as turning off SSH password logins or a sudo rule. They're the server's settings now; removing them would quietly undo your choices. The uninstall names the files.

If something can't be removed, opsie says why and keeps itself, so you can fix it and run the command again.
