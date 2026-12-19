# Designs

opsie can be drawn in more than one way. Each way is a **design**, and each design is **one folder** here. The setting is `design` in `config.toml`, or **Settings → Design**.

A design is not a theme. A theme (`internal/tui/themes`, `theme = "…"`) is a file of colours for the classic look. A design is code that decides what goes where and what it looks like.

## What belongs to what

| Where | What | When a design is removed |
|---|---|---|
| `internal/design/<name>/` | One design, all of it | Delete the folder |
| `internal/design/all/all.go` | The list of designs | Delete the two lines that say `<name>` |
| `internal/design/*.go` | Shared: the canvas, the content, the frame | **Keep** |
| `internal/design/all/*_test.go` | Shared: what every design has to do, and a made-up server to draw | **Keep** |
| `internal/tui/overview.go` | Shared: what opsie says, and what keys and taps do | **Keep** |
| The rest of `internal/tui/` | The classic look, and opsie itself | **Keep** |

## Remove a design

1. Delete `internal/design/<name>/`.
2. In `internal/design/all/all.go`, delete its import and its line in `Designs`.
3. Run `make check`.

That's all of it. Nothing else may name a design, so there's nothing else to look for. A `config.toml` that still names it gets `classic`, and a message that says so. Don't remove anything shared because it looks unused afterwards: another design may be about to use it. If it should go too, that's a change of its own.

## Add a design

1. Make `internal/design/<name>/` with a type that has the methods of `design.Design` (`design.go`). The compiler says which are missing.
2. Add its import and its line to `internal/design/all/all.go`.
3. Run `make check`.

## The rules

They're checked by the tests in `internal/design/all`.

- **A design only draws.** What's said, its order, and what keys and taps do is the same in all of them. If a design needs something to be said that isn't, it goes in `content.go`, for every design.
- **It shows everything it's given**, every item once and in order, at every size (`TestEveryDesignDrawsEverything`).
- **It keeps to itself.** It imports `internal/design` and nothing else of opsie's, never another design. Two designs that need the same drawing get it from `canvas.go`, or each have their own (`TestDesignsKeepToThemselves`).
- **Nobody names it** outside its folder and `all.go`, in code or in tests (`TestDesignsKeepToThemselves`).
- **opsie builds without it** (`TestEachDesignCanBeRemoved` builds it without each one in turn).

## See one

```bash
OPSIE_DESIGN=<name> OPSIE_HISTORY=/var/lib/opsie ./bin/opsie preview 130x44
OPSIE_DESIGN=<name> OPSIE_HISTORY=/var/lib/opsie ./bin/opsie preview 45x40 now:21:25   # at that time
OPSIE_DESIGN=<name> ./bin/opsie preview 45x40 menu                                      # a phone's menu
```

Every part, with made-up content, in every design and at six sizes, as files to `cat`:

```bash
FRAMES=/tmp/frames go test ./internal/design/all -run TestFrames
```

## How far it's built

Blocks can draw every part of opsie. opsie uses it for its first page; the other pages, and what opens over the first one, are still classic, which is going away. The plan, each design's spec and the progress log are in [docs/overhaul](../../docs/overhaul/README.md); read its PROGRESS.md before you build on this.
