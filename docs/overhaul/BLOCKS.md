# Blocks

**Colour is the surface, and an area is always an amount.** Every reading owns a solid field of its own colour. A bar is its row's own background. What's selected is a solid block of cream. There are no lines, borders, frames or empty ornaments: things are told apart by the surfaces they're on.

Pictures: `images/blocks-*.png`. Reference: `reference/blocks.js` (`A`). Code: `internal/design/blocks/`.

Read [BEHAVIOUR.md](BEHAVIOUR.md) first; this is only what things look like. `mix(a, b, t)` is `design.Mix`: from a to b by t, in linear light. Columns and rows count from 0.

## Colours

| Name | | Used for |
|---|---|---|
| ground | `#191720` | behind everything; text on cream |
| white | `#ffffff` | text, figures |
| soft | `#a79fb8` | column names, notes, times, hints |
| idle | `#cfc7dd` | text of told rows, pages in the nav |
| cream | `#f6e7c8` | what's selected; titles |
| tan | `#5c5344` | quiet text on cream |
| panel | `#2a2634` | the nav, the popup, details beside the list, the row of chips |
| raised | `#453e54` | buttons, the row of the moment |
| even, odd | `#24212d` `#1f1c27` | rows, taking turns |
| coral | `#f0563f` | a problem, as a surface |
| amber | `#f0b54a` | a warning, as a surface and as text |
| pale | `#ffb3a5` | a problem, as text |
| rust | `#5a2119` | a row or log line that's a problem |
| umber | `#4a3717` | behind the time and source of a warning in a log |
| straw | `#f6d58a` | a tag that isn't a problem; a told row with something new |
| ember | `#2b0905` | text on coral and amber |

