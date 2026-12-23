# Ribbon

**Everything starts with a ribbon**: a label filled with a gradient, whose colour runs on to the right as hatching that fades into a deep plum night. Colour always runs along a line, never in a flat field. It's the most colourful of the three, and stays calm because nearly all of the colour is in thin things: one row of heading, small pips, coloured figures.

Pictures: `images/ribbon-*.png`. Reference: `reference/ribbon.js` (`R`). Code: `internal/design/ribbon/`: `ribbon.go` (colours, headings, pages, charts, the log), `lists.go` (Overview's lists, apps, tables). Built on 2026-12-20; where it isn't like the reference is under [Different from the reference](#different-from-the-reference).

Read [docs/behaviour.md](../../../docs/behaviour.md) first. `mix(a, b, t)` is `design.Mix`. A **ramp** is a list of colours with equal steps between them, mixed in linear light: `ramp(0)` is the first, `ramp(1)` the last.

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
| CPU | `#6d7cff` `#a86bff` `#ff5fa2` `#ffb05c` |
| Memory | `#8574ff` `#a77bff` `#e0b0ff` |
| Network | `#12b892` `#46e0bd` `#b6ffe6` |
| Disk | `#ff5f8f` `#ff8a5c` `#ffd27a` |
| Tokens | `#6fa8ff` `#5fe0d0` `#d8ff8a` |
| Seen | `#9580b3` `#b49bd6` `#ffe1f4` |
| Claude | `#dd7551` `#f39d76` `#ffd4ba` |
| OpenAI | `#9b9ba2` `#cdcdd3` `#ffffff` |
| Google | `#4f8af6` `#82b2ff` `#c6deff` |
| OpenRouter | `#8082fa` `#a6a8ff` `#d8d9ff` |

Every ramp carries text in ground along all of it, with a contrast of 4.5, and figures in its upper part read on the ground and in a popup (`TestColorsRead`). CPU, Memory and Seen start a little lighter than in the reference for that.

Roles in text: Ink ink, Soft soft, Faint dim, Link `#6f8cff` mixed .3 with ink, Good good, Warn warn, Bad pale.

Content keeps 2 columns of space at each side, on a phone too, as what the frame draws does. Nothing but the nav and details runs to the edge.

## The heading

One row, `w` wide, with a ramp `f`:

1. The title, with a space each side, on `f(i/w)` a cell: so it's the ramp's *start*, not the whole ramp. Text in ground, bold.
2. One empty column, then `╱` in every cell up to the note, each `mix(ground, f(i/w), .75 − .5 × j/n)` where j counts the hatches: it fades as it goes.
3. The note at the right end, in *idle*, one column after the last hatch.
4. **Words in the hatching** name the columns under them: *CPU*, *Memory*, *Part of*, in *idle*, with a free column on both sides, each where its column's figures end. What doesn't fit is left out (`head`).

Ramps: pink for tables with amounts, *Last 24 hours* and the log in details; Network's for tables that are only told; the kind's own for a chart and for a ranking; hot for *Needs attention* (amber when they're only warnings). A chart whose reading is a warning or a problem has amber or hot too.

## The pages

Across the top: the row's background is `mix(ground, pink(x/w), .28)` a cell. Names in *idle*, also when something is wrong there (the owner's rule); the page you're on is a block of ink with ground, bold. On a phone the same over three rows.

## Charts

A heading, then the chart right under it, on the ground: no field, no frame. At the right end of the heading are the figure, in ink and bold, and the note: **13%**, 6 cores (only the figure when it's 44 columns or narrower). Right after the label is the key of its page in *idle*, on a phone `›`, and a tap on the heading goes there.

A filled area (columns from `Chart.Columns`), two shades a cell; at height p in a column that reaches `top`: `mix(ground, ramp(p), .45 + .55 × p/top)`. So the colour is how high it is, and a column is stronger towards its top. Errors are a second area in *bad*. A column that reaches the reading's warning or problem is in that colour.

Under it, one row of times in *dim*. Away from now, the moment's time is there too, as a filled label of ink with ground, bold, centred under the needle; times that would touch it are left out. A chart without times (live) has that row for itself, so nothing under it moves when the range changes (`TestChartsKeepTheirHeight`). The needle: one column mixed .65 with ink.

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

A **glow** over the row (and its second row): each cell `mix(ground, pink(i/w), .2)`, from the left to the right end. Text on it is ink, and what has a colour keeps it, lighter until it reads (`onGlow`); pips keep theirs. It was .5: coloured text didn't read on that.

## What needs you

On Overview and on the page it's about, the same. A heading `Needs attention` in hot, or amber if they're only warnings, with how many at its right. Then a row each: `●` in its level's colour; the name in the same, bold; what's wrong in ink; more about it in *soft*, in a column of its own if there are 12 columns for it. `⏎ open` at the right end of the selected one. On a phone the name, and under it the rest with ` · ` between, both wrapped (`Need.Lines`). The glow is behind all of it.

## Sections

On Settings, side by side in rows that are all full (`SectionRows`), 2 columns between them and an empty row under each row of them. Each has a heading over its whole width: the name on a label in a colour of its own (`design.Distinct`) that gets lighter to the right (`tails`), hatching in the same, and how things are in it in *idle* at the end. Under it its rows, 1 column in: names in ink, and what they are from the middle on. A phone has them under each other. The selected one has the glow behind its rows, and keeps its heading.

An open section has that ramp across the head of the popup, in place of the pink one.

## Tables

A lit row that `Turns` has `<` and `>` around its value, in ink and bold, or *soft* where it can't go further. In a table that's **noted** (an open section of Settings) the text has 23 columns, and the rest is for the note, in *soft*. What has no note has all of it.

A heading, pink if any row has an amount and Network's if they only tell, with the names of the columns in its hatching. Then, in columns that are the same for all tables of a page (`TestTablesLineUp`):

| | Columns |
|---|---|
| `●` one column in from the heading (a phone: none). Green for what's measured and well; bad, warn or mint (something new); *dim* for what only tells something, a setting, and what's counted: nothing says those are well. What a setting is (`Line.Tone`) is the colour of its value: good for on, bad for off, rose (`#ff9ecb`) for a value of your own, soft for not set. `+` in soft on rows that add | 1 |
| name, in ink, bold, under the text of the heading's label | up to 26 (24 under 100 columns), and 6 more at a time for long names, up to a quarter of the width |
| the main value, right-aligned, in `f(.3 + .7 × part)`, bold; *soft* for nothing | the widest, at least 6 |
| its pips; none for nothing | what's left, shared evenly by the two |
| the second value, and its pips | the same |
| tag or side | 14 to 24 |
| from 100 columns, more about it (`Sub`), in *soft* | the rest; the amounts then have 55% of the width |

A tag is a filled label: ground, bold, on bad, on warn or on mint. Side text is *idle*. On a *Wide* row the pips take the room of both. A value that's a failure ("no answer") is bad, bold, with no pips. Under 100 columns the sub text is under the selected row, in ink. Only a phone has no sides.

**Limits** (`Line.Limits`): a column for each: the value, pips, and when it starts over in *soft*; amber or hot by its level. Where they don't fit, each limit has a row under the name.

## Overview's lower half

Sections beside each other, as many as fit at 38 columns each, 3 apart (`design.Sections`): the rankings, each with a heading in its kind's ramp (`CPU at 18:45`), then *Last 24 hours* under a pink heading, then *Worth knowing* under Network's, in what's left of the last row. Ranking rows: name, value, pips. The event of the moment is on *button*. Selected: the glow over the section's width.

## A log line

On the ground, quiet. Time in *dim*, source in *soft*, text in ink. A warning or a problem has its **source as a filled label** (ground, bold, on warn or bad), and a problem's text is `#ffc1b8`. Nothing else is coloured, so a screen of lines stays readable. Selected: the glow. The time starts at column 2, the source at 12 (phone 8), the text at 23 (29 from 120 columns, phone 16).

## Cards and details

What's on them, and in what order: [docs/behaviour.md](../../../docs/behaviour.md#what-opens).

A popup on *panel*, a phone's page on ground. The **strip** is a whole ramp across: pink, amber or hot by level; title in ground, bold. How it is, where that has a colour (`Word`), is a label cut out of it, bold on ground, as colours are lost on pink: good for what's fine or on, bad for off, rose for a value of your own. Charts are the small version of a page's: heading with figure and note, then 2 to 6 rows; the times once, under the last; on a phone 2 columns from both edges, as on a page. *It last wrote* is a pink heading.

**A card's readings** (`Design.Figures`) are on *panel*, with nothing filled behind them. Each has a ribbon over it as a heading has: its name filled with its kind's ramp, amber or hot by its level, and then the hatching. The note is at the end of it only if there's one reading; beside each other they'd be taken for the next one's. The figure is in big digits, in ink or its level's colour, under the name, and a row apart from it where there's room.

The frame draws what can be done ([blocks/SPEC.md](../blocks/SPEC.md#cards-and-details) has the measures), a phone's on *button*, and the lit one is ink with ground. The colours at the edge are *warn* for careful, *bad* for drastic, and mint for what's called for (`Main`).

## An action

What's on its screen, and the bar: [docs/behaviour.md](../../../docs/behaviour.md#actions). Ribbon draws the surfaces (`Design.Act`, `Design.Step`):

- **The head, the bar and an app's row** are the strip of the pages. Under way the pink ramp, .46 over the ground, runs along it as far as the action is, and goes on as 8 columns of hatching that fade. Done is `#1fd6a5` to `#b6ffe6` with ground, a failure hot, partly done amber.
- **A step** is a ribbon, its first 6 columns (a phone 5) a little darker. To come: the pink ramp, .1 over *panel*. Done: a green ramp, .22 over *panel*, in ink with a mint `✓`. **The one it's on is the whole pink ramp with ground**, and one that failed the hot one.
- An app's row has it in the place of its speeds and how it is; in two rows, only of how it is.

## The phone's menu

Plain rows, as the owner wants them in every design: no charts, no ramps. Its name with the figure at the right, and what there is to say under it. Server's name at the top in pink. The selected one has the glow behind all of its rows.

## Apps on Services

A list, not tiles: those are Blocks' own (the owner, 2026-12-20). Under a heading "Apps", with `CPU` and `Memory` in its hatching over their columns, **each app is a ribbon**: a band in a colour of its own, solid behind its name and then running out into the ground. After it its CPU and its memory, each a figure and pips in the same colour, and then `↓`, `↑` and how it is.

- Rows touch, so the bands are one picture. One row each from 100 columns. Under that two: the band with how it is at the end, and the figures under it. Under 60 columns only the CPU has pips, and under 40 nothing has and `↑` goes.
- The bands are as wide as the longest name and 8 more, 18 to 30 columns. All figures end under each other, whatever they read (`TestAppsLineUp`).
- The colours are 100 or so round the whole circle in three tones, light enough to be text on the ground and to be written on, and none near *warn* or *bad* (`own`). Each ramp goes to a lighter one of the same colour.
- A warning or a problem has its band in amber or hot, and how it is in that colour.
- Pips are parts of the most any app uses, or of a little if none uses much (`Tile.Part`). A figure with none is *soft*.
- The selected one has the glow over all of it, with its text in ink.

## Don't

Don't fill anything big with the gradient: the head of an action (5 rows, a phone 6) is the biggest there may be. Don't use hatching for anything but a heading's tail and the end of what's under way. Don't add a second hue to a kind's ramp "for variety". Don't put a border anywhere.

## What the graphs show

What the graphs show: [docs/behaviour.md](../../../docs/behaviour.md#what-the-graphs-show), decided after this was drawn. `Moment.Range` has the word; put it in *soft* at the right of the line that says how things are, with a `design.Range` tap. A live chart (`Chart.Rolling`) has no times and no `Timeline`.

## Different from the reference

The reference is older than some of the owner's decisions, and Blocks taught some more:

- The pages' names never show trouble, the phone's menu is plain rows, details are a popup, and what needs you is under the charts.
- The names of a table's columns are over the columns, not together at the right end: with two figures and their pips it's easier to see which is which.
- A chart's figure stands out of its note, as it's what's looked for.
- Dots are only green where something is measured and well. In the reference nearly all are, also beside "not set".
- The phone has 2 columns at each side, not 1.
