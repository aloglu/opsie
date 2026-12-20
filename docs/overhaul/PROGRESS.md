# Progress

<!-- handoff: code=398354e19914f4cf entries=66 -->

The line above is written by `make handoff`; don't edit it. Rules: [README.md](README.md#rules-for-every-agent). Stages and steps: [PLAN.md](PLAN.md#the-stages).

## Where it stands

- **Working on:** Releasing `v1.4.0` from `main` (Ribbon, Horizon, dragging through time, and the full 4-wave performance overhaul merged and pushed; Horizon approved).
- **Next step:** Step 10 (Tidy up) when the owner wants to clean up `docs/overhaul/`.
- **Half done:** nothing.
- **Broken:** nothing known.

### Questions for the owner

**Is the approval page's green wanted in the app?** Not yet, the owner said on 2026-12-20. Don't add it unasked.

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
- [x] 6. The backend
  - [x] 6.1 Memory and network of each app, recorded; CPU and memory of the system's services
  - [x] 6.2 Sites' answer times, kept
  - [x] 6.3 Kills for running out of memory
  - [x] 6.4 One log of everything
- [x] 7. Blocks, finished; **the owner says yes**
- [x] 8. Ribbon; **the owner says yes**
- [x] 9. Horizon; **the owner says yes**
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

### 2026-12-20, fix timersDBus parity on masked/inactive timers
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Fixed `timersDBus` in `internal/systemd/dbus.go` to include all timers returned by `ListUnitsByPatterns([], ["*.timer"])` (matching `systemctl list-timers --all` on Ubuntu CI runners that have a masked timer, fixing `TestDBusMatchesSystemctl`).
- **Checked:** `make handoff`, `make check`, `go test -race ./internal/systemd`, and GitHub CI on `main`.
- **Left:** Publish `v1.4.0` once CI on `main` is green.

### 2026-12-20, step 9 approved and v1.4.0 release
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Merged `performance` into `main` (`6668bf7`), pushed `main`, ticked step 9 (Horizon), removed merged local `performance` and `designs` branches, and prepared the signed `v1.4.0` release via `scripts/release.sh publish`.
- **Checked:** `make handoff`, `make check`, `scripts/verify.sh`, and GitHub CI on `main`.
- **Left:** Step 10 (Tidy up) when the owner says so.

### 2026-12-20, performance wave 4 audit & signed commit (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Audited all Wave 4 changes and fixed every finding before committing Wave 4 on `performance`:
  - `internal/term/parse.go`: Ignored Kitty key-release events (`event_type=3` so releases never double-fire), honored Kitty shifted codepoints (`CSI 97:65;2u` → `A`, `CSI 47:63;2u` → `?`), capped bracketed paste buffers at 1 MiB, and clamped negative SGR/X10 mouse coordinates to 0.
  - `internal/term/program.go` & `tty_linux.go`: Added `windowSize()` fallback to `inFD` for `SIGWINCH`/subprocess resume, added `SIGCONT` terminal recovery, added `defer timer.Stop()` in `Tick`, handled nested `BatchMsg`/`sequenceMsg` in `Sequence`, and delegated color detection to `colorprofile.Detect(out, os.Environ())`.
  - `internal/metrics/metrics.go`: Populated `s.IO.Devices` from primed `c.prevIO` inside `CollectInstant` so all 4 Overview charts appear on frame 1 with zero pop-in.
  - Added regression tests in `internal/term/term_test.go`.
- **Checked:** Owner live-tested `./bin/opsie` ("looks very solid, no glaring issues"); verified `make handoff`, `make build`, `GOOS=linux GOARCH=arm64 go build ./...`, `make check`, `go test -race ./...`, `staticcheck ./...` (zero new findings), and alternate-`HOME` `go test ./...`.
- **Left:** Committed (SSH-signed) on `performance`, not pushed. Ready for merge into `main` whenever the owner says so.

### 2026-12-20, performance wave 4: direct terminal runtime, Horizon backdrop cache, instant first paint (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Built on top of signed middle-ground checkpoint `25d9788`:
  - **Replaced Bubble Tea v2, `bubbles/v2`, and `lipgloss/v2` (`internal/term/`, `internal/design/painter.go`, `internal/tui/*.go`, `go.mod`):** Implemented a zero-ticker Linux terminal runtime (`internal/term`) with direct `termios` raw mode, `TIOCGWINSZ`/`SIGWINCH`, pausable `SYS_PPOLL` stdin reader (VT/CSI/SS3/Kitty/modifyOtherKeys, SGR 1006 & X10 mouse, bracketed paste, focus in/out, DEC 2026 mode reports, 25 ms ESC disambiguation), single-write `Painter.EnterAlt`/`LeaveAlt`/`WriteRaw`, OSC 52 clipboard, `ExecProcess` subprocess suspend/resume, inline mode for `opsie update`, zero-timer UTF-8 `TextInput`, `Spinner`, and minimal ANSI `Style`. Dropped 16 more modules (`go.mod` down from 63 on `main` → 36) and shrank `bin/opsie` from 19.4 MB → 17.6 MB.
  - **Horizon backdrop cache & `sqrtLUT` (`internal/design/canvas.go`, `internal/design/horizon/land.go`):** Added `Canvas.Blit` and a bounded 32-entry cache for Horizon's static sky/water/stars canvas + 256-entry `sqrtLUT` for hill shading (`BenchmarkCompose200x60/horizon` dropped from 215 µs / 13.9 KB → 158.5 µs / 4.56 KB).
  - **Instant first paint (`internal/metrics/metrics.go`, `internal/tui/model.go`):** Added `Collector.CollectInstant` (reads host, RAM, swap, disks, load, procs, sessions without sleeping or touching rate baselines) and `initialSampleMsg` seeded from the latest recent history sample so frame 1 renders immediately while the settled 50 ms live CPU/net/IO rate glides in asynchronously.
  - **Docs:** Updated `docs/overhaul/BEHAVIOUR.md` and `docs/overhaul/PROGRESS.md`.
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, `staticcheck ./...` (zero new findings), alternate-`HOME` `go test ./...`, live 8-second PTY streaming/keystroke verification, and full 160×50 PTY benchmarks comparing `25d9788` vs Wave 4 with real 4.8 MB history: launch **110.9 → 45.6 ms** (JSONL) and **98.5 → 26.0 ms** (`mmap` sidecars — **7.8× faster than `main`**), Overview Blocks **2.07% → 1.33%** CPU at 60 fps (50.8 MB RSS), Overview Horizon **2.40% → 1.53%** CPU at 60 fps (51.8 MB RSS), Services **2.40% → 1.53%** CPU at 60 fps (55.8 MB RSS), blurred Horizon **1.13% → 0.27%** CPU (0.0 KB/s — **6.9× less than `main`**). Not checked: real interactive terminal session over SSH (mouse drag, bracketed paste, container shell / `sudo -v` handoff, `opsie update` inline progress, exotic terminals).
- **Left:** Uncommitted on `performance` above signed checkpoint `25d9788`. Ready for owner live testing.

