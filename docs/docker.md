# Apps

**Apps**, at the top of the **Services** page, has a row for each Compose project, and for each container that isn't in one, with its CPU and memory and how it is, refreshed every few seconds. What's down comes first. Each app's details chart its CPU over the last day, recorded by the [background checks](background-checks.md), in the same units as the list: 100% is one core. Open a container to see its image, ports, restart count and resource use, including how fast it's sending and receiving over the network (the busiest are on Network too) and how big its log is, and to:

- read its **logs**, live, on the Logs page, with errors and warnings picked out; its last lines are in its details
- open a **shell** inside it
- restart, stop, start or remove it

Open a project to restart, start or stop all of it, or to **Update** it: download newer images and recreate its containers using the compose file it was started from. **Rebuild** does the same for images built on the server. Before offering either, opsie checks there's room: if the disk is too full for new images it says so and points you at freeing space instead, and if space or memory is tight it warns you in the confirmation.

The confirmation lists what will happen, in order: opsie **backs the app up** (it's stopped while it's copied), downloads or builds the images, starts it again, and **checks** that every container that was running comes back up and reports healthy if it has a health check. If a step fails it stops there and says why, so a backup that didn't work means nothing was updated. It also shows the commands for doing the same by hand, and **Without a backup** skips the first step.

**Docker**, on the [Storage](storage.md) page, shows what its images, volumes and build cache take up, and how much of that no container uses. Opening one lists those unused images with what each would free, and says what every button does before you press it: **Clean up** removes leftover image layers and the build cache, which nothing can use again; **Remove unused images** removes the images no container uses, usually older versions left behind by updates and most of the space (they're named in the confirmation; one that's needed later is downloaded again, or built again if it was built on the server); **Deep clean** also removes stopped containers (by name, in the confirmation) and unused networks, and the images that leaves unused. Volumes are never touched.

Every few hours opsie asks the registries your images come from (Docker Hub, GitHub and others) whether their tags point at a **newer image**, and marks the app with **new version** when one is out (also in **Settings → Updates**). It only compares digests, never downloads, and skips images built here; turn it off in **Settings → Checks → Look for new images**.

Each project also shows the public addresses that lead to it (see below) and has **Open folder**, which opens your own shell in the project's folder, as you rather than root, for editing its files. Folders in `~/apps` (or `apps_dir`) that have a compose file but nothing running are listed under **Not started**; open one to **Start** it, which runs `docker compose up -d` there.

The page's name changes color when a container needs attention, so you see it from anywhere.

**Ports open to the internet.** Docker writes its own firewall rules, so a port in a compose file like `"5432:5432"` is reachable from anywhere even when ufw says it's blocked. The checklist names each container that does this (a database port is a problem, anything else a warning). **Only this server** rewrites that one line of the compose file to `127.0.0.1:5432:5432`, keeping a copy of the old file next to it, and recreates the container; it puts the old file back if that fails. For something that should be public, like a game server, choose **It's meant to be public** and it isn't flagged again.

**Container logs.** Docker keeps everything a container prints, and by default never trims it. **Limit logs** sets Docker's default to 10 MB × 3 files per container in `/etc/docker/daemon.json` (checked with `dockerd --validate` before it's saved). Docker can't change a container that already exists, so the checklist then takes you through the rest: **Restart Docker** so it reads the setting, then **Recreate** each app, which makes its containers again from the same images and keeps its volumes. A log that's already big can be emptied straight away, while the container keeps running.
