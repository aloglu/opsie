# Progress

<!-- handoff: code=f19442baefb92a85 entries=7 -->

The line above is written by `make handoff`; don't edit it. Rules: [README.md](README.md#rules-for-every-agent). Stages and steps: [PLAN.md](PLAN.md#the-stages).

## Where it stands

- **Working on:** nothing half-way. Blocks draws all of opsie and is the default; the old look is gone, with its themes and settings.
- **Next step:** none until the owner has looked at Logs (question 1). Then 6.1. Don't change the layout before that.
- **Half done:** nothing. What's marked *(stage 6)* in [BEHAVIOUR.md](BEHAVIOUR.md) isn't there yet, and nothing in the app pretends it is.
- **Broken:** nothing known.

### Questions for the owner

1. **Logs, done over** (2026-12-19). The owner found the new layout "pretty good", but Logs "terribly designed", and asked for nothing over the graphs, the filter typed where its key is, keys from one popup to the next, and a better bar on a phone. All of it is built: is Logs right now?

Asked for when it comes up: what hurts about how running actions are shown (issue 2).

## Checklist

- [x] 1. The first page, as designs
- [x] 2. These docs
- [x] 3. The frame and the parts of every page
  - [x] 3.1 Roles, `Styled`, palette
  - [x] 3.2 `Sheet`, `Table`, `Line`, `Amount`, charts with parts; in Blocks; shared tests
  - [x] 3.3 `Detail`, `Ask`: beside the list, popup, phone page; buttons
  - [x] 3.4 `Log`, `Find`
- [x] 4. The ten pages in Blocks
  - [x] 4.1 The new list of pages
  - [x] 4.2 Details as content; buttons, questions, inputs, running jobs
  - [x] 4.3 CPU
  - [x] 4.4 Memory
  - [x] 4.5 Services
  - [x] 4.6 Network
  - [x] 4.7 Storage
  - [x] 4.8 Security
  - [x] 4.9 Agents
  - [x] 4.10 Settings, with Updates and Backups
  - [x] 4.11 Logs, one source at a time as now
  - [x] 4.12 Find, the keys
- [x] 5. The old look goes
  - [x] 5.1 Its drawing
  - [x] 5.2 Its settings; Blocks is the default
  - [x] 5.3 `motd.go`, `installed.go`
  - [x] 5.4 Tests
  - [x] 5.5 Docs
- [ ] 6. The backend
  - [ ] 6.1 Memory and network of each app, recorded
  - [ ] 6.2 Sites' answer times, kept
  - [ ] 6.3 Kills for running out of memory
  - [ ] 6.4 One log of everything
- [ ] 7. Blocks, finished; **the owner says yes**
- [ ] 8. Ribbon; **the owner says yes**
- [ ] 9. Horizon; **the owner says yes**
- [ ] 10. Tidy up

## Log

Newest first. Copy this for a new entry, and fill in every line:

```
 ### YYYY-MM-DD, steps
 - **Who:** agent and model
 - **Did:** what changed, and where
 - **Checked:** what was run and looked at, and what came out; what wasn't checked
 - **Left:** what's unfinished, broken, or found on the way
```

(Without the space in front.)

### 2026-12-19, Logs done over, jumping, the phone's bar
- **Who:** Claude Code, Opus 5.5
- **Did:** Overview's charts are first, with its title and what needs you under them (`frame.go`). Logs has a chart of when its lines were written with the errors in it, a gutter for times and levels, days as titles, JSON as text (`logs_json.go`), what's filtered by marked in the lines, a list of logs in a popup (`logs_view.go`), and no lit line while it follows; the filter is typed in the hints (`Hint.Input`). `[` `]` and `‹ ›` go from one item's details to the next (`jump.go`, `Detail.Place`). A phone's bar has signs (`Page.Icon`) and shares its width evenly.
- **Checked:** `make check`. New tests: `TestLogChart`, `TestFilterIsTypedInPlace`, `TestLogsList`, `TestJSONLinesArePlain`, `TestJumpingBetweenDetails`, `TestChartsAreAtTheTop`. Looked at with real data at 120×40, 80×24 and 46×44, and Logs driven by hand in tmux: list, filter, selecting. Not looked at: the signs in a real phone's font.
- **Left:** the owner's verdict. Formats other than JSON (logfmt) are shown as written.