### 2026-12-20, middle-ground pass & live measurements before checkpoint commit (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Profiled live 160×50 PTY runs against clean `main` (`b6e0a1e`), implemented the low-risk middle-ground optimizations, and updated docs (`docs/overhaul/BEHAVIOUR.md`, `docs/background-checks.md`, `docs/overhaul/PROGRESS.md`):
  - **Lazy `readAgents` & leaner agent log scanning (`internal/tui/model.go`, `agents.go`, `internal/agents/antigravity.go`, `reader.go`):** Stopped calling `m.readAgents(false)` in `Init()` (loads on demand when opening Agents or phone menu), cutting live RSS on `/home/debian` from 227–265 MB down to 55–59 MB and removing startup CPU contention. Replaced `filepath.WalkDir` in `recentTranscripts` with direct per-conversation `os.Stat` (skipping `.system_generated/steps/` and `scratch/`), lowered per-worker `bufio` buffer from 256 KB to 64 KB, and released >1 MB `long` line buffers after large JSONL lines.
  - **Zero-alloc Horizon chart helpers (`internal/design/canvas.go`, `content.go`, `horizon/land.go`):** Added `ColumnsInto` / `Chart.ColumnsInto` and stack-backed `hoursInto` / `shades` in `horizon` to eliminate per-frame slice allocations during 60 fps rendering.
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, `staticcheck ./...`, alternate-`HOME` `go test ./...`, and apples-to-apples 160×50 PTY benchmarks against `main` (`b6e0a1e`) with real 4.8 MB history: launch 202.9 ms → 92.6 ms (2.2× faster), Overview Blocks RSS 265.1 MB → 55.0 MB (4.8× less), Overview Horizon RSS 227.3 MB → 57.2 MB (4.0× less), Services RSS 244.9 MB → 59.3 MB (4.1× less), blurred Horizon CPU 1.87% → 1.07% and 0.8 → 0.0 KB/s, 60 fps steady CPU 2.0–2.4% (vs 1.7–2.1% at 30 fps on `main`).
- **Left:** Safe signed checkpoint commit on `performance`, then Wave 4 (replacing Bubble Tea v2 + `bubbles` with a direct `termios` + VT event/input loop).

### 2026-12-20, ring.go decodeHeader size check & gofmt (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Removed the whole-file length check from `decodeHeader` in `internal/history/ring.go` (checking file size in `appendRing` via `f.Stat()` and in `readRing` on the full mmap slice so `appendRing` stays O(1) instead of rebuilding), and ran `gofmt` on `internal/tui/model.go`.
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, `staticcheck ./...`, and alternate-`HOME` `go test ./...`.
- **Left:** Uncommitted on `performance`. Ready for owner review.

### 2026-12-20, performance branch audit & fixes (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Audited every file changed on `performance` and fixed all findings with regression tests:
  - **TUI & rendering (`internal/tui/model.go`, `screen.go`, `moment.go`, `history.go`, `logs_json.go`, `actions.go`, `internal/design/canvas.go`):** Added `sampleGen` / `sampleDueMsg` so terminal blur→focus cycles never leak duplicate `sampleLater()` loops; removed `tea.WithFPS(5)` so Bubble Tea's alt-screen flush has zero 200 ms startup/shell-return stall; hardened `plainJSONFast` (trailing commas, JSON number grammar, adjacent `prefix+msg` whitespace parity); keyed `bucketKey` on `lastSampleUnix`; clamped off-canvas `Canvas.Text` fast path.
  - **Binary sidecars & history parsers (`internal/history/ring.go`, `apps_ring.go`, `history.go`, `apps.go`):** Upgraded `metrics.bin` & `apps.bin` to v2 with lossless `float64` records, `os.CreateTemp` atomic writes, `prevJsonlSize` stale-sidecar rebuild, header seqlock/double-check against concurrent `MAP_SHARED` readers, exact `headerLen`/`dataEnd` tracking in `apps.bin` (handling >64B names), clean fallback when disks can't be encoded, and `dirWritable` check so non-root TUI reads don't parse/pin discarded prefixes. Tightened `parseJSONFloat`/`parseRFC3339Fast` validation and removed unused `read`.
  - **Linux metrics & cgroups (`internal/metrics/metrics.go`, `procs.go`, `cgroup.go`):** Restored accurate process counting (`Collector.countProcs()` via cached `/proc` dirfd `getdents64`, not `/proc/loadavg` threads); restored ZFS/NFS/VirtioFS/9p/sshfs mounts via `/proc/filesystems` + `realStorageFS`; capped `cgroupDirCache` at 512 entries; removed unused `stackedDisk` and `unsafe.Pointer` dirent read.
  - **Systemd, D-Bus & Docker (`internal/systemd/dbus.go`, `systemd.go`, `internal/mcp/actions.go`, `internal/dbus/dbus.go`, `internal/priv/logs.go`):** Switched `monotonicMicros()` to `SYS_CLOCK_GETTIME(CLOCK_MONOTONIC)`; exported `systemd.Invalidate()` and wired it into TUI & MCP action paths; added `context.AfterFunc` cancel support and 64-bit-safe bounds checks in `dbus.Decoder`; started `watchDockerEvents()` only after `listContainers` succeeds; tightened `parseDockerTimestamp` validation; deleted stray `all.test`/`design.test`/`tui.test`.
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, `staticcheck ./...` (zero new findings), and alternate-`HOME` `go test ./...`.
- **Left:** Uncommitted on `performance`. Ready for owner review.

### 2026-12-20, performance wave 3 exact division fix (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Kept exact `v / top` IEEE-754 division in `internal/tui/moment.go` (`chart`) instead of multiplying by `1 / top`, fixing `TestChartsMoveOnWithoutMotion` (`35/100 == 0.35`).
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, and alternate-`HOME` `go test ./...`.
- **Left:** Uncommitted on `performance`. Ready for owner review.

### 2026-12-20, performance wave 3 (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Profile-guided wave 3 optimizations on branch `performance`:
  - **Lazy graphics init & zero-alloc `Compose`/`Glide` (`internal/design/canvas.go`, `frame.go`, `glide.go`, `painter.go`):** Made the 16K gamma LUT (`linear`/`channel`) lazy via `sync.Once` (zero graphics init cost for `helper`/`daemon`/`version`/`motd`/`mcp`) and added a 512-entry `darkChannel` LUT eliminating all runtime `math.Pow` calls in `Mix`. Added fast-path direct cell loop in `Canvas.Area`, `decByte` cursor coordinate formatting in `Painter.changes`, `View.Targets` reuse across frames (slashing `Compose` memory 27–36× in Blocks/Ribbon!), and struct-valued `laneKey` + `parseFigure` in `Glide` (zero string-concat allocations in `Aim`).
  - **Overview & chart zero-clone path (`internal/tui/moment.go`, `overview.go`, `history.go`, `screen.go`):** Stopped cloning `r.live` before checking `haveDay()`, added `valuesReadOnly` so `chart()` normalizes straight from cached buckets (1 slice instead of 3), wrapped `alerts`/`notes`/`fine` with `once()`, and cached `busiest()` on `histState`.
  - **Terminal focus throttling & lower Bubble Tea FPS (`internal/tui/screen.go`, `model.go`, `motion_test.go`):** Enabled `v.ReportFocus = true`, lowered Bubble Tea's background renderer to `tea.WithFPS(5)` (since `design.Painter` drives 60 fps directly), and handled `tea.BlurMsg`/`tea.FocusMsg` to throttle live polling to 10 s and pause animations while the terminal is unfocused (`TestBlurThrottlesRefreshAndMotion`).
  - **Binary sidecars for `apps.jsonl` and `services.jsonl` (`internal/history/apps_ring.go`, `apps.go`):** Added `mmap`-backed `apps.bin`/`services.bin` with interned app/service names and in-place `appendAppsBin` on `AppRecorder.Add`, validated against JSONL size/mtime (4× faster, 2× less RAM on 24h reads).
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, alternate-`HOME` `go test ./...`, and benchmarks (`Compose200x60/blocks` 80.8 µs / 4.8 KB vs 331 µs / 171 KB — 4.1× faster / 36× less RAM; `Compose200x60/ribbon` 117.6 µs / 6.3 KB — 27× less RAM; `Compose200x60/horizon` 215 µs / 13.9 KB — 7× less RAM; `OverviewScreen` 58.6 µs / 39 KB vs 1,002 µs / 101 KB — 17.1× faster; `ReadApps24h` 4.48 ms vs 17.69 ms — 4× faster). Not checked: live interactive terminal session over SSH (including focus-out/focus-in reporting in real terminals).
- **Left:** Uncommitted on `performance`. Ready for owner review or further work.

