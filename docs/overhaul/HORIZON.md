# Horizon

**The server's day is a landscape.** The sky is the hour it was. The far range is memory, the hills in front are what the processor did, the shore is the drive, and the water below hangs with the network's traffic. Everywhere else the same idea goes on in small: in a list, each line is that thing's own day, seen from far away.

The picture is at the top of a page and only there. Under it opsie is calm, plain text, for work.

Pictures: `images/horizon-*.png`. Reference: `reference/horizon.js` (`H`), and the same picture in Go in `reference/horizon-original.go.txt` and `horizon-paint.go.txt`. Code, when it's begun: `internal/design/horizon/`.

**Not to be started before the owner says Blocks and Ribbon are done.** Read [BEHAVIOUR.md](BEHAVIOUR.md) first. `mix` and *ramp* are as in [RIBBON.md](RIBBON.md).

## Colours

| Name | | Used for |
|---|---|---|
| ground | `#0d131b` | behind everything; text on cream |
| ink | `#f1eee6` | text |
| idle | `#b4c2ca` | told rows, names beside swatches |
| soft | `#8a9ca8` | times, notes, column names, sources in the log |
| panel | `#15202b` | the nav, popup, chips, beside the picture |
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
| **SKY**, high up, 00:00 to 24:00 every two hours | `#0a1020` `#0a1020` `#0b1124` `#141838` `#24396a` `#2b5a8c` `#2f6c9c` `#32709f` `#2f6797` `#2d4f82` `#2a2c5e` `#12162f` `#0a1020` |
| **LOW**, near the ground, the same | `#16233a` `#18253d` `#262a4c` `#8a5570` `#e0a07e` `#9fc3cc` `#a6cfd6` `#b0d2cf` `#d8c596` `#e58f62` `#80456a` `#242848` `#16233a` |

The agents' companies (Claude, OpenAI, Google, OpenRouter) need a ramp each too, round their own colours: see [BEHAVIOUR.md](BEHAVIOUR.md#agents). Work them out when this design is built.

Colour says how much it *really* is, not who comes first. For CPU: `√(percent / 70)` along its ramp, so 4% is calm green even at the top of the list. The others: their part.

Roles in text: Ink ink, Soft soft, Faint `mix(ground, soft, .7)`, Link `#9adbe8`, Good `#8cc084`, Warn warn, Bad bad.

## The landscape

One picture over the whole width, `h` rows: 16 on Overview (short 8, phone 12); 9 on other pages (short, and Logs, 6; phone 7); 4 to 10 in details. Drawn in this order, two shades a cell throughout:

1. **Sky and water.** Where a chart hangs (below), the sky is the upper 74% (62% for a pair) and the rest is water; otherwise it's all sky. Each column has its hour, from the time it stands for. Sky at height p (0 top, 1 horizon): `mix(mix(SKY(hour), LOW(hour), p^2.1), ground, k)`, k = .25 on Overview, .5 on other pages, .7 in details, .85 over a week. Water at depth p: `mix(mix(LOW(hour), ground, .66), ground, p)`.
2. **Stars**, on Overview only: where the hour is before 05:30 or after 19:30, 22% of the columns have a `·` in the upper half of the sky, mixed .25 to .7 with ink. Always in the same places (a fixed seed): they must not flicker.
3. **Memory, the far range**: an area in `mix(mix(#34507c, ramp(p), .45), ground, .12 + .3 × (1 − p/top))`: misty and even. When memory is alone (its own page) it's drawn as 4.
4. **The hills**: an area in `mix(ground, ramp(1.02p + .06), .5 + .5 × (p/top)^.7)`. Colour is height: teal at the foot, gold, then red at the peaks.
5. **The shore**, when there are four charts: the first row of water has `▀` in `mix(ground, disk(.45 + .6v), .3 + .7√v)`: it glows where the drive was busy.
6. **What hangs in the water**: an area (columns from `Chart.Columns`) from the waterline *down*, to an eighth of a cell, `mix(ground, ramp(1 − .6 × depth), .85 − .4 × depth)`.
7. **The needle**: a column mixed .65 with ink, from sky to water.

Areas leave the top two rows of the sky free on Overview, one elsewhere.

Which chart goes where: on Overview memory is far, CPU the hills, the drive the shore, the network hangs. Two charts of one kind (In and Out; two agents; disk and its activity): the first rises, the second hangs. One chart rises.

On Overview (not when short), today's **events** are `▾` in the first row, in ink, warn or bad, to be tapped. Under the picture, a row of times in *soft*.