Each kind of reading has four: the **field** behind its chart, what **fills** it, its **bright** end (and its label's text), and the **rest** of a bar that isn't filled.

| Kind | field | fill | bright | rest |
|---|---|---|---|---|
| CPU | `#1c3f94` | `#2f6be0` | `#86c5ff` | `#1b2b55` |
| Memory | `#4a2a86` | `#7b4fd0` | `#d0b3ff` | `#33215a` |
| Network | `#0c5752` | `#149384` | `#7ff0d4` | `#123a3a` |
| Disk | `#7a3217` | `#c9602b` | `#ffc08a` | `#4b2417` |
| Tokens | `#3f5a14` | `#6f9a20` | `#d3f07a` | `#2b3a17` |
| Seen | `#3a3f52` | `#667091` | `#c9d2ea` | `#2b2e3d` |

Roles in text: Ink white, Soft soft, Faint `mix(ground, soft, .7)`, Link `#86c5ff`, Good `#7ff0d4`, Warn amber, Bad pale. On cream, all text is ground, and what's quiet is tan.

## The pages across the top, and along a phone's bottom

A row of *panel*. Names in *idle*, 3 columns apart (1 under 100 columns), the first at column 2 (1). The page you're on is a cream block, 2 columns (1) wider than its name on each side, with the name in ground, bold. A page with a warning is amber and bold, with a problem pale and bold. At the right `harbor  01:14` in *idle*, or a running action in cream, bold.

On a phone: three rows of *panel*, names in the middle one, all bold, each block its name + 2 wide; "≡ Menu" takes what's left. Where they don't fit with 8 columns to spare, each is its name + 1, and the menu only `≡`.

## Charts

A **tile**: at the left a label, `min(20, half)` columns wide (18 on a phone), in `mix(field, black, .3)`; then the chart on *field*, to the end of the tile. Tiles touch, with no gap between or under them, over the whole width.

In the label, from column 2:

- the name in *bright*, bold, on row 0 (row 1 when the tile is 9 rows or more), and at its right end the key of its page (`›` on a phone), on Overview only;
- the figure in **big digits**, 3 rows tall, white, on the row under it (one further down at 7 rows or more), with its unit in plain bold white after it;
- the note in *bright*, 4 rows under the top of the figure, when the tile is 7 rows or more.

A reading past its warning has an amber label, past its problem line a coral one, with all its text in ember.

The chart is a filled area to an eighth of a cell, with two shades a cell. Colour by height p (0 bottom, 1 top of the tile) in a column that reaches `top`: `mix(field, mix(fill, bright, max(0, p − .25) × 1.1), .55 + .45 × p/top)`. So it's deep at its foot and brighter the higher it goes. Columns past the warning line are amber all the way, past the problem line coral. Errors in a log's chart are a second area, coral, on top.

Times are white, on the chart's last row, over the picture. The needle of the moment is one column, the cell's own colours mixed .65 with white.

| | Rows |
|---|---|
| Overview | first row of tiles: CPU 62% wide, Memory the rest, 9 rows (short: 5). Second: Network and Drive, half each, 7 rows (short: 5). A phone: four tiles of 4 rows, times only on the last |
| Other pages | one chart: the whole width; two: half each, or 62% and the rest if the second has bars. 10 rows, Logs and short 7. A phone: 6 rows each, under each other |
| In details | under each other, 4 to 7 rows each, as there's room. Same tile |

**Bars in place of a timeline** (cores, where memory is): the whole tile is `mix(field, black, .45)`. Name in *bright*, bold, at the top. One row a part: its name in *bright*, then a bar with *field* as its empty part and `mix(fill, bright, max(0, part − .4))` as its full part, and the value at the right end, white, bold. The bars start in one column and end in another.

## What needs you

A solid block over the whole width. Each item is on the colour of its own level (amber, coral), with a row of the first one's colour over it and of the last one's under it. Text in ember: name bold; what's wrong; more about it from column 42 on. A phone gives each two rows, with the more on the second.

Selected: the row is *ember*, its text its level's colour mixed .6 with white, and `⏎ open` at the right end.

## Titles

A section's title is cream and bold, at column 2, with an empty row above it. No line, no mark.

## Tables

Right under the title's row, which also holds the column names and the note in *soft*. Rows take turns between *even* and *odd*. From the left:

| | Wide, small | Phone |
|---|---|---|
| name, white, bold, at column 2 | 22 columns (18 where the list is 70 or narrower) | the longest name + 3, from 14 to 18 |
| the main bar | 60% of what's left after name and side | 50% |
| 1 column | | |
| the second bar | 40% | 50% |
| side or tag, 1 column after | 14 | none |

A **bar** is the background of its cells: *fill* for its part (at least 1 column if it isn't nothing), *rest* for the rest, with the value on it at its left + 1, white. Both bars always have their whole width, so columns line up. A *Wide* row has one bar over both.

A **told** row has its text where the first bar would start, in *idle*; *straw* if it's something new.

The tag is pale for a problem, straw for anything else; side text is soft.

| Row | Background | Name |
|---|---|---|
| calm | even, odd | white |
| warning | even, odd | amber |
| problem | *rust* | white |
| selected | *cream* | ground |
| selected, while its details beside the list have the keys | `mix(cream, ground, .45)` | ground |

On a selected row the empty part of a bar is `mix(cream, fill, .25)`, the full part stays *fill*, and the value is ground and bold, unless it's on enough of the fill (value + 1 columns), where it's white. The sub text is the row under it: cream, with the text in tan.

## Overview's lower half

**Who was behind it**: three rankings beside each other, 2 columns apart, 5 rows; under each other on a phone, 4 rows. A title ("CPU", "CPU at 18:45"), then rows as in a table with one bar. Names of things that are down are pale.

**Today**: rows with the time in *soft* at column 2 and what happened at column 9. The event at the moment is on *raised*, bold. **Worth knowing**: rows in two columns from 100 columns on, name left, what there is to say at the right end.

## A log line

On ground, without taking turns, so that the marks stand out.

| | Time (column 1) | Source (column 11; phone 7), 7 columns, bold | Text (column 22; phone 15) |
|---|---|---|---|
| plain | soft | idle | white |
| warning | soft | amber; time and source on *umber* (21 columns, phone 14) | white |
| problem | `#f2a898` | pale; the whole line on *rust* | white |
| selected | tan | ground, all on *cream* | ground |

`×7` at the right end, in the text's colour, bold. The chips over it are on *panel*: the one that's on is a cream block with ground, bold; the others *idle*.

## Details

Beside the list, on *panel*, with 2 columns of space each side (3 in a popup). The **strip** is one row (4 on a phone, title and state on their own rows) in cream, amber or coral by its level, with the title in ground, bold, and how it is after two spaces, not bold. Charts are tiles. Fact names are in *soft*, 16 columns, values white. The log's title is cream.

**Buttons**: *raised*, with the letter in *soft*, bold, and the name in white, bold; the one that's lit is cream with ground. One row, 1 column apart; a phone 3 rows, centred. An empty row between two rows of them.

The popup is on *panel*, over the page mixed .72 with ground. The question: the same, its first row amber with ground, bold; the action's button turns amber when it's lit.

## The phone's menu

Over the pages it hides: each gets an equal share of the rows as one solid block of its kind's *field*, over the whole width, with its day as an area in it, at 80% of its height. The name is white, bold, at column 3; under it what there is to say in *bright*, or on an amber block with ground, bold, if something's the matter; the figure at the right end, white, bold. Settings has no reading, and is on *panel*. The selected one has a column of cream at its left edge.

## Different from the reference

Found while building Overview with real data. These hold, not the reference:

- The block of what needs you has each item's own colour; the reference had it all in coral, so warnings looked like problems.
- Tiles on Overview are 9 and 7 rows, not 10 and 7, to leave room for the title over the page.
- There's a title over Overview ("One problem and two warnings."), and *Worth knowing* at its end.
- The label turns amber or coral when its reading is bad.
- In a tile of bars, a part that's at its warning or problem line is amber or coral.
- A told row may have a side text too, at its right end.
- The scrollbar is the page's colours mixed .2 with white, not .4: the reference's was too strong.

## Don't

Don't put a line, a border or a box around anything. Don't use a colour that isn't an amount, a level or a kind to make something "nicer". Don't put space between tiles. Don't use half-blocks at corners. Don't make more than one thing on the page cream, but for titles and the page you're on.