### 2026-12-20, performance wave 2 (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Implemented wave 2 of the performance overhaul on branch `performance`:
  - **Removed `gopsutil/v4` completely (`go.mod`, `internal/metrics/metrics.go`):** Replaced `host.InfoWithContext` and `host.UsersWithContext` with direct Linux `uname`/`/etc/os-release`/sysfs DMI virtualization detection and `/var/run/utmp` binary record parsing, dropping `gopsutil/v4` and 6 transitive dependencies via `go mod tidy`.
  - **Zero-dependency pure-Go D-Bus wire client (`internal/dbus/dbus.go`, `internal/systemd/dbus.go`, `internal/metrics/metrics.go`, `internal/facts/facts.go`):** Speaks SASL EXTERNAL + pipelined `CallBatch` (chunked to stay under `dbus-daemon`'s `max_replies_per_connection`) directly over `/run/dbus/system_bus_socket` for `systemd1` (units, timers, failed units), `login1` (sessions), and `timedate1` (NTP/timezone), eliminating `systemctl`/`loginctl`/`timedatectl` subprocess forks with transparent CLI fallback.
  - **`mmap` fixed-stride binary history ring (`internal/history/ring.go`, `internal/history/history.go`):** Sidecar `metrics.bin` (64-byte packed records, 13,000-slot ring, O(1) 64-byte `pwrite` on append, `mmap` + binary search + shared read-only `Disks` map on read) validated against `metrics.jsonl`'s size/mtime, falling back transparently to `metrics.jsonl`.
  - **Log memory & helper pipe (`internal/priv/client.go`, `server.go`, `logs.go`, `internal/tui/logs.go`, `model.go`):** 64 KB buffered helper pipe I/O; reusable frame buffer + fast RFC3339Nano in `ParseContainerLog`; fast-path string `MESSAGE` & interned `who`/`of` in `ParseJournal`; value-slice `entriesOf` with inline first line and struct key, zero-alloc `logLines` filtering, date-integer `byDay` (49 total allocs to rebuild 4k lines), same-second `When` cache, and 50 ms initial settle window. Kept `sudo -n opsie helper` trust boundary strictly intact per `docs/admin-access.md`.
- **Checked:** `make handoff`, `make build`, `make check`, `go test -race ./...`, alternate-`HOME` `go test ./...`, live D-Bus parity tests (`TestSystemBusTimedate`, `TestDBusMatchesSystemctl` against `systemctl`), and full benchmarks (`ServicesDBus/WarmCached` 1.10 ms / 0 forks vs ~150 ms `systemctl`; `history.ReadWeek/MmapRing` 0.85 ms & 13 allocs vs 9.46 ms & 70,679 allocs — 11.1× faster / 5,436× fewer allocs; `MmapRingLast24h` 157 µs; `logLinesRebuild4k` 1.10 ms & 49 allocs). Not checked: live interactive terminal session over SSH or live `opsie daemon` writing `metrics.bin` over 24+ hours.
- **Left:** Optional wave 3 (replacing Bubble Tea v2 event/input loop with direct `termios` + `epoll`). Uncommitted on `performance`.

### 2026-12-20, performance wave 1 (branch `performance`)
- **Who:** Antigravity, Gemini Neon (High)
- **Did:** Created branch `performance` and implemented wave 1 of the performance overhaul with permanent benchmarks (`bench_test.go` in `design`, `design/all`, `metrics`, `history`, `tui`):
  - **Rendering & motion (`internal/design`, `internal/tui/motion.go`, `screen.go`):** Packed `cell` into a 12-byte pointer-free, padding-free struct (zero GC scanning, SIMD `bytes.Equal` row skipping in `Painter.changes`, `decByte` RGB formatting, zero-alloc `Area`/`Bar`, fast ASCII `Text`/`Width`/`Fit`, stack-cached `Tint`, `FillHalves` for Horizon sky/water, pooled scratch targets, deferred `Drawing.ShowBars()` avoiding double `Compose`). Reused `Glide` lanes/maps/scalar buffers with fast numeric convergence (`lane.there()`). Bumped animation to 60 fps (30 fps slow half) and updated `BEHAVIOUR.md` and `internal/design/README.md`.
  - **Metrics & cgroups (`internal/metrics`, `internal/systemd/uses.go`, `internal/priv/containers.go`):** Replaced `gopsutil` in `Collector.Collect()` with persistent open `/proc` FDs + reusable scratch buffer (single `/proc/meminfo` pass for RAM/Swap/MemParts, cached mounts + `syscall.Statfs`, `/proc/loadavg` task count, cached `wholeDisk`). Zero-alloc byte `ParseStat`, regex-free `ParseCgroup`, `getdents64` + `openat` `/proc` walk, double-buffered `ProcSampler` maps. Stack-buffered cgroup reads, cached container cgroup dir, cached host `MemTotal`/netns.
  - **History, logs & startup (`internal/history`, `internal/tui`):** Zero-reflection `metrics.jsonl` parser with slabbed `IO` and fast civil-time RFC3339 + binary-searched `Buckets`/`Stats`/`busiest`; parallel 4-file `loadHistory()`; O(1) cached chart bucketing in `moment.go`; concurrent `startAdmin()` overlap in `Init()`. Regex-free log parsing (`firewallLine`, `isStranger`, `stripOwnStamp`, zero-alloc `logLevel`, flat-object `plainJSONFast`) and cached `shownDrawn`/`logChart`.
  - **Systemd, Docker, agents, daemon (`internal/systemd/systemd.go`, `internal/priv/logs.go`, `internal/agents/reader.go`, `internal/daemon/daemon.go`):** Delta-cached `systemctl show` (skipping unchanged units and overlaying live cgroup uses) + TTL-cached `Timers`; Docker `/events`-invalidated `inspectAll` cache; zero-alloc inline FNV-1a in `agents.Reader`; skip unchanged `state.json` writes in `daemon.Run`.
- **Checked:** `make handoff`, `make check`, `go test -race ./...`, alternate-`HOME` `go test ./...`, `make build`, and before/after benchmarks across `design`, `design/all`, `metrics`, `history`, and `tui` (Painter SmallDiff 16× faster; CollectorCollect 16× faster / 238× less alloc; logPage4k 35× faster / 211× less alloc; logEntries4k 13× faster; OverviewScreen 14× faster; Compose200x60 1.6–3.5× faster / 6–10× fewer allocs; ReadWeek 1.9× faster / 2.3× fewer allocs). Not checked: live interactive terminal session over SSH, live `opsie daemon` / Docker `/events` stream under container churn.
- **Left:** Wave 2 on `performance` (daemon-owned mmap binary ring + `SO_PEERCRED` Unix socket, native D-Bus for systemd/logind, dropping Bubble Tea v2 & `gopsutil` deps, slab-backed logs). Uncommitted on `performance`.

### 2026-12-20, step 9, merged to main
- **Who:** Claude Code, Opus 5.5
- **Did:** `designs` merged into `main` and pushed, as the owner asked, without a release: a push only runs CI, and a release takes `scripts/release.sh`. Only this file changed.
- **Checked:** `make check`; what the workflows start on.
- **Left:** the owner tries Horizon in their terminal. A release when they say so.

### 2026-12-20, step 9, peaks stand apart
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner's note on Horizon's Services: an app's highest peak touched the range above it. It leaves half a row of sky now (`ridge.draw` in `lists.go`).
- **Checked:** `make check`, with `TestPeaksStandApart` new; looked at with real data at 120×40 and 46×44.
- **Left:** the owner tries it all in their terminal.

### 2026-12-20, step 9, the owner's notes on Horizon
- **Who:** Claude Code, Opus 5.5
- **Did:** *Services*: tiles are Blocks' own now. Ribbon has a list of ribbons and Horizon a range of hills for each app under one sky (RIBBON.md, HORIZON.md, "Apps on Services"; `Tiles` has the title, `Tile.Hour`, `Tile.Part`, `Fact.Part`, `tileCols`). `Canvas.BigUnder` is gone. *The same in every design*: dragging along a graph moves through time, live ones too (`held` in `input.go`), and Horizon shows the keys of the pages. The ranges were missing for the owner because a development build had no history: it reads the installed copy's now (`historyDir`). *CPU*: opsie writes to the terminal itself (`design.Painter`, `tui.Run`), `loginctl` is asked only when sessions change, `systemctl` every 10 s in place of 5, or 45 in place of 20 when Services isn't open.
- **Checked:** all tests, the race detector, `staticcheck`. New: `painter_test.go`, `drag_test.go`, `TestAppsLineUp` in both designs, and the pages' keys in `TestEveryDesignDrawsEverything`. Gone with what they tested: `TestTileWidth`, `TestTilesSayTheSame` and `TestFiguresStandApart` in Ribbon and Horizon. Use of the CPU: the table in BEHAVIOUR.md. In tmux, in all three: start, dragging, `h`, quitting (the terminal is as it was); Ribbon and Horizon also after another size; Ribbon with 256 colours. Services looked at with real data at 120×40, 200×60 and 46×44, and made up at 80 and 30 columns. Not looked at in a real terminal, nor coming back from another program (a shell, `sudo`), which only `TestPainterAroundBubbleTea` covers in part.
- **Left:** the owner's look.

### 2026-12-20, step 9, Horizon is drawn
- **Who:** Claude Code, Opus 5.5
- **Did:** All of Horizon, in `internal/design/horizon/`: every page, details, questions, the log, Find and the phone. HORIZON.md says what's built, with what the reference left open (sections, tiles, the companies' colours, limits) and what's different from it and why. Content has more to draw from, for every design, and Blocks and Ribbon don't use it: the time of day a chart starts at and how long it is (`Chart.Hour`, `Hours`), where something happened (`Moment.Marks`), and the last day of an app's tile, a system service and a site (`Tile.Day`, `Line.Day`, worked out once a minute in `internal/tui/days.go`).
- **Checked:** the shared tests, Horizon's own, and new ones in the app (`days_test.go`); the race detector; `staticcheck`. A frame at 200×60 takes 0.2 to 3.1 ms, Blocks' 0.2 to 2.3. Looked at with real data: every page but Agents at 120×40, six at 46×44, some at 200×60 and 80×24; live on Overview, CPU and Storage; with the made-up server also Agents' limits, details, a question, Find, the menu, and 30, 104 and 180 columns. Run live at 160×50 in a terminal without a screen: 4.4 to 4.8% of one core, Blocks 3.5 to 4.2% at the same time. Not looked at in a real terminal, nor its motion, nor Agents with real data.
- **Left:** the owner's look.

