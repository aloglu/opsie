# Progress

<!-- handoff: code=ecb2fcc62ab02d39 entries=3 -->

The line above is written by `make handoff`; don't edit it. Rules: [README.md](README.md#rules-for-every-agent). Stages and steps: [PLAN.md](PLAN.md#the-stages).

## Where it stands

- **Working on:** stage 4, the ten pages in Blocks. Nothing of it is started.
- **Next step:** 4.1, the new list of pages: `tabs` in `internal/tui/tabs.go` becomes the ten of [BEHAVIOUR.md](BEHAVIOUR.md#the-pages), and `screen()` in `overview.go` gives each its `Level`, `Say` and `Chart` (the phone's menu draws them). Then 4.2, before any page.
- **Half done:** the designs can draw every part of the app, but the app only uses that for its first page, when `design = "blocks"`. Everything else is still classic, which is still the default. `frame.go`, `details.go` and `log.go` have only been used with the made-up content of `sample_test.go`.
- **Broken:** nothing known.

### Questions for the owner

None open. Asked for when it comes up: what hurts about how running actions are shown (issue 2).

## Checklist

- [x] 1. The first page, as designs
- [x] 2. These docs
- [x] 3. The frame and the parts of every page
  - [x] 3.1 Roles, `Styled`, palette
  - [x] 3.2 `Sheet`, `Table`, `Line`, `Amount`, charts with parts; in Blocks; shared tests
  - [x] 3.3 `Detail`, `Ask`: beside the list, popup, phone page; buttons
  - [x] 3.4 `Log`, `Find`
- [ ] 4. The ten pages in Blocks
  - [ ] 4.1 The new list of pages
  - [ ] 4.2 Details as content; buttons, questions, inputs, running jobs
  - [ ] 4.3 CPU
  - [ ] 4.4 Memory
  - [ ] 4.5 Services
  - [ ] 4.6 Network
  - [ ] 4.7 Storage
  - [ ] 4.8 Security
  - [ ] 4.9 Agents
  - [ ] 4.10 Settings, with Updates and Backups
  - [ ] 4.11 Logs, one source at a time as now
  - [ ] 4.12 Find, the keys
- [ ] 5. Classic goes
  - [ ] 5.1 Its drawing
  - [ ] 5.2 Its settings; Blocks is the default
  - [ ] 5.3 `motd.go`, `installed.go`
  - [ ] 5.4 Tests
  - [ ] 5.5 Docs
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
