# Development

```bash
make run        # build and open the dashboard
make test       # run the tests
make check      # everything CI runs
make daemon     # run the background checks in the foreground (Ctrl+C stops)
make preview W=45 H=32          # print one frame at a size, with live data
make preview W=45 H=32 SCREEN=cpu        # any page, with an item open: services:ctr:NAME,
                                         # settings:set:keys; overview:21:25 is at that time;
                                         # also menu, help, find:TEXT, explore:/,
                                         # logs:CONTAINER, logs:unit:NAME, logs:own
```

`OPSIE_DESIGN=<name>` previews a [design](../internal/design/README.md) without choosing it, and `OPSIE_HISTORY=/var/lib/opsie` uses the installed opsie's history, in the dashboard of a development build too. A preview has only two readings, so where the graphs would be live it draws the last 24 hours.

Builds from a checkout are development builds. They keep their own settings and audit log in `~/.config/opsie-dev` and `~/.local/state/opsie-dev`, say **dev** in the header, never update themselves, and never install background services (`opsie.service` or `opsie-mcp.service`): `make daemon` runs it by hand, keeping its status in `/run/opsie-dev` where the dev dashboard looks, so working on opsie never touches the copy you installed from a release.

The tests render every screen at sizes from 30×10 up to 200×60 and fail if any line is wider or taller than the terminal, so the phone layout can't quietly break.

## The overhaul

While the interface is being rebuilt, [docs/overhaul](overhaul/README.md) has the plan, the specs and the progress log. `make check` ends with a check that the log describes the code as it is: bring [PROGRESS.md](overhaul/PROGRESS.md) up to date and run `make handoff`.

## Releasing

1. Write the release on GitHub with a new tag (`v0.2.0`). Put the changes in the notes as a bullet list; `opsie update` shows those bullets to everyone updating.
2. Publish it. The release workflow tests, builds the Linux binaries with GoReleaser, and attaches them with `checksums.txt`.