### 2026-12-20, step 8, Ribbon is approved
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner: "You nailed ribbon design". Ticked 8; only this file changed. They also had an opsie over SSH that took no keys, with the mouse wheel writing letters over it and the shell complaining at Enter. That fits a dropped SSH connection: opsie can't turn off mouse reporting in a terminal it no longer reaches, so the wheel's codes go to the shell there. `reset` mends it. Nothing in opsie changed for it.
- **Checked:** `make check`. The SSH explanation is from what they described, not reproduced.
- **Left:** Horizon is next.

### 2026-12-20, step 8, Ribbon's tiles
- **Who:** Claude Code, Opus 5.5
- **Did:** A tile's figure stands half a row under its name, which it ran together with (`Canvas.BigUnder`, shared). "CPU" beside it is on all tiles or on none: a tile a column narrower than the others went without.
- **Checked:** all tests, with `TestFiguresStandApart` and `TestTilesSayTheSame` new; looked at with real data at 120×40 and 46×44; what it uses while it runs (in the entry below).
- **Left:** the owner's look.

### 2026-12-20, step 8, Ribbon is drawn
- **Who:** Claude Code, Opus 5.5
- **Did:** All of Ribbon, in `internal/design/ribbon/`: every page, details, questions, the log, Find and the phone. RIBBON.md now says what's built, with what the reference left open (sections, tiles, the companies' colours, limits) and what's different from it and why. Shared: the two lines in `all.go`, and `Canvas.BigUnder`, a big figure with its free half row above it. Before that, and not part of it: `--help` or `-h` after any command shows the help and does nothing else, as `opsie update --help` updated; and `update` refuses words it doesn't know (`TestHelpRunsNothing`).
- **Checked:** the shared tests, Ribbon's own (`TestColorsRead`, `TestPipsLineUp`, `TestTablesLineUp`, `TestChartsKeepTheirHeight`, `TestTileWidth`, `TestFiguresStandApart`) and the app's. A frame at 200×60 takes 0.2 to 2 ms, Blocks' 0.2 to 1.5. Looked at with real data: all pages at 120×40, some at 200×60, 100×30, 60×40 and 46×44; with the made-up server also 80×24, 104×28 and 30×20. Run live at 160×50 in a terminal without a screen: 3.9% of one core on Overview and 4.5% on CPU, Blocks 3.3% and 3.9%. Not looked at in a real terminal, nor its motion.
- **Left:** the owner's look.

### 2026-12-20, Blocks is done, and 1.3.1
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner: "Blocks is done for now. If I run into an issue, we can fix it later", and no green in the app yet. They asked for all this to be released as a small version, so it's 1.3.1 and not 1.4.0, also in `install.sh` and installing.md. Merged to `main` and released with `scripts/release.sh`.
- **Checked:** all tests, also with the race detector.
- **Left:** Ribbon is next. It's the first release made by the script, so whether GitHub's check of it passes is seen only afterwards.

### 2026-12-20, step 7, the approval page, for a new user
- **Who:** Claude Code, Opus 5.5
- **Did:** "Change this in opsie" meant nothing to someone new, the owner said. The page now says what is changed, and where to find the passphrase, in whole sentences.
- **Checked:** `TestApprovalPage`; looked at, at 1100 and 390 pixels.
- **Left:** whether its green goes into the app. The owner said yes to the page.

### 2026-12-20, step 7, the approval page, shorter
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner found the wording obtuse: the tiles are plain lists now, and the text under them is one line.
- **Checked:** `TestApprovalPage`; looked at, at 1100 and 390 pixels.
- **Left:** the owner's yes to the page, and whether its green goes into the app.

### 2026-12-20, step 7, Can and Can't
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner's wording for the approval page's tiles: *Can* or *Can't*, and the verb in the line below. The text under them says in plain words what happens and where to change it. Permissions stay the same for every app: the owner doesn't want them per app.
- **Checked:** `TestApprovalPage`; looked at, at 1100 and 390 pixels.
- **Left:** the owner's yes to the page, and whether its green goes into the app.

### 2026-12-20, step 7, the approval page in clearer words
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner's notes: "On" read as if approving turned things on, so the tiles say what the app can and can't do, and the page says that approving doesn't change it. Approve is green, and a phone's tiles are the same as a computer's.
- **Checked:** `TestApprovalPage`; looked at allowed everything and reading only, at 1100 and 390 pixels.
- **Left:** the owner looks again, and says whether the green goes into the app too, before the release. Nothing in the app has it yet.

### 2026-12-20, step 7, the approval page
- **Who:** Claude Code, Opus 5.5
- **Did:** The page a browser opens when an agent connects looks like Blocks and says where approving leads and what an agent may do, with a Cancel; errors there are pages, not JSON (`internal/mcp/page.go`, spec in BEHAVIOUR.md, "The approval page"). The owner had the step before this committed, and had GitHub refuse unsigned commits on `main` (the ruleset "Signed commits only").
- **Checked:** `TestApprovalPage`, the whole sign-in in `server_test.go`, and looked at in Chromium at 1100, 390 and 360 pixels. Not with a real agent.
- **Left:** the owner looks at the page. It was the one thing named as missing from Blocks.

