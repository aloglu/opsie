# Storage

The **Storage** page charts the last seven days: how full the main disk is, and what the disks read and write, which is live until you press `h`. The line under the charts says when the disk will be full if it goes on like this, once it has been filling up steadily for a few days, and how much is safe to free.

- **What takes it** measures the main disk when you open the page (at the lowest priority, and kept for ten minutes) and lists its biggest folders. Open one for the folders inside it; when one folder holds nearly all of another, as your home folder does of `/home`, what's in that one is measured too.
- **Safe to free** lists what can go without losing anything of yours, with how much each frees: trimming the system log to 500 MB, clearing packages apt already installed, removing packages nothing needs anymore (named in the confirmation, and never the running kernel), and Docker's unused images. Open one to free it after asking.
- **Docker** has the room its images, containers, volumes and build cache take, and how much of it nothing uses. Open one to [clean up](docker.md).
- **Other disks** have a row each, with how full they are.
- **Drive** has the space on the main disk, with its filesystem, device and how many of its file slots (inodes) are taken, and what's being read and written now, each with its charts.

Open a disk and choose **Explore** for its biggest folders, each with its size and its share of the folder it's in. It measures only when you ask, at the lowest priority, and stays on that disk. Docker's own folders point you at Docker's clean-up instead of being deleted.
