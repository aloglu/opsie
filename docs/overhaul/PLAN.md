# The plan

What's built, how, and in what order. How far it is: [PROGRESS.md](PROGRESS.md).

## Where things go

```
internal/design/            shared: content.go, canvas.go, design.go, frame.go
internal/design/<name>/     one design, all of it
internal/design/all/        the list of designs, and the tests they all must pass
internal/tui/               opsie: state, keys, and what it says, as content
internal/tui/overview.go    builds Overview's content (built; the pattern for the other pages)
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
| `Sheet` | A page: up to two charts, its moment, a note, tables |
| `Table`, `Line`, `Amount` | A table, its rows (measured, told, or adding something), and a value with how much that is |
| `Chart` | A timeline (`Values`, `Errors`, `Ticks`), or `Parts` |
| `Detail` | Everything about one thing: about, charts, facts, steps of an action, text with roles, its last log lines, buttons. `Open` when it has the keys |
| `Ask` | A question, with an `Input` or a wait if there is one |
| `Log` | Chips, filter, lines |
| `Find` | What's typed and what was found |

`Need` still has no field for *more about it* (column 42 in the specs): add it with step 4.1, for every design.

### The design interface

**Built** (stage 3): `internal/design/design.go` is the truth.

| Method | Draws |
|---|---|
| `Needs`, `Behind`, `Also` | Overview's parts |
| `Title(p, y, note, moment)` | The one thing to know, or the time and what happened then |
| `Charts(p, y, charts, moment)` | The charts of any page: 1, 2 or 4, timelines or parts |
| `Table(p, y, table)` | A table, in the width of the pen |
| `LogLine(p, y, rows, line, on)` | The background, time and source of a log line; returns where the text goes and its colour |
| `Strip(p, rect, level)` | The bar over details, and the colour of its text |
| `Heading(p, y, title)` | A title inside details |
| `Inside(p, y, rows, charts, moment)` | Charts in details, in about that many rows |
| `Nav`, `Menu` | Pages |
| `Palette()` | What the frame draws itself: popup, buttons, question, chips, hints, scrollbar, roles |

The frame draws what must work the same everywhere (popup, dimming, question, buttons, chips, hints, the scrollbar) from the palette alone, so a design can't get those wrong.

### Text with roles

**Built** (stage 3): `internal/design/roles.go`. What's left is making the classic theme's styles write roles (step 4.2): `Role.Number()` is the colour to give `lipgloss`.

Around ninety kinds of details build their text with the classic theme's styles (`t.subtle`, `t.warnText`, `t.key`…). That text stays. What changes is what a style *is*: a role, written into the line as a marker, which the design's palette turns into a colour when the line is drawn.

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

### What was drawn inside details

Charts, bars and gauges are now strings with colours in them, in the middle of a detail's text. They become content: `detailBuilder` collects charts (`b.chart(design.Chart)`) and amounts, and the design draws them above the text. To replace: `historyCharts`, `spanChart`, `timeAxis`, `sinceOpened` (`history.go`), `stackBar`, `gauge`, `rangeGauge`, `plot…` (`draw.go`, `charts.go`), `dailyChart`, `groupedDays` (`agents.go`), `diskGauge`, `shareRow`, `eightDays` (`storage.go`).

A detail's charts follow the page's moment. The last hour and 7 days, which details have today, stay as a choice: button `h` goes from a day to an hour to a week. The average and the highest stay, as the chart's note.

## What feeds each page

The functions are in `internal/tui`. What builds a section of rows today becomes a `design.Table`; the rows keep their item IDs, so details, Find and links keep working.

| Page | From today's |
|---|---|
| Overview | `overview.go` (built) |
| CPU | `procsSection`, `procRow` (`procs.go`), load and cores from `serverSection` (`pages.go`), `cpuBusiest`, `appCPU` (`history.go`) |
| Memory | `memorySection`, `memParts` (`pages.go`), `procsSection` sorted by memory; kills: new |
| Network | `flows` (`pages.go`), `trafficSection`, `siteSpeeds`, `pathSection`, `addrSection`, `speedSection` (`network.go`), `portsSection` (`security.go`), sites from `tunnel.go` |
| Storage | `diskSection`, `otherDisks`, `foldersSection`, `cleanSection`, `activitySection`, `dockerDiskSection` (`storage.go`), `diskPace` (`pages.go`) |
| Services | `appsPage`, `appRow`, `dockerUse` (`apps.go`), `servicesSections` (`services.go`), `cronSection` (`cron.go`), `idleSection` (`tunnel.go`) |
| Logs | `logs.go` (one source at a time now), `auditList` (`audit.go`), `jobsFor`, `runDetail` (`jobs_view.go`); merged: new |
| Security | `accessSection`, `sessionsSection`, `loginsSection`, `keysSection`, `firewallSection`, `attemptsSection` (`security.go`) |
| Agents | `limitsSection`, `tokensSection`, `moneySection` (`agents.go`) |
| Settings | `settingsSections` (`settings.go`), `updatesSections` (`updates.go`), backups from `backup.go`, `move.go`, version from `version.go` |

Details come from `detailOf` (`detail.go`), which sends each ID to its function. They stay, and return a `design.Detail` in place of drawn lines. What happens to buttons (`buttonsOf`, the stages, `letters`, `safeButton`, `pressOn`) is in `detail.go` and `panel.go`; the logic stays, the drawing goes.

## New in the backend

| What | Where | For |
|---|---|---|
| Memory and network of each app, beside CPU | `AppSample` in `internal/history/apps.go`; `appUse` in `internal/daemon/daemon.go`; cgroups in `internal/metrics/cgroup.go` (`memory.current`; network from the container's own namespace, or Docker's stats) | Who was behind it, at any time; apps' charts |
| Sites' answer times, kept | beside the history; the daemon visits them already | Sites at a moment |
| Kills for running out of memory | the kernel's log through the helper (`internal/priv`), and Docker's `oom` events | Memory |
| One log of everything | `journalctl` and `docker logs` through the helper, merged by time, read in pages, with opsie's own runs and audit log | Logs |
| How old a file's format may be | a missing field reads as "not recorded", never as 0 | Updating without losing history |

Each needs: a test with a recorded sample of the real thing, no noticeable load (the daemon runs on small servers: measure, write it in the log), and to work without root by saying what it can't see.

## The stages

A stage is done when everything under it is, its tests pass, and the docs say so. **The app builds and works after every step**; while classic is there, pages that aren't converted yet show in it.

### 1. The first page, as designs *(done)*

Canvas, content, frame, the list of designs, Blocks' Overview with its time machine, the tests.

### 2. These docs *(done)*

### 3. The frame and the parts of every page *(done)*

1. `Styled`, roles, the palette's new colours.
2. `Sheet`, `Table`, `Line`, `Amount`, charts with `Parts`, `Second` and `Ticks`; `Table` and `Charts` in Blocks; the shared tests (`all_test.go`) cover each with made-up content at every size.
3. `Detail` and `Ask` in the frame: beside the list, as a popup, as a phone's page; `Strip`, `Inside`, `Facts` in Blocks.
4. `Log` and `Find`.

Done when a made-up page, detail, question and log in Blocks match `images/blocks-*` at 120×40, 80×24 and 46×44.

### 4. The ten pages in Blocks

1. The new list of pages: keys, IDs, old names still understood by `opsie preview`.
2. Details: `detailBuilder` gives content. All of them go through it at once; then buttons, questions, inputs and running jobs.
3. Pages, one at a time, each with its tests: CPU, Memory, Services, Network, Storage, Security, Agents, Settings, Logs.
4. Find, `?`, shell and the rest that opens.

Done when every item of every page opens, acts and closes, at three sizes, with real data, and nothing is lost that 1.2.1 could do. Go through [the guides](../README.md) page by page to check that.

### 5. Classic goes

1. Delete what draws it: `theme.go` but for roles, `themes.go`, `themes/`, `draw.go`, `cards.go`, the layout in `sections.go`, `charts.go`, and the classic parts of `view.go`, `now.go`, `pages.go`, `panel.go`, `tabs.go`, `settings.go`.
2. Settings: `theme`, `background` and `[charts]` go, and are skipped without a message in an old `config.toml`; `design` is `"blocks"` unless it says otherwise; `"classic"`, or a name nobody knows, is Blocks. The command `opsie themes` goes.
3. `motd.go` (the login summary) and `installed.go` print outside the dashboard, on the owner's own terminal background: they get a few plain colours of their own.
4. Tests of how classic looked go. Tests of how opsie *behaves* stay, rewritten for the new pages where they must be. List in the log which were dropped and why.
5. Docs: <a id="docs-design-md"></a>every rule in `design.md` about the classic look is replaced by [BEHAVIOUR.md](BEHAVIOUR.md)'s; the guides in `docs/` are rearranged for the ten pages; `configuration.md`, `README.md` and its pictures.

Done when `grep -ri classic internal cmd docs README.md` finds nothing but history, and `go vet`, the tests and `make check` pass.

### 6. The backend

The table above, in its order.

### 7. Blocks, finished

At 200×60, 120×40, 104×30, 80×24, 60×40, 46×44 and 30×10, with real data: look at every page and fix what's off. Speed: a frame under 5 ms at 200×60. Then **the owner looks at it and says whether Blocks is done.** Nothing of Ribbon before that.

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