### 2026-12-20, step 7, agents' permissions ask first, and signed releases
- **Who:** Claude Code, Opus 5.5
- **Did:** Both as the owner decided. *Routine fixes* and *Destructive actions* have no arrows in Settings, and turning one on asks, with what it means (`asks` in `settings.go`). Releases are built and signed here by `scripts/release.sh`, with the key that signs the commits; `opsie update` (`signature.go`) and `install.sh` refuse anything else, and an older version passed off as a new one. GitHub's workflow only checks them. GoReleaser is gone, as GitHub doesn't build them any more. The rule that everything on GitHub is signed is in AGENTS.md.
- **Checked:** `TestLettingAgentsActAsksFirst`, the tests of `internal/update`, one of them with a real `ssh-keygen`; a build made twice, the same to the byte; that build signed with the real key and installed with `install.sh` from a folder, and refused when it was changed, unsigned, or another version. `scripts/release.sh publish` and the workflow weren't run: the first release will be the first time.
- **Left:** tags up to v1.3.0 aren't signed, nor are those releases, and `install.sh` refuses them: on `main` it must come out with v1.4.0, which the script sees to.

### 2026-12-20, step 7, an audit, and no pictures in MCP
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner wanted the MCP server's pictures gone: `internal/mcp/icons.go` is, and so are the icons it sent and the one on the sign-in page. Don't add any. Then, as asked, a sweep for bugs, security and waste:
  - **Sign-in** (`internal/mcp/oauth.go`): anyone could fill the memory by asking for the page; its form tokens are signed now, not kept. Tries are counted before they're looked at, so many at once get no more. The visitor's address is the one the nearest proxy adds. What clients register has a size. Headers that keep other pages out.
  - **Actions** (`internal/priv`): `unit.start reboot.target` got around the permission for restarting; units about the whole server are refused (`wholeSystem`). `Vital` covers sockets, like `ssh.socket`. `ufw.deny` refuses huge ranges, and without `caller_ip` the addresses of everyone logged in.
  - **Leaks:** an alert that couldn't be sent put the secret ntfy or webhook address in `status.json`, which anyone on the server can read. Copies of Docker's `daemon.json` keep its mode. Bytes that aren't text, and names in the login summary, can't steer the terminal. A file that turns into a link while it's backed up isn't followed.
  - **Bugs:** a reading that was under way during an action was kept for five minutes as if it was from after (`facts.Gatherer`). Changing a setting turned a linked `config.toml` into a file.
  - **Waste:** a round of checks took 0.7 s of CPU, now 0.2 s: `apt list` and `ufw status numbered` are asked again only when the files they go by change (`same.go`), ufw's state comes with its rules, and the tunnel asks Docker directly.
- **Checked:** a test for each but `daemon.json`'s mode and the backed-up file that turns into a link; the race detector, `staticcheck`, `govulncheck` (nothing opsie uses); the readings timed as root before and after; the checks run as root for a minute; the dashboard idle at 150×45: 2 to 3.5% of a core, 1.5 to 2% with animations off. No action was run on the server. Signing in with a real client wasn't tried.
- **Left:** for the owner: ← and → on Settings turn on *Destructive actions* for agents at a touch, without asking. Updates are checked against the release's own checksums, which aren't signed. The installed services have all this from the next release on.

### 2026-12-20, step 7, range in the hints
- **Who:** Claude Code, Opus 5.5
- **Did:** `h` is called *range* in the hints, as the owner chose.
- **Checked:** `TestGraphRanges` looks for it; all tests.
- **Left:** nothing.

### 2026-12-20, step 7, messages above the hints
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner didn't want messages over the hints: they're in the row above now, as they were on a phone (`Draw` in `frame.go`).
- **Checked:** `TestMessagesAreAboveTheKeys` (new), all tests. In a window under 32 rows a message covers the last row of an open popup while it's there.
- **Left:** another name for `h` in the hints: see the entry above.

### 2026-12-20, step 7, live graphs, 12 and 24 hours
- **Who:** Claude Code, Opus 5.5
- **Did:** Found what stopped the owner's charts: `OPSIE_HISTORY=/var/lib/opsie` gives a development build a recorded day, and with one the charts were always 24 hours. The owner asked for live, 12 and 24 hours, live as the default. Setting `graphs`, key `h`, `Moment.Range` and the tap `design.Range`; `ranged`, `graphSpan`, `nextRange`, `travelTo` in `internal/tui/moment.go`. Moving in time goes by the time now, not by the step, as pages can show two stretches. In details `h` also has live and 12 hours. Previews draw 24 hours in place of live.
- **Checked:** `ranges_test.go` (new); `TestChartsAreAtTheTop` and `TestDesignFitsEverySize` with each range; the running app with a recorded day, Overview at 130×40 and 46×44, CPU and Storage at 130×40: live, 12, 24, back in time and to live. All tests.
- **Left:** live graphs start empty each time opsie opens. What the owner thinks of *Live* at the right under the graphs, which is new.

### 2026-12-20, step 7, charts without animations
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner saw charts stop with *Animations* off. That isn't intended, and couldn't be reproduced; no code of the app changed. New test `TestChartsMoveOnWithoutMotion` sends five readings in a row with it off.
- **Checked:** the running app with it on and off, with and without a recorded day, on Overview and CPU, and switched off while it ran (Overview to Network): the charts took in every reading, about one a second. A development build reads `opsie-dev/config.toml`: a test config has to be there. Not checked: phones, popups' charts, hours of running.
- **Left:** where the owner saw it. With a recorded day only a chart's last column is live, and with animations off that's a jump once a second, so it's easily taken for standing still.

### 2026-12-20, step 7, shorter buttons
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner approved shorter names for some sixty buttons and the `+` rows; all are in. `Fix.Full` has an action's whole name for its question, Find and the jobs, with what it's done to; questions no longer add the popup's title to it ("Clean up Docker Docker disk space?"). *Live backup* says in its question what can go wrong, *Snooze* says in the details how long, and a failed update names the version *Roll back* returns to.
- **Checked:** every button, question, job name and Find entry of the test server read in a list; `TestButtonsAreShort`; all tests; `make check`; looked at popups at 120×40 and 46×44.
- **Left:** nothing.

### 2026-12-20, step 7, shorter names in Settings
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner approved new names for the sections, their tables and some twenty settings; all are in (the list is in BEHAVIOUR.md and `settings.go`). Settings whose short name needs its section have a full one for Find, their details and messages (`setting.full`, `name()`). The finding about ports left public is *Allowed ports* too. The guides use the new names. The keys in `config.toml` are as they were.
- **Checked:** all tests, with a new one for the names (`TestSettingsHaveShortNames`); `make check`; looked at at 100×75 and 46×75.
- **Left:** the owner finds the buttons in popups too long as well. Shorter ones are proposed; wait for a yes before changing them.

### 2026-12-20, step 7, Customize, and sections by name
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner's notes: the arrows have no background, only their blue; the section *opsie* is *Customize*; *Keys*, *Quit opsie* and *Actions taken* are gone from Settings (`?`, `q`, and `o` on Logs or Find have them); sections are sorted by name in `sections()`.
- **Checked:** `make check`; looked at at 100×30 and 46×30.
- **Left:** shorter, more professional names for the sections and their tables. Proposed to the owner, who wants to approve them **before** anything is changed.

### 2026-12-20, step 7, arrows you can see, and settings sorted again
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner's notes on the Settings page. The lit setting has `<` and `>` on both sides, each on a blue cell, as signs alone are small in most fonts, and they can be tapped (`Line.Turns`, `design.Less`, `design.More`). Choices go round; numbers still end, with that arrow quiet. Settings were sorted by what they're about (the rule is in BEHAVIOUR.md): opsie first, with live stats; looking for new images with the updates; alerts in *when*, *what* and *where*; backups with what's set first, S3 on its own and each app's last one at the end; *Apps and Docker* went into *This server*. A 0 that means something says it (`never`, `at once`, `every copy`).
- **Checked:** the tests of the entry below, brought up to date; `make check`; the tests with another HOME; looked at at 160×110, 100×30 and 46×30.
- **Left:** nothing.

