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

`OPSIE_DESIGN=<name>` previews a [design](../internal/design/README.md) without choosing it, and `OPSIE_HISTORY=DIR` reads the recorded history from there. Without it, a development build without a history of its own shows the installed opsie's. A preview has only two readings, so where the graphs would be live it draws the last 24 hours.

Builds from a checkout are development builds. They keep their own settings and audit log in `~/.config/opsie-dev` and `~/.local/state/opsie-dev`, say **dev** in the header, never update themselves, and never install background services (`opsie.service` or `opsie-mcp.service`): `make daemon` runs it by hand, keeping its status in `/run/opsie-dev` where the dev dashboard looks, so working on opsie never touches the copy you installed from a release.

The tests render every screen at sizes from 30×10 up to 200×60 and fail if any line is wider or taller than the terminal, so the phone layout can't quietly break.

## The overhaul

While the interface is being rebuilt, [docs/overhaul](overhaul/README.md) has the plan, the specs and the progress log. `make check` ends with a check that the log describes the code as it is: bring [PROGRESS.md](overhaul/PROGRESS.md) up to date and run `make handoff`.

## Releasing

**Everything that goes to GitHub is signed, without exception**: every commit, every tag, every release. Set git up for it once (`gpg.format ssh`, `user.signingkey`, `commit.gpgsign true`), and don't make a release or a tag on GitHub's website: it can't sign with your key.

On `main`, with everything committed:

```bash
scripts/release.sh publish v1.4.0 notes.md
```

The notes are a bullet list; `opsie update` shows those bullets to everyone updating. The script checks that each new commit is signed, runs `make check`, builds the Linux binaries, signs their checksums with git's signing key (or `OPSIE_SIGNING_KEY`), makes a signed tag, publishes the release with all its files, and then pushes `main`. It asks nothing in between, so run it when you mean it. GitHub builds nothing: its workflow only checks the signature, builds the tag again and compares.

- `scripts/release.sh build v1.4.0` only builds, into `dist/`. The same source gives the same files anywhere.
- Who may sign is in `internal/update/signature.go` and in `install.sh`. The version is signed too, so an old release can't be passed off as a new one.
- **The key:** an opsie only installs what's signed with a key it already knows. If it's lost, nobody can update but by installing again, so keep a copy somewhere safe, off the server. To go over to another, add it in both places, release that signed with the old key, and sign with the new one from then on. If it's stolen, do that at once, without the old one in the list.
