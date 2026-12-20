# Instructions for agents working on opsie

Follow these rules for every change in this repository.

## Signing and releases

- **Sign everything pushed to GitHub.** Every commit, tag, and release must be signed. Never push an unsigned commit.
- **Release only when asked.** Use `scripts/release.sh` to build and publish releases. Never create tags or releases in the GitHub web interface. See [Releasing](docs/development.md#releasing).

## Code, tests, and docs

- **Keep documentation accurate.** Update the guides in `docs/`, `docs/design.md`, `docs/behaviour.md`, or a design's `SPEC.md` in the same change as the code.
- **Run `make check` before stopping.** Do not weaken tests or checks to make them pass.
- **Read [internal/design/README.md](internal/design/README.md)** before you add, change, or remove a visual design.

## Safety on this host

- **Never call `Preview()` or `priv.Start` from a Go test.** They spawn the current binary under `sudo`, which causes a Go test binary to fork recursively as root.
- **Never print `config.toml` or files from `opsie paths`.** They contain real tokens and secrets.
- **Never execute destructive or mutating server actions during testing.** `make run` and `make preview` read the live host. Use `testModel` in unit tests instead.

## References

- [docs/development.md](docs/development.md) — Building, testing, benchmarking, architecture, and releasing.
- [docs/design.md](docs/design.md) — Interface rules and the tests that enforce them.
- [docs/behaviour.md](docs/behaviour.md) — Page-by-page interaction and rendering specification.
- [internal/design/README.md](internal/design/README.md) — Design boundaries and how to add or remove a design.