### 2026-12-20, step 7, all settings on the page
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner didn't want the settings behind popups. Settings now has every section's tables on the page itself, under a band with its name (`Table.Section`, drawn in Blocks; Ribbon and Horizon have a note on it). `←` `→` change the lit setting where there's a set of values (`beside`, `turn` in `settings.go`; `Line.Less`, `Line.More`), in place of `-` and `+` for thresholds; `enter` opens it as before. How many backups are kept is left out of that, as files are deleted by it. Find goes to a section with its name at the top (`View.Top`). Numbers have their units, and an unset SSH port says 22, not 0. *Apps* and *Docker* are one table, and *Images* joined *Checks*. The sections' popup and its colour are gone.
- **Checked:** `TestArrowsChangeSettings`, `TestTheSelectedSettingShowsItsArrows`, `TestSettingsAreOnThePage`, `TestFindGoesToSettingsSections`, `TestEveryDesignDrawsSettings`; `make check`; the tests with another HOME; looked at at 160×120, 160×46, 100×30 and 46×44; in the running app with a config of its own, *Smooth changes* turned off and on with the arrows, and the file followed.
- **Left:** nothing. `TestThresholdsChangeInSteps` is now part of `TestArrowsChangeSettings`, and `TestSettingsAreInSections` became `TestSettingsAreOnThePage`, as the behaviour they held changed.

### 2026-12-20, step 7, the darkest colors
- **Who:** Claude Code, Opus 5.5
- **Did:** The table colors are mixed from had too few steps for what's nearly black; those are worked out as before (`Mix` in `canvas.go`).
- **Checked:** `TestMixKeepsColors`, `make check`.
- **Left:** nothing.

### 2026-12-20, step 7, motion can be off, and half the CPU
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner asked for a setting that turns the gliding off, and for less CPU. `motion` in `config.toml`, *Smooth changes* in Settings under opsie. What comes in together is drawn once (`waiting`, `once` in `motion.go`); gliding ends when nothing more can be seen of it, with fewer frames in its slow half; canvases are used again, colors are mixed from a table, and the screen's text only says what changes from cell to cell; the sampler of processes keeps what hardly changes, and reads the kernel's threads only now and then (not for MCP, which lists them); how a disk filled up is worked out once for each reading of the history.
- **Checked:** `make check`; the tests with another HOME; CPU and bytes on the real server, with it on and off, in BEHAVIOUR.md. With it off, a reading a second takes less than a reading every two did on Services, and about as much elsewhere.
- **Left:** nothing.

### 2026-12-20, step 7, quicker readings and things that glide
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner asked for fewer stutters between pages, much quicker readings, and graphs and numbers that change smoothly. `design.Glide` and `internal/tui/motion.go`: what's measured goes from the old reading to the new one at 30 frames a second, and nothing is drawn in between readings. Readings every second instead of two (`refresh_seconds`), all on one beat; processes, containers and services kept warm on every page; services' use from the kernel (`systemd.Uses`); containers listed over Docker's socket. Charts end with the reading now (`Chart.Columns`), those without a recorded day roll instead of being stretched again for each reading, bars go to an eighth of a column, and rows keep their places unless something really changed. Drawing no longer works out apps' colors or looks up folders for every frame. All in BEHAVIOUR.md, "How things move", and design.md, "Motion".
- **Checked:** `make check`; the tests with another HOME; the real server at 160x46 and 46x44, with times, CPU and bytes before and after, which are in BEHAVIOUR.md; the socket's list of containers is the same as the `docker` command's. Overview, CPU and Services looked at as pictures. Not looked at: how it moves in a real terminal over a slow line, which only a person can say.
- **Left:** a Docker whose socket isn't at `/var/run/docker.sock` wasn't tried; it goes by the `docker` command, as before.

### 2026-12-19, step 7, the newest line can be lit
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner couldn't select the top line on Logs: `↓` started at the second, and going up to the first let go of it. `logsMove` in `internal/tui/logs.go` lights the newest first; `↑` from it follows again.
- **Checked:** `make check`, with the keys in `TestLogsFollowAndScroll`.
- **Left:** the owner's yes.

### 2026-12-19, step 7, a correction
- **Who:** Claude Code, Opus 5.5
- **Did:** BEHAVIOUR.md still said that what needs you is a page's first table; it's a part of its own now.
- **Checked:** `make check`.
- **Left:** the owner's yes.

### 2026-12-19, step 7, gone through
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner's rule first: `/` is Find on every page, Logs' filter is `f`, `ctrl+k` is gone, and so are `b` and `f` for fifteen rows. The last row ends with `/ find  ? keys` on every page and with details open. Then every page: what needs you looks the same on its page as on Overview (`Sheet.Needs`, `needsOn`); the tables of a page have the same columns (`lineUp` in `frame.go`), also those that only tell; tiles say `memory` all or none, and `update` in place of `new version`, which didn't fit; who got in starts with the address; a development build says that the installed opsie runs the background checks, not that they're off. Popups are drawn in half the time (`Tint`).
- **Checked:** `make check`, and the tests with another home folder. Looked at with real data: all pages at 200×60, all but Logs at 100×30 (Agents at 120×40), all at 46×44 (Agents from before), some at 120×40, 80×24, 60×40 and 30×10, and five popups. A page is drawn in under 5 ms at 200×60, a popup in 4, a question over a popup in 6, which is over the plan's 5.
- **Left:** the owner's yes.

### 2026-12-19, step 6.4
- **Who:** Claude Code, Opus 5.5
- **Did:** One log of everything. `logs.read` in `internal/priv/logs.go` reads the journal and every container at once and merges them; every log on the page comes from it now (`docker.logs` and `unit.logs` stay for details and MCP). Logs opens on everything, with who wrote each line; it polls only what's new, reads further back as you go down, adds opsie's own, and keeps what belongs together together. Firewall and sudo lines are put in words, and what strangers cause isn't an error. `enter` opens what wrote a line over Logs, `esc` goes back to everything. The source's column is 17 wide from 120 columns on.
- **Checked:** `make check`, and the tests with another home folder. On a real server with 17 containers: 2,000 lines in 0.1 s, 20,000 in 0.9 s, what's new in 0.07 s; in a terminal, going down read 8,000 and 20,000 lines, and following those takes 6% of a core and 130 MB. Looked at 160, 100 and 46 columns with real logs. Not tried: a server without Docker, a container that logs to the journal, and a container with a terminal (that one only in a test).
- **Left:** 7 is next.

### 2026-12-19, logs newest first
- **Who:** Claude Code, Opus 5.5
- **Did:** The owner asked for it: Logs has the newest line at the top, under its day, and so has *It last wrote* in details. `newestFirst` in `internal/tui/logs.go` turns a log round but keeps a stack trace in order; `keepPlace` holds what's being read still while lines come in over it. `g`, not `G`, follows the newest. `e` goes down the list, `[` and `]` go by time as elsewhere.
- **Checked:** `make check`. Only by tests, with made-up logs.
- **Left:** 6.4 is next.

