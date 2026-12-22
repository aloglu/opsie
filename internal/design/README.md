# Designs

opsie supports multiple visual **designs**. Each design lives in one folder under `internal/design/<name>/`. Users select a design in **Settings → Customize → Design** or with `design` in `config.toml`.

A design controls both colors and layout for charts, tables, headers, and apps.

## Included designs

| Design | Folder | Specification | Notes |
|---|---|---|---|
| `blocks` | `internal/design/blocks/` | [blocks/SPEC.md](blocks/SPEC.md) | Default. Solid color blocks and app tiles on Services. |
| `ribbon` | `internal/design/ribbon/` | [ribbon/SPEC.md](ribbon/SPEC.md) | Gradient ribbons, hatched tracks, and a ribbon list on Services. |
| `horizon` | `internal/design/horizon/` | [horizon/SPEC.md](horizon/SPEC.md) | Sky-and-hill landscape charts and layered app hills on Services. |

## File boundaries

| Path | Ownership | When removing a design |
|---|---|---|
| `internal/design/<name>/` | All code and spec for one design | Delete the folder |
| `internal/design/all/all.go` | Registry of active designs | Delete the two lines for `<name>` |
| `internal/design/*.go` | Shared canvas, content types, painter, glide, and frame | Keep |
| `internal/design/all/*_test.go` | Shared contract tests and dummy server data | Keep |
| `internal/tui/` | Application state, data fetching, keys, and content | Keep |

## Remove a design

1. Delete `internal/design/<name>/`.
2. In `internal/design/all/all.go`, remove its import and its entry in `Designs`.
3. Run `make check`.

No other Go file may reference a design by name. If a user's `config.toml` still names a removed design, opsie falls back to the first registered design. Do not delete shared helpers in `internal/design/*.go` just because one design was removed.

## Add a design

1. Create `internal/design/<name>/` with a type that implements `design.Design` (defined in `internal/design/design.go`).
2. Add its import and entry to `internal/design/all/all.go`.
3. Run `make check`.

## Rules enforced by tests

The tests in `internal/design/all/` check every registered design:

- **Draw only.** Content, item order, keys, and tap actions are shared across all designs. So is the layout of cards, of details, and of an action's screen (`details.go`, `act.go`): a design draws only the readings at the top of a card (`Figures`) and the surfaces of an action (`Act`, `Step`). If a design needs extra data, add it to `internal/design/content.go` for all designs.
- **Render all content.** Every design must draw every item once, in order, at every tested screen size (`TestEveryDesignDrawsEverything`, `TestEveryDesignDrawsCards`, `TestEveryDesignDrawsActions`, `TestEveryDesignDrawsTheBar`).
- **Readable text.** Every letter and digit on a card and on an action's screen needs a contrast of at least 4.5 (`TestEveryDesignDrawsCards`, `TestActionsCanBeRead`).
- **Say where you are.** The head of a card and of details shows the position in its list (`‹ 3 of 12 ›`) and how it is, in color where that has a `Tone` (`Word`) (`TestEveryDesignSaysWhereItIs`).
- **Keep colors on what is selected.** Text on a selected row keeps its hue. Use `design.Readable(color, behind)` for the shade that can be read there, and make it bold (`TestColorsStayOnWhatIsSelected`).
- **Show how a setting is.** A row's `Tone` colors its value (`Pen.Value`) and nothing else, and its `Box` is drawn with its name (`Pen.Name`). Set `Palette.Own` to the design's color for a value of the user's own (`TestEveryDesignShowsHowSettingsAre`).
- **Draw the sections of a page.** `Sections` draws a tile for each `Section`, and `SectionWidth` says how narrow one can be. Give each its own color (`Section.Color`), and write its rows with `Pen.Settings`. Say how things are in a section once: with its name (`Section.Say`) or as a row (`Section.Lines(true)`), not both. `Strip` gets the section when one is open, and uses its color (`TestEveryDesignDrawsSections`, `TestEveryDesignOpensSections`).
- **Give a note its column.** In a table that is `Noted`, `Line.Sub` is a short note with a column of its own, after `NotedText` columns for the value. A row without one has the whole width.
- **Use the shared chart math.** Draw charts with `Chart.Columns`, `Chart.Col`, and `Pen.Timeline` (`internal/design/plot.go`), so that columns, cursor, times, and taps agree.
- **Stay isolated.** A design may import `internal/design` and standard/external packages, never another design or another `opsie` package (`TestDesignsKeepToThemselves`).
- **No external references.** No Go file outside `internal/design/<name>/` and `internal/design/all/all.go` may mention a design's name (`TestDesignsKeepToThemselves`).
- **Removable cleanly.** opsie must compile and pass `go vet` with any single design removed (`TestEachDesignCanBeRemoved`).
- **No internal animation state.** `internal/design/glide.go` interpolates values before drawing. Because frames render at up to 60 fps, `Draw` must stay fast and allocate minimally.

## Previewing designs

Preview with live data:

```bash
OPSIE_DESIGN=<name> OPSIE_HISTORY=/var/lib/opsie ./bin/opsie preview 130x44
OPSIE_DESIGN=<name> OPSIE_HISTORY=/var/lib/opsie ./bin/opsie preview 45x40 overview:21:25
OPSIE_DESIGN=<name> ./bin/opsie preview 45x40 menu
```

Generate all dummy screens for every design at six sizes:

```bash
FRAMES=/tmp/frames go test ./internal/design/all -run TestFrames
```

See [docs/design.md](../../docs/design.md) for behavioral rules and [docs/behaviour.md](../../docs/behaviour.md) for the full shared interface specification.
