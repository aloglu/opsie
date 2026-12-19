# Ribbon

**Everything starts with a ribbon**: a label filled with a gradient, whose colour runs on to the right as hatching that fades into a deep plum night. Colour always runs along a line, never in a flat field. It's the most colourful of the three, and stays calm because nearly all of the colour is in thin things: one row of heading, small pips, coloured figures.

Pictures: `images/ribbon-*.png`. Reference: `reference/ribbon.js` (`R`). Code, when it's begun: `internal/design/ribbon/`.

**Not to be started before the owner says Blocks is done.** Read [BEHAVIOUR.md](BEHAVIOUR.md) first. `mix(a, b, t)` is `design.Mix`. A **ramp** is a list of colours with equal steps between them, mixed in linear light: `ramp(0)` is the first, `ramp(1)` the last.

## Colours

| Name | | Used for |
|---|---|---|
| ground | `#1a1025` | behind everything; text on anything filled |
| ink | `#fff4df` | text; the page you're on and the lit button, filled |
| idle | `#d8c8ee` | notes of headings, side texts, told rows |
| soft | `#a894c4` | fact names, hints, names of bars |
| dim | `#7d6a99` | times under charts and in the log |
| off | `#3b2a50` | pips that aren't lit |
| panel | `#271838` | popup, chips |
| button | `#46305f` | buttons; the event of the moment |
| bad, warn | `#ff6b5e` `#ffb05c` | levels |
| pale | `#ffa99f` | a problem, as text |
| good | `#1fd6a5` | the dot of what's fine |
| mint | `#7df2d0` | a tag that isn't a problem, filled; a told row with something new |

| Ramp | |
|---|---|
| **pink**, the design's own | `#ff5fa2` `#c76bff` `#6f8cff` |
| hot, for problems | `#ff6b5e` `#ff5fa2` `#c76bff` |
| amber, for warnings | `#ffb05c` `#ff8a5c` `#ff5fa2` |
| CPU | `#5b6cff` `#a86bff` `#ff5fa2` `#ffb05c` |
| Memory | `#6f5cff` `#a77bff` `#e0b0ff` |
| Network | `#12b892` `#46e0bd` `#b6ffe6` |
| Disk | `#ff5f8f` `#ff8a5c` `#ffd27a` |
| Tokens | `#6fa8ff` `#5fe0d0` `#d8ff8a` |
| Seen | `#7d6a99` `#b49bd6` `#ffe1f4` |

The agents' companies (Claude, OpenAI, Google, OpenRouter) need a ramp each too, round their own colours: see [BEHAVIOUR.md](BEHAVIOUR.md#agents). Work them out when this design is built.

Roles in text: Ink ink, Soft soft, Faint dim, Link `#6f8cff` mixed .3 with ink, Good good, Warn warn, Bad pale.

Content keeps 2 columns of space at each side (1 on a phone). Nothing but the nav and details runs to the edge.

## The heading

One row, `w` wide, with a ramp `f`:

1. The title, with a space each side, on `f(i/w)` a cell: so it's the ramp's *start*, not the whole ramp. Text in ground, bold.
2. One empty column, then `╱` in every cell up to the note, each `mix(ground, f(i/w), .75 − .5 × j/n)` where j counts the hatches: it fades as it goes.
3. The note at the right end, in *idle*, one column after the last hatch.

Ramps: pink for tables with amounts, *Last 24 hours* and the log in details; Network's for tables that are only told; the kind's own for a chart and for a ranking; hot for *Needs you*.

## The pages

Across the top: the row's background is `mix(ground, pink(x/w), .28)` a cell. Names in *idle*, also when something is wrong there (the owner's rule); the page you're on is a block of ink with ground, bold. On a phone the same over three rows.

## Charts

A heading, then the chart right under it, on the ground: no field, no frame. The heading's note is the figure and the note: `13%, 6 cores` (only the figure when it's 44 columns or narrower).

A filled area (columns from `Chart.Columns`), two shades a cell; at height p in a column that reaches `top`: `mix(ground, ramp(p), .45 + .55 × p/top)`. So the colour is how high it is, and a column is stronger towards its top. Errors are a second area in *bad*.

Under it, one row of times in *dim*. Away from now, the moment's time is there too, as a filled label of ink with ground, bold, centred under the needle. The needle: one column mixed .65 with ink.

| Page | Where |
|---|---|
| Overview, wide | CPU on the left, 60% of the width, 13 rows, with the times under it. 4 columns on: Memory, Network and Drive under each other, 4 rows each with their heading over them |
| Overview, short | CPU 5 rows; the others 1 row each |
| Overview, phone | under each other, 3 rows each; the times under the last |
| Others | one or two beside each other, 4 columns apart (62% for the first when the second has bars), 8 rows (short, and Logs: 4; 5 with bars). A phone: 4 rows |