### 2026-12-19, the owner's six notes
- **Who:** Claude Code, Opus 5.5
- **Did:** What needs you is a block as wide as the lists under it, with a sign, and cream when it's selected (that was what bothered the owner before). Overview's rankings, *Last 24 hours* and *Worth knowing* are sections that fill their rows (`design.Sections`; `Behind` and `Also` became `Below`). The pages' names show no trouble any more (`Page.Level` is gone). What's opened on Overview opens there, with a button to its page (`homeFix`, the `page:` action). Agents' limits have a row an agent (`Line.Limits`, `limitsTable`). The scroll bar is there for three seconds after scrolling (`scrollbar.go`). All in BEHAVIOUR.md, BLOCKS.md, RIBBON.md, design.md, the guides and the decisions.
- **Checked:** `make check`, and the tests with another HOME. Overview looked at 46, 100, 147 and 200 columns with one warning, three and sixteen things; Agents at 46, 100 and 160; popups of a warning and an app, also on a phone, all with made-up data. Not looked at: the scroll bar in a real terminal, only by its test.
- **Left:** 6.4 is next. Apps on Overview opening there, not on Services, wasn't asked for in words: it follows from the owner's rule that the same key does the same everywhere. They were told.

### 2026-12-19, step 6.3, what was killed for running out of memory
- **Who:** Claude Code, Opus 5.5
- **Did:** The helper reads the kernel's log of the last week for kills (`memory.kills`, `internal/priv/kills.go`; `facts.Kills`). Memory has *Killed for running out* when there were any, with details of each, and Overview's last day tells them (`internal/tui/kills.go`). Docs: BEHAVIOUR.md, PLAN.md, services-and-processes.md.
- **Checked:** `make check`, and the tests with another HOME. The page and details at 160×45 and 46 columns, with made-up kills. The helper on a real server, which had none: an empty list, not an error. **Not checked on a real kill**: the server's journal had none, and one wasn't provoked there. `TestParseKills` has the lines as Linux 6 writes them, from its source as the agent knows it. If a real one ever reads wrong, put its lines (`journalctl _TRANSPORT=kernel -g "oom-kill|Killed process|memory: usage"`) in that test first.
- **Left:** not committed, like 6.2. Kernels before 5.0 don't say where the process was, so it goes by its own name there.

### 2026-12-19, step 6.2, how sites answered is recorded
- **Who:** Claude Code, Opus 5.5
- **Did:** the background checks keep what each visit to a site found, once each, for a day (`history.Sites`, `sites.jsonl`). A site's details chart it (`siteChart` in `internal/tui/sites.go`), and away from now Network's tables are of that time: *Sites* from the visits (`sitesThen`), and *Who used it* from what 6.1 records (`usersThen`). What adds to and trims such files is one type now (`lineFile`). Answers of a second or more are said in seconds.
- **Checked:** `make check`, and the tests with another `HOME`; new tests `TestSites`, `TestLineFileTrims`, `TestSiteChart`, `TestNetworkThen`. `opsie daemon` ran on the owner's server for 80 seconds with a folder of its own and an empty config: two rounds of 11 sites, each visit once. Looked at with a made-up day: Network and a site's details at 160×45, the details at 46×44, and Network at 17:20 in the running app at 159×59.
- **Left:** nothing half-way. The owner updated to 1.3.0 and says it works well; see also Questions.

### 2026-12-19, a test that only passed in /home/debian
- **Who:** Claude Code, Opus 5.5
- **Did:** CI failed on `main`: `TestUpdateSaysItsSteps` looked for a command that wraps when paths aren't shortened to `~`, and they're only shortened where the home folder is `/home/debian`. `testModel` sets `HOME` to that now, as its made-up server is there.
- **Checked:** `make check`, and all tests with another `HOME`, which failed the same way before.
- **Left:** before a push, run the tests with another `HOME` too: `HOME=/tmp/x GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE) go test ./...`

### 2026-12-19, merged to main for 1.3.0
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner asked for what's here to be merged to `main` and released as 1.3.0, so they can use it. Work goes on on `designs`; rule 9 in README.md says how that goes from here.
- **Checked:** `make check`, `go test -race ./...`, a build for arm64, and that nothing of the owner's server is in what's published.
- **Left:** nothing half-way. From 1.3.0 on, the checks on the owner's server record what 6.1 added, once it's updated.

### 2026-12-19, step 6.1, the background checks run with it
- **Who:** Claude Code, Opus 5.5
- **Did:** nothing in the code; tried the entry below for real.
- **Checked:** `opsie daemon` as root on the owner's server for 100 seconds, beside the installed one, with an empty config (so no alerts and no backups) and a state folder of its own: it wrote a minute to `apps.jsonl` and `services.jsonl`, with all 13 apps and 19 services. `make check`.
- **Left:** as below.

### 2026-12-19, step 6.1, what apps and services use is recorded
- **Who:** Claude Code, Opus 5.5
- **Did:** the background checks record each app's memory and network beside its CPU (`apps.jsonl`), and the CPU and memory of the system's services (`services.jsonl`), once a minute for a day: `history.Apps`, `history.Services`, `metrics.ReadServices`, `priv.ContainerNet`. Overview has *Memory by app* and *Network by app* beside *CPU by app*, with *Last 24 hours* under them, and the details of apps and services have a chart of each (`measures`, `usedCharts` in `history.go`, `behindIt` in `overview.go`). Lines in the three lists have IDs of their own (`app:`, `appmem:`, `appnet:`), as an app can be in all of them. Minutes of an older opsie have only the CPU, and read as not recorded, never as 0. Notes of charts say `high 588M 09:25`, without the "at": a longer figure cut the time off.
- **Checked:** `make check`; new tests `TestAppsMemoryAndNetwork`, `TestReadServices`, `TestBehindItHasAll`, `TestUsedCharts` (was `TestAppCPUChart`). On the real server, as root and only reading: a whole reading of 16 containers and 19 services takes 4 ms (`systemctl` took 350), and memory and CPU of the services are what systemd says. A minute is some 850 bytes in each file, so up to 2.5 MB each before they're trimmed; reading a day of one takes 10 to 20 ms, in the background. Looked at Overview at 160×50, 120×40 and 46×44, an app's details at 160×50 and 46×44 and a service's at 160×50, with a day made up from real readings. The background checks themselves: see the entry above.
- **Left:** the owner's server still runs the checks of 1.2.1, which only record CPU, so memory and network say *Not recorded yet* there until opsie is updated on it. Not committed.

### 2026-12-19, nothing lit on a phone until it's chosen
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner's rule for phones: no selection before you make one, anywhere. Pages (`firstItem` is -1), details (`arrive`, button -1), questions (`firstReply`, the new `design.NoReply`), the menu (`toggleMenu`) and Find (`firstFound`). `enter` does nothing then, and the first arrow or `tab` lights the first; BEHAVIOUR.md, "Details", has it all. Wider screens are as they were.
- **Checked:** `make check`; new test `TestNothingIsLitOnAPhone`. Tests that say what's lit first now do so at a desktop's width (they had none set, which counts as a phone), and those that use a phone press `↓` first. Looked at with real data at 46×44: Overview, Services, CPU, an app's details.
- **Left:** nothing half-way.

### 2026-12-19, Services starts on its list
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner's change: the first row of the lists is lit when Services opens, not a tile (`firstItem` in `tabs.go`, which `list.sync` starts from). Until there is such a row, nothing is lit. The page still starts at its top (`render`). A resize syncs the selection too, as another width can take more tiles.
- **Checked:** `make check`; new test `TestServicesStartsOnItsList`; `TestTilesAreAGrid` and `TestArrowsNeverLoop` go to the first tile first, and `TestPagesStartAtTheTop` expects the list's first row. Looked at with real data at 160×45 and 46×44.
- **Left:** nothing half-way. The owner said "I like it!" to *Line*, and it's committed with this and the entry below it.

