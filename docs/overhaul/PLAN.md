# The plan

What's built, how, and in what order. How far it is: [PROGRESS.md](PROGRESS.md).

## Where things go

```
internal/design/            shared: content.go, canvas.go, design.go, frame.go
internal/design/<name>/     one design, all of it
internal/design/all/        the list of designs, and the tests they all must pass
internal/tui/               opsie: state, keys, and what it says, as content
internal/tui/screen.go      gathers the screen: pages, hints, details, the question, the menu
internal/tui/tabs.go        the ten pages, what needs you on each, going from one to another
internal/tui/moment.go      the time machine, and a reading as a chart
```

The way from data to screen, for every page and everything that opens:

```
Model ──screen()──▶ design.Screen ──design.Draw(d, w, h, screen, view)──▶ Drawing{Text, Targets, Scroll}
(internal/tui)      content only      frame.go: sizes, scrolling, popup,       text for the terminal,
                                      dimming; the design draws each part       what can be tapped
```

- **`internal/tui` decides what's said.** It never mentions a colour, a width of a column, or a design's name.
- **`frame.go` decides where things go**: the numbers in [BEHAVIOUR.md](BEHAVIOUR.md#sizes).
- **A design decides what they look like**: it gets a pen, a place and the content, and returns where it ended.

### The content

**Built** (stage 3): `internal/design/content.go` is the truth, with a comment on every type. What follows is the idea, to read before it.

| Type | What |
|---|---|
| `Screen` | Pages, hints, message; one of `Overview`, `Sheet` or `Log`; and over it `Detail`, `Find`, `Ask` |
| `Sheet` | A page: up to three charts or any number of tiles, its moment, a note, tables |
| `Tile` | One of many things alike, such as an app, with what it uses now; or a `Sum` of them, which fills up the rows |
| `Table`, `Line`, `Amount` | A table, its rows (measured, told, or adding something), and a value with how much that is |
| `Chart` | A timeline (`Values`, `Errors`, `Ticks`; draw `Columns(n)`, which has the reading `Now` as the last of a `Live` one), or `Parts` |
| `Detail` | Everything about one thing: about, charts, facts, steps of an action, text with roles, its last log lines, buttons. `Open` when it has the keys |
| `Button`, `Tone` | Its letter, its name, and how much care it takes: `Usual`, `Main`, `Careful`, `Drastic` |
| `Ask` | A question, with its tone, and an `Input` or a wait if there is one |
| `Log` | Chips, filter, lines |
| `Find` | What's typed and what was found |

### The design interface

**Built** (stage 3): `internal/design/design.go` is the truth.

| Method | Draws |
|---|---|
| `Needs`, `Below` | What needs you, on Overview and on the page it's about, and the sections of Overview (`design.Sections` says how many are beside each other) |
| `Title(p, y, note, moment)` | The one thing to know, or the time and what happened then |
| `Charts(p, y, charts, moment)` | The charts of any page: 1 to 4, timelines or parts |
| `Tiles(p, y, title, rows)` | The apps on Services, each in a colour of its own (`distinct.go`), but for a `Sum`: rows of as many tiles each, over the whole width (`TileSpan`), or a list under the title |
| `TileWidth(w, list)` | The least a tile can be; how many go in a row follows from it (`tiles.go`). A list has the whole page |
| `Table(p, y, table)` | A table, in the width of the pen |
| `LogLine(p, y, rows, line, on)` | The background, time and source of a log line, and its level in the gutter; returns where the text goes and its colour |
| `Strip(p, rect, level)` | The bar over details, and the colour of its text |
| `Heading(p, y, title)` | A title inside details |
| `Inside(p, y, rows, charts, moment)` | Charts in details, in about that many rows |
| `Nav`, `Menu` | Pages |
| `Palette()` | What the frame draws itself: popup, buttons, question, chips, hints, scrollbar, roles |

The frame draws what must work the same everywhere (popup, dimming, question, buttons, chips, hints, the scrollbar) from the palette alone, so a design can't get those wrong.

### Text with roles

**Built**: `internal/design/roles.go`, and the styles that write them in `internal/tui/text.go`.

Around ninety kinds of details build their text with styles (`t.subtle`, `t.warnText`, `t.key`…). A style is a role, written into the line as a marker, which the design's palette turns into a colour when the line is drawn.

- A role is written as an ANSI 256-colour number from 200 up: `\x1b[38;5;201m`; `design.Quiet.Say("…")` writes one. Being real SGR, everything that measures, wraps or cuts text (`ansi.Wrap`, `lipgloss.Width`…) keeps working. Bold stays bold.
- `Pen.Styled(x, y, s) int` reads the markers and looks the colours up in the palette.
- Text that comes from outside (a log, a command's output, a container's name) has its own escape codes taken out *before* it gets a role, as `Canvas.Text` does now, so nothing from outside can colour or move anything.

| Role | Used for now as | Palette |
|---|---|---|
| `Plain` | plain text | `Ink` |
| `Quiet` | `t.subtle`, labels, what only tells | `Soft` |
| `Faint` | `t.dim` | between `Soft` and the ground, still readable (3:1 or more) |
| `Link` | `t.navText`, what opens | `Link` |
| `Key` | `t.key` | `Ink`, bold |
| `Good` | `t.okText` | `Good` |
| `Caution`, `Trouble` | `t.warnText`, `t.dangerText` | `WarnText`, `BadText` |
| `Of + Role(kind)` | series' colours | `Kinds` |

### What's inside details

**Built**: `detailBuilder` in `internal/tui/detail.go` collects content, never drawn lines: `text`, `kv` (a fact), `opens` (a fact that opens something), `row`, `heading`, `chart`, `share`. `detailOf` sends each ID to its function. What happens to buttons is there too (`buttonsOf`, `toneOf`, `arrive`), their order comes from `internal/health/effect.go`, and their letters in `letters.go`.

## What feeds each page

**Built.** `m.tables(tab)` and `m.pageCharts()` ask these, in `internal/tui`. A row's ID is what opens, what Find goes to and what keeps its place.

| Page | Charts | Tables |
|---|---|---|
| Every page | `m.chart(reading, span)` in `moment.go` | What needs you (`needsOn`), in `tabs.go` |
| Overview | `overview.go` | `overview.go`: `needs`, `behindIt`, `today`, what's worth knowing |
| CPU, Memory | `cpuCharts`, `coresChart`, `memoryCharts` (`procs.go`) | `procs.go` |
| Network | `networkCharts` (`network.go`) | `network.go`, `tunnel.go` |
| Storage | `storageCharts` (`storage.go`) | `storage.go`, `disk.go`, `dockerTables` (`apps.go`) |
| Services | `tiles`, `servicesCharts` (`apps.go`) | `apps.go`, `services.go`, `cron.go` |
| Logs | `logChart` (`logs_view.go`) | `logs.go`: `logPage`, `logLines`; `logs_view.go`: the list of logs; `logs_json.go` |
| Security | `triedChart` (`security.go`) | `security.go`, with `portsTable` |
| Agents | `agentsCharts` (`agents.go`) | `agents.go` |
| Settings | none | `sections.go`: what's in which section; `settings.go` (also what `←` `→` do), `updates.go`, `backup.go`, `version.go` |

## New in the backend

| What | Where | For |
|---|---|---|
| **Built**: memory and network of each app, beside CPU, and CPU and memory of the system's services | `AppSample` in `internal/history/apps.go`, in `apps.jsonl` and `services.jsonl`; `appUse` and `serviceUse` in `internal/daemon/daemon.go`; control groups in `internal/metrics/cgroup.go` (`ReadContainer`, `ReadServices`), network from the container's own namespace (`priv.ContainerNet`) | Who was behind it, at any time; apps' charts |
| **Built**: sites' answer times, kept | `sites.jsonl`, `internal/history/sites.go`; the daemon visits them already | Sites at a moment |
| **Built**: kills for running out of memory | the kernel's log of the last week, through the helper (`memory.kills`, `internal/priv/kills.go`), read again every five minutes; `internal/tui/kills.go`. Nothing is recorded: the journal keeps it. Docker's `oom` events aren't needed, as the kernel names the container | Memory, Overview's last day |
| **Built**: one log of everything | `logs.read` in `internal/priv/logs.go`: the journal with `journalctl`, the containers from Docker's socket, merged by time; `fetchLogs`, `take`, `olderLogs` and `entriesOf` in `internal/tui/logs.go`, which add opsie's own runs and audit log | Logs |
| How old a file's format may be | a missing field reads as "not recorded", never as 0 | Updating without losing history |

Each needs: a test with a recorded sample of the real thing, no noticeable load (the daemon runs on small servers: measure, write it in the log), and to work without root by saying what it can't see.

## The stages

A stage is done when everything under it is, its tests pass, and the docs say so. **The app builds and works after every step.**

### 1. The first page, as designs *(done)*

Canvas, content, frame, the list of designs, Blocks' Overview with its time machine, the tests.

### 2. These docs *(done)*

### 3. The frame and the parts of every page *(done)*

1. `Styled`, roles, the palette's new colours.
2. `Sheet`, `Table`, `Line`, `Amount`, charts with `Parts`, `Second` and `Ticks`; `Table` and `Charts` in Blocks; the shared tests (`all_test.go`) cover each with made-up content at every size.
3. `Detail` and `Ask` in the frame: as a popup, as a phone's page; `Strip`, `Inside`, `Facts` in Blocks.
4. `Log` and `Find`.

Done when a made-up page, detail, question and log in Blocks match `images/blocks-*` at 120×40, 80×24 and 46×44.

### 4. The ten pages in Blocks *(done)*

### 5. The old look goes *(done)*

Both in one cut: its drawing, its themes and their command, its settings (`theme`, `background`, `[charts]`, skipped without a message in an old `config.toml`) and its tests. An unknown `design` is the first there is. The login summary (`motd.go`) and `installed.go` print outside the dashboard, in a few plain colours of the terminal's own.

### 6. The backend

The table above, in its order.

### 7. Blocks, finished

At 200×60, 120×40, 100×30, 80×24, 60×40, 46×44 and 30×10, with real data: look at every page and fix what's off. Speed: a frame under 5 ms at 200×60. Then **the owner looks at it and says whether Blocks is done.** Nothing of Ribbon before that.

### 8. Ribbon · 9. Horizon

Each: the folder, its two lines, its spec followed, the shared tests, the same sizes looked at, the owner's yes. If a design needs something the content doesn't say, it's added to the content for all three.

### 10. Tidy up

What's in [README.md](README.md#when-its-all-done).

Not part of this: light terminals, and a better way to show jobs (issue 2), until the owner says more.

## How it's tested

- **Every design**, in `internal/design/all`: draws everything it's given, once and in order; fits every size; has a target for every item; keeps to itself; can be removed.
- **The app**, in `internal/tui`: with a made-up server (`testModel`), through keys and taps, asserting on the content and on text, not on colours.
- **By eye**: there's no test for ugly. `FRAMES=/tmp/frames go test ./internal/design/all -run TestFrames` writes every made-up screen (`sample_test.go`) in every design and at six sizes to files; `cat` one in a truecolor terminal. For the real thing, `make preview` or `OPSIE_DESIGN=… ./bin/opsie preview 120x40 SCREEN` prints a frame. Compare either with `images/`.

```bash
make check                                  # what CI runs
go test ./... 2>&1 | grep -E '^(---|FAIL|ok)' | grep -v '^ok'   # only what fails
```