### 2026-12-19, the layout of Blocks done over
- **Who:** Claude Code, Opus 5.5
- **Did:** what the owner agreed to. *Frame:* details are a popup on every page (a phone's page as before), with the way out in its head and its buttons on a foot; nothing is beside a list any more; empty rows round titles, charts and notes unless the screen is short; the hints stay bright under a popup; a tap opens a row at once everywhere but on Logs. *Blocks:* tables have a column for more about each row from 100 columns and line up with each other, all tiles on Overview are 9 rows, calm heads are *raised*. *opsie:* Settings is nine sections (`sections.go`) that open with their tables (`Detail.Tables`); open ports are on Security, Docker's room on Storage; the disk's forecast has its own line on Overview (`Overview.Soon`). Specs, design rules and guides say the same.
- **Checked:** `make check`. New tests: `TestSettingsAreInSections`, `TestWhereThingsAre`; those about details beside a list now hold popups to the same. Looked at with real data: every page at 120×40; some at 200×60, 160×50, 80×24 and 46×44; popups of an app, sections and power. Not looked at: the question over a popup.
- **Left:** the owner's verdict.

### 2026-12-19, feedback on Blocks
- **Who:** Claude Code, Opus 5.5
- **Did:** wrote down what the owner said about the built pages, and what was proposed, under "Questions for the owner". No code changed.
- **Checked:** `make check`.
- **Left:** the owner's answer. Then BEHAVIOUR.md and BLOCKS.md change first, and the code with them.

### 2026-12-19, stages 4 and 5
- **Who:** Claude Code, Opus 5.5
- **Did:** the whole interface goes through `internal/design`, in one cut. `internal/tui`: the ten pages (`tabs.go`, `screen.go`, `tables.go` and a file a subject), the time machine on all timed pages (`moment.go`), details as content (`detail.go`, `letters.go`, `tail.go`), the Logs page (`logs.go`), Find, the keys, `opsie preview`'s screens. Gone: `theme.go`, `themes.go`, `themes/`, `draw.go`, `cards.go`, `charts.go`, `now.go`, `pages.go`, `panel.go`, `sections.go`, `view.go`, the command `opsie themes`, the settings `theme`, `background` and `[charts]`, and ntcharts. In `internal/priv`, failed logins now come with their times and who was tried. `docs/design.md` and the guides are rewritten for this. Found by converting the tests and fixed: an app with nothing recorded didn't say why it has no chart; a DeepSeek balance was hidden when requests are refused; a `+03` offset was left in log lines; the system and kernel weren't said anywhere (now in Restart or shut down); Security never read the history, so its day couldn't be moved through.
- **Tests dropped**, as they only described the old look: TestChartFitsWidth, TestThemes, TestThemeFiles, TestColumnsAreTheirReadingsColor, TestArrowsMoveBetweenColumns, TestArrowsFollowColumns, TestSelectionCoversWrappedItem, TestSelectionDoesNotCoverCharts, TestChartPeakLeavesHeadroom, TestDayChartsAreItems, TestDayAxis, TestFillBar, TestChartsMarkOnlyTrouble, TestBannerHighlightsInItsColor, TestPhoneBarMarksThePage, TestChangedListsWhatYouChanged, TestSettingsSectionsHaveEnds, TestPhoneBlockIsEven, TestEveryRowThatOpensEndsInAMark, TestFactsAreQuiet, TestDetailHeaderIsThePageName, and those in `charts_test.go`. Replaced by one of another name: TestOwnStamps (TestDrawnLog), TestPhoneBarHasEveryPage (TestPhoneReachesEverything), TestFooterHintsAreTappable (TestHintsShowTheKeysThatWork), TestNowListsWhatNeedsYou (TestOverviewListsWhatNeedsYou). New: failed logins by time, the disk's days on Overview, thresholds in steps, facts that open, taps on log lines, timed pages reading the history.
- **Checked:** vet, gofmt, staticcheck (only old ST1005 notes in `agents`), all tests, `-race` on `tui`, `design` and `priv`. Every test and link named in the docs exists. Looked at with real data (`opsie preview`): all ten pages at 120×40; Overview, CPU, Services, Storage, Logs, Settings and Find at 80×24; Overview, Services, Settings, Security, Network, Storage, Logs, the menu and a container's details at 46×44. Not checked: an action run from the new interface on a real server (the jobs' tests pass), speed at 200×60 (stage 7), a real phone.
- **Left:** nothing committed since `7d39eda`. Background checks must be on for a day before Overview's charts and "CPU by app" are full. Logs shows one log at a time and has no chart until 6.4.