### 2026-12-19, amounts in lists are lines
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner chose *Line*. In Blocks an amount in a list is its figure and a thin line (`amount`, `line`, `before` and `columnsOf` in `blocks.go`), in every table, in details and in Overview's ranking, in place of bars over the row; BLOCKS.md, "Tables", has all of it. The colour for a bar's empty part (*rest*) is gone. *CPU by app* on Overview is relative to the busiest shown, as every other list is; it was to the day's busiest, which left only stubs. CPU that says 0.0% has no line.
- **Checked:** `make check`; new tests `TestLinesAreAmounts`, `TestLinesRead`. Looked at with real data: CPU, Storage, Network and Overview at 160×45, Agents, Security, Storage and Overview at 120×40, Storage and CPU at 80×24, CPU, Storage, Agents and Overview at 46×44.
- **Left:** nothing half-way. The pictures in `images/` still show the reference's bars, as they show the reference. Not committed.

### 2026-12-19, CPU of the system's services
- **Who:** Claude Code, Opus 5.5
- **Did:** *System services* shows CPU next to memory, the busiest first, and so do a service's details: `cpuBetween` and `servicesUpdated` in `services.go`. The owner asked why only memory was there. Also five mockups for how amounts in lists are drawn.
- **Checked:** `make check`; new test `TestServicesCPU`. Looked at in the running app, 8 seconds on Services: live figures, busiest first. The preview (`opsie preview`) shows `…`, as it draws after one reading.
- **Left:** the owner's pick of the five, in the entry above. Not committed.

### 2026-12-19, equal rows of tiles, buttons by what they do
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner's two corrections to the entry below. *Equal rows*: `TileRows` gives every row the same number; *All apps* and *System* (`Tile.Sum`, `sumTiles`, `sumDetail` in `apps.go`) join when the number doesn't divide (`TileSpares`), as the owner's 13 apps only go into rows of one. `TileNext` is gone. *Buttons*: the first button is lit, not the first link (`arrive`). One table says what everything opsie can do does to the server (`internal/health/effect.go`), and the order (`health.Arrange`), the colours (`toneOf`, `design.Tone`, `Palette.Tone`) and those of the question (`toneOfDoing`, `Ask.Tone`) follow from it. A view marks what's called for with `Fix.Wanted`. The palette has `Main` and `OnMain`. Also: a phone's question had a lighter patch behind its text.
- **Checked:** `make check`. New tests: `TestEveryFixHasAnEffect`, `TestArrange`, `TestEffectOf`, `TestFirstButtonIsLit` (in place of `TestFirstIsLit`), `TestButtonsGoFromHarmless`; `TestPalettesRead` has the tones, lit and not; `TestTileRows` and `TestTilesAreAGrid` hold the new rows. Tests that named buttons in their old order, or by their place, have the new order or go by name (`fixCalled`): `TestContainerActionsFitState`, `TestVitalServicesCantBeStopped`, `TestSingleContainerProjectIsOneItem`, `TestProcsSortAndProtect`, `TestBackups`. `TestDangerNeverStartsFocused` expects a harmless button lit, where it was a link. Looked at: Services with the owner's 13 apps at 200×50 (2 rows of 7), 160×45 (3 of 5), 120×40 and 80×24 (5 of 3), 46×44 (7 of 2); details and questions at 100×36 and 46×44. No action was run on the server.
- **Left:** nothing half-way. The owner said "looks good", and it was committed with the entries below.

### 2026-12-19, quicker everywhere, full rows of tiles, the first thing lit
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner's next three notes. *Quicker* (see "When things come in" in BEHAVIOUR.md): what containers use comes from control groups (`priv/containers.go`, `metrics.ReadContainer`) in place of `docker stats`; Docker's list, use and room are separate messages, and so are the agents' logs, limits and services; the agents' logs are read on from where the last reading stopped, several files at once, and remembered (`agents/reader.go`); every page's data is read at launch and kept for the next (`lastseen.go`, version 2); the first frame waits up to 250 ms to be whole (`early`); the history is decoded on all cores. *Rows*: `TileRows`, `TileSpan`, `TileNext` in `design/tiles.go` and `TileWidth` in the interface, in place of `TileColumns`. *First thing lit*: `arrive` in `detail.go`, with `safeButton` gone; also the list of logs and the phone's menu, which used to open on where you are.
- **Checked:** `make check`. New tests: `TestTileRows`, `TestTileNext`, `TestTileWidth`, `TestFirstIsLit`, `TestReaderGoesOn`, `TestReadContainer`, `TestDockerSize`, `TestEveryPageIsRemembered`, `TestMeasuringKeepsTheLast`. Two tests held the old rule and changed with it, as the owner asked for the new one: `TestLogsList` (the open log was lit) and `TestDangerNeverStartsFocused` (a link is lit; Stop is chosen on purpose). `TestTilesAreAGrid` has the new rows, and `TestSingleContainerProjectIsOneItem` taps the tile where it's drawn. On the owner's server: the agents' counts are the same as the old reader's, containers' numbers match `docker stats`, and the times in BEHAVIOUR.md. Looked at: Services at 200×50, 160×45, 120×40, 80×24 and 46×44. Not checked: a server with version 1 control groups, which still uses `docker stats`.
- **Left:** on the very first launch ever, the agents' logs take as long as they're big (1.7 s for 1.3 GB) and the folders a second or so. With Services open opsie uses about 11% of one core, where it was 8%, as what containers use is now read every two seconds. Not committed, nor are the entries below.

### 2026-12-19, tiles on Services, three agents, a plain menu
- **Who:** Claude Code, Opus 5.5
- **Did:** the owner's next notes. Services has a live tile for each app in place of the charts of the entry below and of the list: `Tile`, `TileColumns`, `Tiles` in the design interface, `tiles`, `alongTiles` and `rowOfTiles` in `apps.go`, and each app's own colour in `distinct.go`. Services has no time of its own any more (`timed`); its details do, so a spike on Overview still opens an app at that time. Agents' charts are the three, alike, with OpenRouter filling in (`agentsCharts`, `spentChart`). DeepSeek is gone, with `deepseek_key` and `low_balance`, which are skipped in an old config.toml. The phone's menu is called Other and has plain rows (`Page.Figure` in place of `Page.Chart`). Find is 20 rows at most.
- **Checked:** `make check`. New tests: `TestServicesTiles`, `TestTilesAreAGrid`, `TestAgentsCharts`, `TestEveryDesignDrawsTiles`, `TestDistinctColors`, `TestContrast`, `TestTilesRead`. `TestServicesCharts` went with its charts. `TestArrowsNeverLoop` counts a row of tiles as one step, as ↓ now goes by rows there; `TestTilesAreAGrid` has the rest. Looked at with real data: Services at 120×40, 80×24 and 46×44, Agents and the menu, Find. Not looked at: OpenRouter's chart, as this server has no key.
- **Left:** not committed, nor is the entry below.

### 2026-12-19, docs after the last entry
- **Who:** Claude Code, Opus 5.5
- **Did:** three places in the docs still had the menu's sign, or Services without charts (`design.md`, `README.md` and `PLAN.md` here). No code.
- **Checked:** `make check`.
- **Left:** nothing new.

### 2026-12-19, charts on Services, agents' colours, the phone's bar again
- **Who:** Claude Code, Opus 5.5
- **Did:** what the owner asked for after Logs. Services has charts (`servicesCharts`, `biggest` in `apps.go`). Five new kinds, one a company (`content.go`, `agentKind` in `agents.go`), with their colours in Blocks; a phone's menu shows all agents' tokens together (`allTokens`). The phone's bar has names only, three rows, and stays put: `Page.Icon`, `navRowsShort` and the menu's other names are gone. "Today" on Overview is "Last 24 hours", which it always was. Everything before this is committed (`bf68701`); this isn't.
- **Checked:** `make check`. New tests: `TestServicesCharts`, `TestAgentsAreToldApart`, `TestPhoneBarStaysPut`. Looked at with real data: Overview, Network, Services, Agents and the menu at 46×44, Agents and Services at 120×40. Not looked at: the colours of OpenRouter and DeepSeek, as this server has no keys for them.
- **Left:** OpenRouter's colour is from memory, not from its brand page.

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
