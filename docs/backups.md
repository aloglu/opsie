# Backups

opsie backs up Docker Compose apps into single archives containing each app's Compose directory and its Docker volumes.

> [!NOTE]
> Directories bind-mounted from outside an app's own folder are not included in backups. opsie lists any excluded mounts on the app's Backups screen.

## Manual and scheduled backups

Open any Docker app and select **Backups**:

- **Back up:** Stops the app while copying so databases are saved cleanly, then starts it again.
- **Live backup:** Copies files without stopping the app (asks for confirmation because active databases may need recovery after restore).
- **Verify:** Checks an archive end-to-end against its checksum and confirms it decrypts and unpacks completely without modifying the running app.

opsie makes one backup at a time, even if the dashboard, the background service, and an AI agent all ask for one. The others wait.

If a backup is interrupted (for example, the server restarts), opsie starts the app again and deletes the unfinished archive. The [background service](background-checks.md) does this within a minute. Without the service, opsie does it the next time you open it.

Backups are saved to `~/opsie-backups` (configurable to any path under your home directory, `/mnt`, `/media`, `/srv`, or `/var/backups`), owned by your user, keeping the newest 5 backups per app by default.

### Scheduled backups

No apps are backed up automatically until you schedule them.

To schedule several apps at once, open **Settings → Backups → Scheduled apps** and tick them. For one app, you can also turn on **Schedule** on its Backups screen. opsie keeps the list under `[backup] nightly` in `config.toml`.

The [background service](background-checks.md) then runs at `at` (default: `03:30`) every `every_days` (default: `1` for nightly, `7` for weekly), verifies each archive, and uploads copies to configured remote storage. Missed or failed backups appear in the health checklist and trigger alerts.

[Scheduled updates](docker.md#scheduled-updates) also back up an app right before they update it.

### Apps without a backup

opsie warns you about each Compose app that is not on the schedule and has no backup from the last 30 days. All these apps are in one warning on **Overview**. Open it to see them:

- Select an app to open its Backups screen. There you can schedule backups or make one.
- **Schedule all** adds all the apps to the schedule.
- **Don't warn** is for apps that need no backup, such as a proxy without data. Use it on the Backups screen for one app, or on the warning for all of them. **Warn again** on the Backups screen takes it back.

opsie keeps these apps in `[backup] skip`. This warning does not send an alert, but the weekly summary includes it.

### Disk space estimates

An app's Backups screen shows its current data size and the total size of its stored backups (archives are compressed). **Back up all** shows total local backup storage, estimated weekly remote upload size, and whether remote retention is active.

## Remote copies (SSH and S3)

Configure remote storage under **Settings → Backups → Remote** to copy every manual and scheduled backup off the server automatically:

- **SSH (`user@host:folder`):** Uses your SSH key and `~/.ssh/known_hosts` (connect to the host once manually first so its host key is trusted). The folder can be absolute or relative to the remote user's home. Set `ssh_port` if not `22`.
- **S3-compatible object storage:** Supports AWS S3, Cloudflare R2 (endpoint `https://<ACCOUNT_ID>.r2.cloudflarestorage.com`, region `auto`), Backblaze B2, Wasabi, MinIO, and others. Uploads are signed over HTTPS.

> [!IMPORTANT]
> Give every server its own remote folder or bucket `prefix`. If two servers share a path and run an app with the same name, retention cleanup on one server can delete the other server's backups.

### Remote retention and key permissions

By default (`keep_remote = 0`), opsie never deletes remote backups. Set **Remote retention** (`keep_remote`) to keep only the newest *N* copies per app; older opsie-created backups are deleted after a new upload succeeds.

Minimum S3 key permissions:

- **Upload only:** Write permission.
- **Upload + remote retention:** Write, list, and delete permissions.
- **Fetch onto a new server:** List and read permissions.

## Encryption (`age`)

Enable encryption in **Settings → Backups** using [age](https://age-encryption.org):

- Generate a new key pair in opsie, or paste an existing `age1...` public key.
- opsie saves generated secret keys to `~/.config/opsie/backup-key.txt` so local restores work automatically.
- **Back up this secret key off the server** (for example, in a password manager). Encrypted remote backups cannot be recovered without it.
- You may remove the secret key from the server after saving it elsewhere; restores will prompt you to paste it when needed.
- Generating a new key keeps older secret keys in `backup-key.txt` so previous backups remain readable.

Unencrypted backups are uploaded as-is; the Backups screen warns when encryption is off.

## Restoring one app

Open an app's Backups screen and select **Restore**:

1. opsie unpacks and verifies the entire archive before changing anything. A damaged archive or wrong key leaves the app untouched.
2. opsie stops the app, moves the existing folder and volumes aside as a safety copy, swaps in the restored data, and starts the app.
3. Once you confirm everything works, delete the safety copy from the Backups screen.

## Migrating to a new server

### On the old server

Open **Settings → Backups → Back up all**. opsie backs up every app in turn, uploads each to remote storage if configured, and lists any external bind mounts that are not included.

If encryption is enabled, opsie also includes an encrypted copy of `config.toml`. Unencrypted settings are never uploaded because they contain tokens and keys.

### On the new server

Install Docker and opsie, then open **Settings → Backups → Restore** (also offered on **Services** when no apps are running):

1. **Fetch:** Configure your SSH or S3 remote and pull the newest backup of each app (or copy backup files into `~/opsie-backups` manually).
2. **Restore:** Restores and starts each missing app one by one. A single failure does not stop the remaining apps. If backups are encrypted and no key is present, opsie prompts you for the secret key once.
3. **Restore settings:** Restores `config.toml` if included, saving the previous file as `config.toml.before-restore`.

### Migration notes

- Apps restore to their original path. If that path cannot exist on the new server (for example, a different username), opsie places the app under `apps_dir` and shows the destination before confirmation.
- A **Cloudflare Tunnel** app is restored stopped so it does not conflict with the old server. Stop the tunnel on the old server, then start it on the new one.
- Server migration restores Docker apps and `config.toml` only. External bind mounts, Docker daemon config, firewall rules, SSH config, and systemd services are not transferred. Images built locally are rebuilt from source, and images tagged `latest` may pull newer versions.
