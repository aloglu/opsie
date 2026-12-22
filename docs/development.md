# Development

This guide explains how to build, test, preview, benchmark, and release opsie.

## Common commands

```bash
make run                       # Build and launch the dashboard
make build                     # Build ./bin/opsie
make test                      # Run all tests
make check                     # Run go vet, go test, and gofmt check (same as CI)
make daemon                    # Run background checks in the foreground (Ctrl+C stops)
make preview W=45 H=32         # Print one rendered frame at 45x32 using live data
make clean                     # Remove bin/ and dist/
```

### Previewing pages and designs

Use `make preview` with `SCREEN` to inspect any page or popup:

```bash
make preview W=120 H=40 SCREEN=overview
make preview W=120 H=40 SCREEN=cpu
make preview W=120 H=40 SCREEN=services:ctr:NAME
make preview W=120 H=40 SCREEN=services:ctr:NAME:details
make preview W=120 H=40 SCREEN=settings:set:keys
make preview W=120 H=40 SCREEN=overview:21:25
make preview W=45 H=32 SCREEN=menu
make preview W=120 H=40 SCREEN=find:ssh
make preview W=120 H=40 SCREEN=explore:/
make preview W=120 H=40 SCREEN=logs:CONTAINER
make preview W=120 H=40 SCREEN=logs:unit:NAME
make preview W=120 H=40 SCREEN=logs:own
```

Environment variables for previews:

- `OPSIE_DESIGN=<name>` — Render with a specific design (`blocks`, `ribbon`, or `horizon`) without changing `config.toml`.
- `OPSIE_HISTORY=<dir>` — Read recorded history from `<dir>`. If unset, a dev build without its own history reads the installed opsie's history in `/var/lib/opsie`.

Because a preview collects only two samples, live charts display the last hour instead.

## Development build isolation

Builds from `make` set `channel=dev` so they do not affect a release installation:

- Settings live in `~/.config/opsie-dev`.
- State and audit logs live in `~/.local/state/opsie-dev`.
- The header shows **dev**.
- Self-update and systemd service installation (`opsie.service` and `opsie-mcp.service`) are disabled.
- `make daemon` writes status to `/run/opsie-dev`, where the dev dashboard reads it.

## Architecture

opsie has a small dependency footprint and talks to Linux interfaces directly.

| Package | Responsibility |
|---|---|
| `cmd/opsie` | CLI entry point (`opsie`, `daemon`, `helper`, `mcp`, `motd`, `update`, `uninstall`, `preview`, `paths`). |
| `internal/term` | Zero-ticker Linux terminal runtime: raw `termios`, `SIGWINCH`/`SIGCONT`, pausable `ppoll` input parser (VT/CSI/Kitty/SGR+X10 mouse/bracketed paste/focus/DEC 2026), OSC 52 clipboard, subprocess suspend/resume, inline mode. |
| `internal/design` | Shared UI engine: 12-byte cell canvas, diffing ANSI `Painter`, frame pacing on slow connections (`pace.go`), chart math shared by the designs (`plot.go`), content types (`Screen`, `Overview`, `Sheet`, `Detail`, `Act`, `Bar`, `Log`, `Find`), `Glide` motion interpolation, and layout framing. |
| `internal/design/<name>` | Isolated visual designs (`blocks`, `ribbon`, `horizon`). See [internal/design/README.md](../internal/design/README.md). |
| `internal/tui` | Dashboard state, keyboard and mouse handling, data polling, time travel, and page content builders. |
| `internal/metrics` | Direct Linux `/proc`, `/sys`, `/var/run/utmp`, `statfs`, and cgroup v1/v2 collectors (no `gopsutil`). |
| `internal/dbus` | Pure-Go D-Bus wire client over `/run/dbus/system_bus_socket` with pipelined batch calls. |
| `internal/systemd` | Systemd units, timers, and failed-unit queries over D-Bus (with CLI fallback) plus cgroup resource usage. |
| `internal/history` | Append-only JSONL history logs paired with `mmap`-backed binary sidecars (`metrics.bin`, `apps.bin`, `services.bin`) for fast startup and reads. |
| `internal/priv` | Privileged helper protocol (`sudo -n opsie helper`), Docker socket client with `/events` inspect cache, log merging, and privileged server actions. |
| `internal/health` | Health checks, thresholds, action effects, and finding generation. |
| `internal/daemon` | Background check loop, alert deduplication, notifications, scheduled backups and app updates, and history recording. |
| `internal/ops` | Runs privileged actions with an audit log entry, and waits until an app, its tunnel, and its sites work after an update. |
| `internal/mcp` | Optional MCP server (stdio and OAuth 2.1 HTTP) and approval web page. |
| `internal/agents` | Incremental log readers for Claude Code, Codex, Antigravity, and OpenRouter spending checks. |

## Tests and benchmarks

The test suite verifies every page and design at widths from `30×10` up to `200×60`. It fails if any line exceeds the terminal width or height, or if a design omits an item or breaks isolation.

Two tests in `internal/tui/anything_test.go` look for what nobody thought of. `TestAnythingGoes` presses random keys and buttons on every page of each design, while what is read about the server changes. `TestOddNamesFit` gives things on the server names with emoji, control characters, and very long text. Neither starts an action. To run them for longer:

```bash
OPSIE_ANYTHING="7 20000" go test ./internal/tui -run TestAnythingGoes  # The seed, and how many steps
OPSIE_ODD=200 go test ./internal/tui -run TestOddNamesFit              # How many servers
```

Run the race detector (also run in CI):

```bash
go test -race ./...
```

Run benchmarks for rendering, metrics, history, and TUI composition:

```bash
go test -run '^$' -bench . -benchmem ./internal/design ./internal/design/all ./internal/metrics ./internal/history ./internal/tui
```

Generate dummy frames for every design and screen size into a directory:

```bash
FRAMES=/tmp/frames go test ./internal/design/all -run TestFrames
```

> [!WARNING]
> Never call `Preview()` or `priv.Start` inside a Go test. They execute the current binary with `sudo`, which starts the test binary recursively as root.

## Releasing

Every commit, tag, and release pushed to GitHub must be signed with SSH. Configure git once:

```bash
git config user.signingkey <path-to-key>
git config gpg.format ssh
git config commit.gpgsign true
```

Do not create tags or releases in the GitHub web interface, because GitHub cannot sign with your private key.

On `main`, with all changes committed and signed:

```bash
scripts/release.sh publish v1.5.0 notes.md
```

`notes.md` is a bullet list shown by `opsie update`. The script performs these steps without prompting:

1. Verifies that all new commits are signed.
2. Runs `make check`.
3. Builds reproducible Linux `amd64` and `arm64` binaries into `dist/`.
4. Signs `checksums.txt` (which includes the release version) using git's signing key or `OPSIE_SIGNING_KEY`.
5. Creates a signed git tag, publishes the GitHub release with all artifacts, and pushes `main`.

GitHub Actions does not build release binaries. Its release workflow verifies the signature, rebuilds the tag from source, and checks that the output matches byte-for-byte.

### Build only

```bash
scripts/release.sh build v1.5.0
```

### Signing key management

Trusted public keys are listed in `internal/update/signature.go` and `install.sh`. Because `opsie update` refuses binaries signed by unknown keys, keep a backup of the private signing key off the server.

- **Key rotation:** Add the new public key in both files, publish a release signed with the old key, then sign future releases with the new key.
- **Compromised key:** Remove the compromised public key, add the new key in both files, and publish a signed release immediately.