### 2026-12-19, stage 3
- **Who:** Claude Code, Opus 5.5
- **Did:** `internal/design`: text with roles (`roles.go`); content for tables, details, questions, the log and Find (`content.go`); the frame for all of them (`frame.go`, `details.go`, `log.go`); the interface and palette to match (`design.go`). Blocks draws all of it, and the phone's menu with its charts. Phones are now under 76 columns, not 72: ten names didn't fit. In `internal/tui` only `overview.go` changed, to fit (and `1010K/s` is now `1.0M/s`).
- **Checked:** vet, gofmt and all tests; `internal/design` with `-race`. New shared tests: tables, details and the log are whole and in order; every screen at 9 widths and 6 heights; nothing to press behind a question; the palette's contrast. Looked at every made-up screen at 120×40, 80×24 and 46×44, and some at 30×20, 104×28 and 180×50, beside the reference. The first page and the menu also with real data (`opsie preview`). Not checked: the other screens with real data, as nothing uses them yet.
- **Left:** on a page as small as 30×20, details have one row for charts between the text and the buttons; they scroll. `Need` has no *more about it* yet (see PLAN.md).

### 2026-12-19, stage 2
- **Who:** Claude Code, Opus 5.5
- **Did:** wrote this folder: the plan, the behaviour, a spec for each design, the reference's source and pictures. Added `make handoff` and its check to `make check` and CI. Made the tests use UTC, so `TestCronSaysWhetherItRuns` passes in any time zone (it failed on servers that aren't in UTC; the app was right).
- **Checked:** `go vet`, gofmt and all tests pass, also on this server's +03 time. Every link in these docs leads somewhere. The commands in README.md run. The handoff check was tried against a change after the stamp, a stamp without a new entry, and an entry with a line missing: it refused each. The pictures were looked at. The specs were written from the reference's code; nobody has built from them yet.
- **Left:** nothing of the app was changed in this step. The branch `designs` has never been committed.

### 2026-12-19, stage 1
- **Who:** Claude Code, Opus 5.5
- **Did:** `internal/design` (canvas, content, interface, frame, the list, the tests), Blocks' Overview, nav and phone menu; `internal/tui/overview.go` (content from the model, the time machine, keys, taps); the setting `design`; `OPSIE_DESIGN` and `OPSIE_HISTORY` for previews. Fixed on the way: a design set only in memory was lost when `config.toml` was reread; uneven hour labels; warnings in the colour of problems; a list of needs that filled the screen (now five and "more").
- **Checked:** vet, gofmt, all tests but the time zone one above, `-race` on `internal/design`. Naming the design from outside its folder made the guard tests fail, as meant. Run in tmux at 130×44 and 45×40 with real data. A frame takes 3.2 ms at 200×60.
- **Left:** Overview says all is well while a disk may have days left, because only Storage works out the pace (`diskPace` in `pages.go`): do this with step 4.7.
