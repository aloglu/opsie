# Storage

The **Storage** page monitors disk capacity, disk read/write activity, large directories, and safe space cleanup.

## Charts and forecast

At the top of Storage:

- **Disk fullness:** Always shows the last 7 days for the main filesystem.
- **Disk activity:** Shows live read/write throughput by default; press `h` to switch to the last 7 days.

If the main disk fills steadily over several days, the summary line predicts when it will reach 100% and states how much space is safe to free.

## Sections

- **What takes it:** Measures top-level directories on the main disk when you open Storage (runs at lowest I/O priority and caches results for 10 minutes). Open any folder to drill down. When one subfolder holds almost all of its parent's size (such as `/home/<user>` inside `/home`), opsie measures inside it automatically.
- **Safe to free:** Lists items you can remove without losing user data, with estimated reclaimed space:
  - Trim the systemd journal to 500 MB.
  - Clear downloaded `apt` package caches.
  - Remove unused packages (`apt autoremove`, listing each package before confirmation and never touching the running kernel).
  - Remove unused Docker images.
- **Docker:** Shows space used by Docker images, containers, volumes, and build cache, plus reclaimable space. Open a row to run cleanup (see [Apps (Docker)](docker.md#disk-cleanup)).
- **Other disks:** Lists all other mounted real filesystems with current usage.
- **Drive:** Shows capacity, filesystem type, device path, inode usage, and current read/write rates for the main disk.

## Exploring any disk

Open any filesystem row and select **Explore** to measure its largest directories on demand. Exploration stays strictly on that filesystem (never crossing mount boundaries) and runs at lowest priority. Selecting Docker internal directories directs you to Docker's cleanup actions instead of manual deletion.