**Bars in place of a timeline** stand at the right of the picture on *panel*, 38% of the width and at most 40 columns; under the reading on a phone. Title in cream, then name in soft, a meter, value in ink, bold.

## The reading

The row under the times says what the picture shows at the moment: `now` or the time in cream, bold; then for each chart `■` in its ramp's colour, its name in *idle*, its figure in ink, bold, and with one or two charts its note in *soft*. At the right end what happened then, or `← → look back through the day`. It runs on into more rows on a phone. This takes the place of the line about the moment in the other designs.

Swatches: CPU at .3 of its ramp, the others .7; of a pair, .45 and .9.

## Two ways to draw an amount

- **A day line**: the thing's own day on one row, in `▄` a cell: colour `ramp(√(v / most of the table))`, mixed .35 to 1 with what's behind it by the same amount. The cell of the moment is ink. For everything that has a recorded day.
- **A meter**: `▄` from the left to its part, in `ramp(.15 + .85 × i/w)`; the rest is its background mixed .22 with soft. For what has none.

They're half a row high, so rows stay apart.

## Selected

**Lit**: each cell `mix(button, cream, .26 × (1 − i/w)²)`, so light falls in from the left, and the first cell is solid cream. Text in ink.

## What needs you

Under the picture and the reading on Overview, after an empty row: a row each (two on a phone), on `mix(panel, level, .2 × (1 − i/w)²)`. Name in its level's colour, bold, what's wrong in ink, more in *soft* at column 42.

## Tables

**Sections** (`Table.Section`, on Settings): not drawn yet. Whatever it looks like, a section's name has to stand over the titles of its tables, and a lit row that `Turns` has `<` and `>` around its value without moving it, quiet where it can't go further (`TestEveryDesignDrawsSettings`).

Title in cream, bold. In the same row, in *soft*: `its day` (or `its week`) over the lines, and the amounts' names over their figures, right-aligned. Rows on the ground, with nothing behind them:

| | Columns |
|---|---|
| name, ink; in its level's colour and bold if it has one; cream if something's new | the longest + 4, 14 to 19 |
| day line or meter | what's left |
| main figure, right-aligned, ink, bold | 10 (*Wide* rows 15) |
| second figure, right-aligned, *idle* | 8 (none on *Wide* rows) |
| tag (bad, or cream) or side (*soft*) | 14, none on a phone |

## Overview's lower half

Three rankings beside each other: title in cream, name 9 columns, figure right-aligned to column 19, a meter. Then *Last 24 hours* in two columns.

## A log line

Time in soft, source in soft, bold, text in ink, from column 21 (phone 15). A warning: source in *warn*. A problem: source and text in *pale*, on a wash of `mix(ground, bad, .13 × (1 − i/w)²)`. Selected: lit. No picture behind lines, ever.

## Details

On *side*. The **strip** is `mix(C, panel, .75 × i/w)`, C being `#3b556b`, or `#8a6120` for a warning, `#a3423a` for a problem; title in ink, bold. All charts of a thing are one small landscape, with a row for each above it: swatch, name, figure, and its note at the right end.

Buttons on *button*; the lit one is cream with ground. The owner wants buttons and questions coloured by what they do ([BEHAVIOUR.md](BEHAVIOUR.md), Buttons): the frame does that from the palette (`Palette.Tone`), with *warn* for Careful, *bad* for Drastic, and for Main (`Main`, `OnMain`) a colour to pick, as the reference has none, apart from cream, *warn* and *bad*. The question's first row is in its tone, flat.

## The phone's menu

Plain rows, as the owner wants them in every design: no picture and no day lines. Name, figure at the right, and what there is to say under it. The selected one is lit.

## Tiles

Not in the reference: Services has one for each app, each in a colour of its own (see [BEHAVIOUR.md](BEHAVIOUR.md#services) and Blocks'). Work out how they look when this design is built, and how narrow one can be (`TileWidth`); the rows they go in come from that, and all have as many tiles. The two sums (`Tile.Sum`) need a quiet surface that's nobody's colour.

## Don't

Don't let the picture past the top of the page or into a list. Don't make it taller to show off: the list is what people work in. Don't move it: no drifting clouds, no twinkling. Don't colour by rank.

## What the graphs show

Live, 12 or 24 hours: [BEHAVIOUR.md](BEHAVIOUR.md#what-the-graphs-show), decided after this was drawn. `Moment.Range` has the word; put it in *soft* at the right of the line that says how things are, with a `design.Range` tap. A live chart (`Chart.Rolling`) has no times and no `Timeline`.
