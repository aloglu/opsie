# For agents working on opsie

## The overhaul is under way: start here

opsie's whole interface is being rebuilt, by several agents in turns. **Before anything else, read [docs/overhaul/PROGRESS.md](docs/overhaul/PROGRESS.md)** (where it stands, what's next) and **[docs/overhaul/README.md](docs/overhaul/README.md)** (what's wanted, and the rules). They hold for every agent and every change to this repository while it lasts, also for work that isn't part of the overhaul.

The owner requires this:

1. **Keep the docs true.** Code, its spec in `docs/overhaul/`, and the guides change together, in the same step.
2. **Hand off every time you stop, and after every step**: bring PROGRESS.md up to date ("Where it stands", the checklist, a new log entry), run `make check`, then `make handoff`. The next agent knows only what's written there, and you may be cut off without warning.
3. **Do the next step, not another one.** Blocks first, whole, then Ribbon, then Horizon.
4. **Never weaken this**: not the rules, not the handoff check, not a test to make it pass.

`make check` and CI fail when the code or the docs changed after the last handoff.

## The rest

**Everything that goes to GitHub is signed, without exception** (the owner's rule): commits, tags and releases. Never push an unsigned commit, and make releases only with `scripts/release.sh`, when the owner says so: see [Releasing](docs/development.md#releasing).

- [docs/development.md](docs/development.md): building, testing and previewing. `make check` is what CI runs.
- [docs/design.md](docs/design.md): the rules for how the interface behaves, each with its test.
- [internal/design/README.md](internal/design/README.md): the designs (looks) opsie can be drawn in. **Read it before removing, adding or changing one**: it says what belongs to a design and what is shared.
