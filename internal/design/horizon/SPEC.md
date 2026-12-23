# Horizon

**The server's day is a landscape.** The sky is the hour it was. The far range is memory, the hills in front are what the processor did, the shore is the drive, and the water below hangs with the network's traffic. Everywhere else the same idea goes on in small: in a list, each line is that thing's own day, seen from far away.

The picture is at the top of a page and only there. Under it opsie is calm, plain text, for work.

Pictures: `images/horizon-*.png`. Reference: `reference/horizon.js` (`H`), and the same picture in Go in `reference/horizon-original.go.txt` and `horizon-paint.go.txt`. Code: `internal/design/horizon/`: `horizon.go` (colours, what it's made of, the pages' names, the log), `land.go` (the picture and its reading), `lists.go` (Overview's lists, apps, tables). Built on 2026-12-20; where it isn't like the reference is under [Different from the reference](#different-from-the-reference).

Read [docs/behaviour.md](../../../docs/behaviour.md) first. `mix` and *ramp* are as in [ribbon/SPEC.md](../ribbon/SPEC.md).

## Colours

| Name | | Used for |
|---|---|---|
| ground | `#0d131b` | behind everything; text on cream |
| ink | `#f1eee6` | text |
| idle | `#b4c2ca` | told rows, names beside swatches |
| soft | `#8a9ca8` | times, notes, column names, sources in the log |
| panel | `#15202b` | the nav, popup, chips, beside the picture |
| slate | `#3b556b` | the bar over details |
| track | `mix(ground, soft, .1)`, on what's selected `mix(button, soft, .2)` | the part of a meter that isn't reached, and what wasn't recorded of a day |
| button | `#283a4a` | buttons |
| cream | `#f3d19a` | titles, the page you're on, the lit button |
| bad, warn, pale | `#f47766` `#f4bd5c` `#f79a8c` | levels; pale is a problem as text in a log |

| Ramp | |
|---|---|
| CPU | `#1f6f78` `#2fa08f` `#8cc084` `#f2c65f` `#f08a4b` `#e2475b` |
| Memory | `#3a4d7a` `#6f87bd` `#a9b9de` |
| Network | `#1f5680` `#3f93bd` `#9adbe8` |
| Disk | `#24455a` `#4a8a80` `#e0b25c` `#e8674f` |
| Tokens | `#2c5a52` `#6fa56a` `#d6d98a` |
| Seen | `#3b4558` `#78859c` `#d5dbe6` |
| Claude | `#7a4030` `#d97757` `#f6c9b0` |
| OpenAI | `#5a6068` `#adb2b8` `#f4f4f2` |
| Google | `#27508f` `#4f8af6` `#b9d4ff` |
| OpenRouter | `#3f4196` `#7c7ff5` `#cfd0ff` |
| a warning, whatever it's of | `#8a6120` `#f4bd5c` |
| a problem | `#a3423a` `#f47766` |
| **SKY**, high up, 00:00 to 24:00 every two hours | `#0a1020` `#0a1020` `#0b1124` `#141838` `#24396a` `#2b5a8c` `#2f6c9c` `#32709f` `#2f6797` `#2d4f82` `#2a2c5e` `#12162f` `#0a1020` |
| **LOW**, near the ground, the same | `#16233a` `#18253d` `#262a4c` `#8a5570` `#e0a07e` `#9fc3cc` `#a6cfd6` `#b0d2cf` `#d8c596` `#e58f62` `#80456a` `#242848` `#16233a` |

Both skies are smoothed, over an hour and a half each way (`even`): with corners in them there's a line down the sky (`TestSkyIsSmooth`).

Colour says how much it *really* is, not who comes first. For CPU: `√(percent / 70)` along its ramp, so 4% is calm green even at the top of the list. The others: their part.

Roles in text: Ink ink, Soft soft, Faint `mix(ground, soft, .7)`, Link `#9adbe8`, Good `#8cc084`, Warn warn, Bad bad.

## The landscape

One picture over the whole width, right under the pages' names and against them (a short window's and a phone's starts where the page does). `h` rows and one for the times under it:

| | Rows |
|---|---|
| Overview | 14; short 7; phone 11 |
| other pages | 9; short, and Logs, 6; phone 7; more if what's beside it has more rows |
| details | 4 to 10, as there's room |

Without times (live) the picture has their row too, so nothing under it moves when the range changes (`TestPicturesKeepTheirHeight`). Drawn in this order, two shades a cell throughout:

1. **Sky and water.** Where a chart hangs (below), the sky is the upper 74% (62% for a pair) and the rest is water; otherwise it's all sky. Each column has its hour, from the time it stands for (`Chart.Hour` and `Hours`); live, all of it is now. Sky at height p (0 top, 1 horizon): `mix(mix(SKY(hour), LOW(hour), p^2.1), ground, k)`, k = .25 on Overview, .5 on other pages, .7 in details, .85 over a week. Water at depth p: `mix(mix(LOW(hour), ground, max(.66, k)), ground, p)`. Where a day would be under 8 columns wide (a week on a phone), the sky is one hour all along.
2. **Stars**, on Overview only: where the hour is before 05:30 or after 19:30, 22% of the columns have a `·` in the upper half of the sky, mixed .25 to .7 with ink. Always in the same places: they must not flicker.
3. **Memory, the far range**: an area in `mix(mix(#34507c, ramp(p), .45), ground, .12 + .3 × (1 − p/top))`: misty and even. When memory is alone (its own page) it's drawn as 4.
4. **The hills**: an area in `mix(ground, ramp(1.02p + .06), .5 + .5 × √(p/top))`. Colour is height: teal at the foot, gold, then red at the peaks. A column that reaches the warning or the problem of its reading is in that colour, but not the CPU's, as its ramp ends in red. Errors (Logs) are a second area in *bad*.
5. **The shore**, when there are four charts: the first row of water has `▀` in `mix(ground, disk(.45 + .6v), .3 + .7√v)`: it glows where the drive was busy.
6. **What hangs in the water**: an area (columns from `Chart.Columns`) from the waterline *down*, to an eighth of a cell, `mix(ground, ramp(1 − .6 × depth), .85 − .4 × depth)`.
7. **The needle**: a column mixed .65 with ink, from sky to water. Its time is under it, on ink, and no other time touches it.

Areas leave the top two rows of the sky free on Overview, one elsewhere.

Which chart goes where (`sceneOf`, `TestScene`): on Overview memory is far, CPU the hills, the drive the shore, the network hangs. Two charts of one kind (In and Out; disk and its activity): the first rises, the second hangs. One chart rises. Charts of different times (Storage, live: a week, and now) are pictures of their own, beside each other.

On Overview (not when short), what **happened** is a `▾` in the first row, in ink, warn or bad (`Moment.Marks`).

**Bars in place of a timeline** stand at the right of the picture on *panel*, 38% of the width and at most 44 columns; under the reading on a phone. Title in cream, then name in soft, a meter, value in ink, bold. Agents' money has no picture: those are only bars, as many beside each other as fit at 34 columns.

## The reading

Under the times: for each chart `■` in its ramp's colour, its name in *idle*, its figure in ink, bold (or in its level's colour), and its note in *soft* where there's room. They're in equal columns, each with room for its longest figure, so nothing moves when one changes (`TestReadingStays`). On a phone and in a narrow window they're two and two. A tap goes to the chart's page.

Swatches: CPU at .3 of its ramp, the others .7; of a pair, .45 and .9.

The line after it is every design's: how things are with the range at its right, or away from now `At 18:45` in cream, what happened then, and `esc back to now`.

## Two ways to draw an amount

- **A day line**: the thing's own day on one row, in `▄` a cell: colour `ramp(√(v / most of the table))`, mixed .35 to 1 with what's behind it by the same amount. What wasn't recorded is only *track*. Where all rows of a table have one (`Line.Day`): the system's services, and sites.
- **A meter**: `▄` from the left to its part, in `ramp(.15 + .85 × i/w)`; the rest is *track*. CPU is one colour all along: how busy that really is. For everything else. A warning or a problem has that ramp.

They're half a row high, so rows stay apart.

## Selected

**Lit**: each cell `mix(button, cream, .05 × (1 − i/w)²)`, so light falls in from the left, and the first cell is solid cream. Text in ink, and what has a colour keeps it, lighter until it reads (`onLit`). More light than that and coloured text in it doesn't read (`TestColorsRead`).

## What needs you

On Overview and on the page it's about, under the line that says how things are: a row each (on a phone as many as `Need.Lines` gives: the name, and under it the rest, both wrapped), on `mix(panel, level, .11 × (1 − i/w)²)`. `●` in its level's colour, the name in *warn* or *pale*, bold, what's wrong in ink, and more in *idle*, in a column of its own if there are 12 columns for it. `⏎ open` at the right end of the selected one.

## Sections

On Settings, side by side in rows that are all full (`SectionRows`), a dark column between them and an empty row under each row of them. Each is in the light of a colour of its own (`design.Distinct`), `mix(ground, colour, .42 × (1 − i/w)²)` behind its name, or less where the name needs it, and .4 of that behind its first row, fading to nothing on the way down. Two columns have the same colour, as there are so many to send. The name is in a light shade of the colour, bold; how things are in it in *idle* where the values start, in the middle. Names in ink. A phone has them under each other. The selected one is **lit**, with its name in its colour.

An open section has the same light over *panel* in the head of the popup, in place of the strip.

## Tables

A lit row that `Turns` has `<` and `>` around its value, in cream and bold, or *soft* where it can't go further. In a table that's **noted** (an open section of Settings) the text has 23 columns, and the rest is for the note, in *soft*. What has no note has all of it.

Title in cream, bold. In the same row, in *soft*: `its day` over the lines, the amounts' names over their figures, right-aligned, and the note at the right end. Rows on the ground, with nothing behind them. The columns are the same for all tables of a page (`TestTablesLineUp`, `TestMetersLineUp`):

| | Columns |
|---|---|
| name, ink; in its level's colour and bold if it has one; cream if something's new | starts at 2; 22 with the margin, and 4 more at a time for long names, up to a third of the width |
| day line or meter | from 100 columns 32% of what the names and figures leave; under that, all that's left |
| main figure, right-aligned, ink, bold | 10 |
| second figure, right-aligned, *idle*; on *Wide* rows the main one has this room too | 10 |
| tag (bad, or cream) or side (*soft*) | 12 to 22 |
| from 100 columns, more about it (`Sub`), in *soft* | the rest. Under that it's a second row of the selected one |

A phone: name 14 to 20, line, and the figures at the right end, 8 columns each; no sides. A failure ("no answer") is in *bad*, without a line. A told row keeps its text where the lines start. Rows that add start with `+`. What a setting is (`Line.Tone`) is the colour of its value: meadow for on, *bad* for off, heather (`#c4b2f2`) for a value of your own, *soft* for not set.

**Limits** (`Line.Limits`): a column for each: the value, a meter, and when it starts over in *soft*. Where they don't fit, each limit has a row under the name.

## Overview's lower half

Sections beside each other, as many as fit at 35 columns each, 4 apart (`design.Sections`): the rankings (title in cream, name, figure, a meter), then *Last 24 hours*, then *Worth knowing* in what's left of the last row. The event of the moment is on *button*. Selected: lit, over the section's width.

## A log line

Time in soft, source in soft, text in ink, from column 22 (28 from 120 columns, phone 16). The source is bold where it has a level. A warning: source in *warn*. A problem: source and text in *pale*, on a wash of `mix(ground, bad, .13 × (1 − i/w)²)`. Selected: lit. No picture behind lines, ever.

## Cards and details

What's on them, and in what order: [docs/behaviour.md](../../../docs/behaviour.md#what-opens).

A popup on *panel*, a phone's page on ground. The **strip** is `mix(C, panel, .75 × i/w)`, C being `#3b556b`, or `#8a6120` for a warning, `#a3423a` for a problem; title in ink, bold. How it is has a colour (`Word`) where that says something, bold and lighter until it reads: meadow for what's fine or on, *bad* for off, heather for a value of your own. All charts of a thing are one small landscape, with a row for each above it: swatch, name, figure, and its note at the right end. On a phone the picture runs from edge to edge.

**A card's readings** (`Design.Figures`) are each in the light of its kind, which falls in from the left over *panel* and runs out: the middle of its ramp, .5, but for a calm CPU the green at .2, as its middle is of being busy; amber or red by its level. The name in foam, bold, its note in *idle*, lighter where the light behind it is strong, the figure in big digits in ink. The last row is its day as if seen from far away, the line that rows of a list have, but not where there are only 5 rows: it would be over the digits.

The frame draws what can be done ([blocks/SPEC.md](../blocks/SPEC.md#cards-and-details) has the measures), a phone's on *button*, and the lit one is cream with ground. The colours at the edge are *warn* for careful, *bad* for drastic, and `#6fc3dc` for what's called for (`Main`).

## An action

What's on its screen, and the bar: [docs/behaviour.md](../../../docs/behaviour.md#actions). An action is the sea in the course of a day (`Design.Act`, `Design.Step`):

- **The head, the bar and an app's row.** A question has the strip of calm details. Under way the sea lights up from the left as far as the action is: `#1d4f6e` to `#2b6f8a` on `#162838` to `#13212d`, in ink, with `#d3ebf0` for what only tells. Over, it's the light of how it went, with ground: `#a5d08d` to `#6fb39a`, `#f4bd5c` to `#d9984a` if only partly, `#f47766` to `#d5604f` for a failure.
- **A step** is on `mix(panel, button, .3)`. Done: a wash of green from the left, .26. **The one it's on is the brightest: `#7fd0e6` to `#5fb4cf` with ground**, and one that failed has the light of a failure.
- An app's row has it under its name, in the place of how it is.

## The phone's menu

Plain rows, as the owner wants them in every design: no picture and no day lines. Name, figure at the right, and what there is to say under it. The selected one is lit.

## Apps on Services

Not in the reference, and a list, not tiles: those are Blocks' own (the owner, 2026-12-20). **Each app is a range of hills, its last day in a colour of its own, and all stand under one sky** that runs behind the whole list, faint (`behind`). All are of the same hours, so what happened at once is under each other. The times are over the sky, every 3 hours, or 6 or 12 where it's narrow.

- Two rows each: its name in its colour with how it is under it, the sky, its CPU (bold) and its memory, and `↓` over `↑`. Under 60 columns three rows, with CPU, memory and `↓` under each other at the right, and no `↑`.
- The day (`Tile.Day`, `Hour`) is measured against its own highest, or against a little CPU (`cpuFloor`) if it never used that much: next to nothing looks like nothing. It stands on a thin line, so a quiet day is a horizon. Its highest peak leaves half a row of sky, so it never touches the range above (the owner; `TestPeaksStandApart`).
- The colours are round the whole circle in three tones, none near *warn*, *bad* or cream (`own`). A warning or a problem has its state and figure in that colour.
- All figures end under each other, whatever they read (`TestAppsLineUp`).
- The selected one is lit at both sides of the sky, with its text in ink.

## Don't

Don't let the picture past the top of the page or into a list. Don't make it taller to show off: the list is what people work in. Don't move it: no drifting clouds, no twinkling. Don't colour by rank.

## What the graphs show

What the graphs show: [docs/behaviour.md](../../../docs/behaviour.md#what-the-graphs-show), decided after this was drawn. `Moment.Range` has the word; put it in *soft* at the right of the line that says how things are, with a `design.Range` tap. A live chart (`Chart.Rolling`) has no times.

## Different from the reference

The reference is older than some of the owner's decisions, and Blocks and Ribbon taught some more:

- Overview's picture is 14 rows, not 16, so that it stays in place over the lists in a window of 32 rows.
- The time of the moment is in the line under the reading, as in the other designs, not in the reading.
- Details are a popup. In the reading the key of a chart's page is after its name (`›` on a phone), as in the other designs.
- Processes and containers have meters: opsie doesn't record their days. The day lines don't mark the moment.
- Less light on what's selected and on what needs you, as text in it didn't read. Tracks are quieter too.
- What needs you has a `●`, as in the other designs: it says so without its colour.