An empty row is above them, and the times under them.

**Bars in place of a timeline**: a heading, then a row a part: name in *soft*, pips, value at the right end in `ramp(.3 + .7 × part)`, bold.

## Pips

A bar is a row of `▰`. Those up to the part (at least one, if it isn't nothing) are the kind's ramp along the bar, `f(i/w)`; the rest are *off*. The value stands beside the bar, never on it, in `f(.3 + .7 × part)`, bold: brighter for more.

## Selected

A **glow** over the row (and its second row): each cell `mix(ground, pink(i/w), .5)`, from the left to the right end. All text on it is ink; pips keep their colours.

## What needs you

On Overview and on the page it's about, the same. A heading `Needs you` in hot with how many at its right. Then a row each (two on a phone): `●` in its level's colour; the name in the same, bold; what's wrong in ink at column 12; more about it in *soft* at column 42. `⏎ open` at the right end of the selected one. What's under it is in sections as [BEHAVIOUR.md](BEHAVIOUR.md) says, with `design.Sections`.

## Tables

**Sections** (`Table.Section`, on Settings): not drawn yet. Whatever it looks like, a section's name has to stand over the titles of its tables, and a lit row that `Turns` has `<` and `>` around its value without moving it, quiet where it can't go further (`TestEveryDesignDrawsSettings`).

A heading, whose note is the names of the two amounts, as words: `CPU, memory`; or the table's note if it has no amounts. Then, from the left of the heading:

| | Columns |
|---|---|
| `●` at column 1: good, or bad, warn, mint (something new) by level, dim for what has none; `+` in soft on rows that add | 1 |
| name at column 3, ink, bold | the longest, 14 to 15 (phone 11 to 15) |
| the main value, right-aligned | 8 |
| its pips | 60% of what's left |
| the second value, right-aligned | 7 |
| its pips, if there are 20 or more columns for both | 40% of what's left |
| tag or side | 15 |

A tag is a filled label: ground, bold, on bad or on mint. Side text is *idle*. On a *Wide* row the value is 15 wide and its pips take the rest. A value that's a failure ("no answer") is bad, bold, at the left, with no pips. The sub text is ink, under the name.

## Overview's lower half

Three rankings, 2 columns apart, each with a heading in its kind's ramp (`CPU at 18:45`). Rows: name (9 columns), value right-aligned to column 18, pips. *Last 24 hours* under a pink heading, in two columns on a wide screen; the event of the moment is on *button*.

## A log line

On the ground, quiet. Time in *dim*, source in *soft*, text in ink. A warning or a problem has its **source as a filled label** (ground, bold, on warn or bad), and a problem's text is `#ffc1b8`. Nothing else is coloured, so a screen of lines stays readable. Selected: the glow. Text starts at column 21 (phone 15).

## Details

On *side* (popup: *panel*; phone: ground). The **strip** is a whole ramp across: pink, amber or hot by level; title in ground, bold. Charts are the small version of a page's: heading with figure and note, then 2 to 6 rows; the times once, under the last. *It last wrote* is a pink heading.

Buttons are on *button*; the lit one is ink with ground. The owner wants buttons and questions coloured by what they do ([BEHAVIOUR.md](BEHAVIOUR.md), Buttons): the frame does that from the palette (`Palette.Tone`), with *warn* for Careful, *bad* for Drastic, and for Main (`Main`, `OnMain`) mint with ground. The question's first row is in its tone, flat.

## The phone's menu

Plain rows, as the owner wants them in every design: no charts, no ramps. Its name with the figure at the right, and what there is to say under it. Server's name at the top in pink. The selected one has the glow behind all of its rows.

## Tiles

Not in the reference: Services has one for each app, each in a colour of its own (see [BEHAVIOUR.md](BEHAVIOUR.md#services) and Blocks'). Work out how they look when this design is built, and how narrow one can be (`TileWidth`); the rows they go in come from that, and all have as many tiles. The two sums (`Tile.Sum`) need a quiet surface that's nobody's colour.

## Don't

Don't fill anything big with the gradient: the strip on a phone (4 rows) is the biggest there may be. Don't use hatching for anything but a heading's tail. Don't add a second hue to a kind's ramp "for variety". Don't put a border anywhere.

## What the graphs show

Live, 12 or 24 hours: [BEHAVIOUR.md](BEHAVIOUR.md#what-the-graphs-show), decided after this was drawn. `Moment.Range` has the word; put it in *soft* at the right of the line that says how things are, with a `design.Range` tap. A live chart (`Chart.Rolling`) has no times and no `Timeline`.
