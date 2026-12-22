# Apps (Docker)

The top of the **Services** page displays all running Docker Compose projects and standalone containers.

Each app shows its status, CPU usage (100% equals one core), memory usage, and network traffic (`↓` received, `↑` sent), refreshed every second by default. Crashed or unhealthy apps appear first, followed by apps with available updates. **stopped** means you stopped it or it finished; **crashed** means it ended by itself with an error. Every app gets a distinct color based on its name; amber and red indicate warnings or problems.

How apps are laid out depends on your active [design](using.md#designs):

- **Blocks:** Equal-width tile rows. When the app count does not divide evenly, summary tiles (**All apps** and **System**) complete the grid.
- **Ribbon:** A list of gradient ribbon rows.
- **Horizon:** Stacked 24-hour CPU hill lines under a shared sky.

All designs show the same data and support the same actions.

## Containers and projects

Press `enter` (or tap) on any app or container to view its CPU history for up to 24 hours (recorded by [background checks](background-checks.md)), image, ports, restart count, network throughput, log size, and public hostnames.

### Container actions

- **Logs:** Stream live container logs on the **Logs** page (alone or merged with all server logs). Recent lines also appear in the detail view.
- **Shell:** Open an interactive shell inside the container.
- **Lifecycle:** Restart, stop, start, or remove the container.

### Compose project actions

- **Lifecycle:** Restart, start, or stop all containers in the project.
- **Open folder:** Open your own user shell (not `root`) in the project directory to edit files.
- **Update / Rebuild:** Download newer images (or rebuild local images) and recreate containers from the project's Compose file.

Folders inside `~/apps` (configured by `apps_dir`) that contain a Compose file with no running containers appear under **Not started**. Open one and select **Start** to run `docker compose up -d`.

## Safe updates

Before offering **Update** or **Rebuild**, opsie checks free disk space and memory. If disk space is too low for new images, opsie blocks the update and guides you to free space first.

The confirmation lists every step in order:

1. **Back up the app** (stops the app while copying so databases are consistent; choose **Without a backup** to skip this step).
2. **Pull or build** the new images.
3. **Recreate and start** the containers.
4. **Verify health** for every container that was running.

The same screen then shows each step as it runs. If any step fails, opsie stops immediately and explains why. A failed backup aborts the update before touching the running containers. **Retry** continues from the failed step (or recreates the containers again if only the health check failed), and **Roll back** returns to the previous images when they are still available. The confirmation also shows the equivalent manual commands.

## Roll back after an update

An update can work and still be one you don't want. opsie writes down which images an app ran before each update, including updates made by AI agents over MCP. To go back:

- Open the app and select **Roll back** (`c`), or select it on the screen of the update that just finished.
- opsie asks first, names the version it goes back to, and says when the app was last backed up before the update.
- It points the image names back to the old images and recreates the containers.

What to know:

- **The data stays as it is now.** An older version can't always read what a newer one saved. If the app doesn't start, restore the backup from before the update.
- **The old images must still be on the server.** Any cleanup in [Disk cleanup](#disk-cleanup) removes them. opsie names the apps this affects.
- opsie doesn't suggest the update you left again. It suggests the next one. **Update** is still there if you want the same one.
- Only the last update can be rolled back. Updates made outside opsie are not known.
- It is for image tags that move, such as `latest`. If you changed the version in the Compose file, change it back there and select **Update**.

## Scheduled updates

opsie can update apps for you every night. This is off until you choose an app.

To turn it on, open the app and select **Schedule updates**. **Unschedule updates** turns it off again. To choose several apps at once, open **Settings → Updates → Scheduled apps** and tick them. **Update time** is next to it (`apps` and `at` under `[updates]`).

[Background checks](background-checks.md) must be on, because the background service makes the updates. Each night at `04:30`, for each app you chose, it does this:

1. Checks for newer images. If there are none, it stops here.
2. Backs up the app.
3. Downloads the new images and starts the app on them.
4. Waits up to 10 minutes for the app to work again. Every container that ran before must run, the sites that answered before must answer, and nothing may restart over and over for 1 minute after that.
5. If the app does not work, goes back to the images it ran before.

You get one message about the night if an app was updated, went back, or was skipped. During `quiet_hours` it waits until they end, unless an app is broken. The app's **Details** and **Scheduled updates** on **Overview** show the last result.

What to know:

- **Going back does not undo changes to the data**, as with [Roll back](#roll-back-after-an-update). If a new version changed the data and the old one cannot read it, restore the backup from before the update. opsie sends an alert when the app does not work after it goes back.
- opsie does not try an update again after it goes back from it, or after you roll it back. It waits for the next one.
- opsie skips an app that is stopped, already has a problem, has no room for the update, or cannot be backed up. You are told once, not every night.
- Each update keeps one more backup of the app. Older backups are deleted as set in **Retention**.
- Only new images are found. If the Compose file names an exact version, such as `app:2.4.1`, nothing changes until you edit it. Images that you build yourself are not rebuilt.
- opsie cannot see every problem. A site that answers can still have a broken page. Leave out the apps that you want to watch while they update.

## Image update checks

Every 6 hours, opsie checks image registries (Docker Hub, GitHub Container Registry, and others) to see if your running image tags point to newer digests.

- opsie compares digests only. It downloads new images only when you update an app, or for apps with [scheduled updates](#scheduled-updates).
- Locally built images are skipped.
- Apps with newer images are marked **update** on Services and listed in **Settings → Updates**.
- Disable this check in **Settings → Updates → Image checks** (`[images] check = false`).

## Disk cleanup

On the [Storage](storage.md) page, **Docker** shows disk usage for images, containers, volumes, and build cache, along with reclaimable space.

Open a row to see unused images and choose a cleanup action:

- **Clean up:** Removes dangling layers and build cache.
- **Remove images:** Removes all images not used by any container (older versions left after updates). Each image is listed in the confirmation.
- **Deep clean:** Also removes stopped containers (listed by name) and unused networks, plus any images that become unused.

> [!NOTE]
> opsie never deletes Docker volumes during cleanup. Every cleanup does remove the images that an app could be [rolled back](#roll-back-after-an-update) to.

## Public ports bypassing the firewall

Docker manages its own `iptables`/`nftables` rules. Publishing a port like `"5432:5432"` exposes it directly to the internet even when `ufw` is active.

opsie flags exposed container ports in the health checklist (database ports as **problems**, other ports as **warnings**):

- **Make private:** Rewrites that port line in the Compose file to `127.0.0.1:5432:5432` (keeping a backup copy of the old file), recreates the container, and restores the original file if recreation fails.
- **Allow:** Marks an intentionally public port (such as a game server) as allowed so it is no longer flagged. Saved under `[docker] public_ports` in `config.toml`.

## Container log size limits

By default, Docker never rotates container logs, which can fill your disk.

When opsie detects unlimited or oversized container logs:

- **Limit logs:** Configures Docker's default log limit to `10 MB × 3` files per container in `/etc/docker/daemon.json` (validated with `dockerd --validate` before saving).
- Because Docker applies logging defaults only to newly created containers, opsie then guides you through **Restart Docker** and **Recreate** for existing apps (preserving all volumes).
- For an already large log file, you can truncate it immediately without stopping the container.
