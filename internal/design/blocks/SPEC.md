# Blocks

**Colour is the surface, and an area is always an amount.** Every reading owns a solid field of its own colour. In a list an amount is a thin line after its figure, so that the charts on top stay the loudest. What's selected is a solid block of cream. There are no borders, frames, rules or empty ornaments: things are told apart by the surfaces they're on.

Pictures: `images/blocks-*.png`. Reference: `reference/blocks.js` (`A`). Code: `internal/design/blocks/`.

Read [docs/behaviour.md](../../../docs/behaviour.md) first; this is only what things look like. `mix(a, b, t)` is `design.Mix`: from a to b by t, in linear light. Columns and rows count from 0.

## Colours

| Name | | Used for |
|---|---|---|
| ground | `#191720` | behind everything; text on cream |
| white | `#ffffff` | text, figures |
| soft | `#a79fb8` | column names, notes, times, hints |
| idle | `#cfc7dd` | text of told rows, pages in the nav |
| cream | `#f6e7c8` | what's selected; titles |
| tan | `#5c5344` | quiet text on cream |
| panel | `#2a2634` | the nav, the popup |
| foot | `mix(panel, ground, .6)` | the rows of what can be done |
| raised | `#453e54` | a phone's choices, the head of a popup when all is calm, the row of the moment |
| even, odd | `#24212d` `#1f1c27` | rows, taking turns |
| coral | `#f0563f` | a problem, as a surface |
| amber | `#f0b54a` | a warning, as a surface and as text |
| pale | `#ffb3a5` | a problem, as text |
| rust | `#5a2119` | a row that's a problem |
| straw | `#f6d58a` | a tag that isn't a problem; a told row with something new |
| ember | `#2b0905` | text on coral and amber |

Each kind of reading has three: the **field** behind its chart, what **fills** it, and its **bright** end (and its label's text).

| Kind | field | fill | bright |
|---|---|---|---|
| CPU | `#1c3f94` | `#2f6be0` | `#86c5ff` |
| Memory | `#4a2a86` | `#7b4fd0` | `#d0b3ff` |
| Network | `#0c5752` | `#149384` | `#7ff0d4` |
| Disk | `#7a3217` | `#c9602b` | `#ffc08a` |
| Tokens | `#3f5a14` | `#6f9a20` | `#d3f07a` |
| Seen | `#3a3f52` | `#667091` | `#c9d2ea` |
| Claude | `#8a4029` | `#cb6544` | `#ffc2a8` |
| OpenAI | `#4a4a4e` | `#85858a` | `#f4f4f4` |
| Google | `#1d4a9e` | `#3d7cec` | `#a8cbff` |
| OpenRouter | `#3a3c9a` | `#6467f2` | `#c3c4ff` |

Roles in text: Ink white, Soft soft, Faint `mix(ground, soft, .7)`, Link `#86c5ff`, Good `#7ff0d4`, Warn amber, Bad pale. On cream, all text is ground, and what's quiet is tan.

## The pages across the top, and along a phone's bottom

A row of *panel*. Names in *idle*, 3 columns apart (1 under 100 columns), the first at column 2 (1). The page you're on is a cream block, 2 columns (1) wider than its name on each side, with the name in ground, bold. Nothing on it shows that something is wrong. At the right `harbor  01:14` in *idle*, or a running action in cream, bold.

On a phone: three rows of *panel*, the names in the middle one in *idle*, bold. The menu is a tab like the others. What's left of the width goes round all five evenly; where there isn't a column for each, the longest names are cut. The page you're on is a cream block, all of it, in the place it has anyway.

## Charts

A **tile**: at the left a label, `min(20, half)` columns wide (18 on a phone), in `mix(field, black, .3)`; then the chart on *field*, to the end of the tile. Tiles touch, with no gap between or under them, over the whole width.

In the label, from column 2:

- the name in *bright*, bold, on row 1 (row 0 when the tile is under 5 rows), and at its right end the key of its page (`›` on a phone), on Overview only;
- the figure in **big digits**, 3 rows tall, white, on the row under it (one further down at 9 rows or more), with its unit in plain bold white after it;
- the note in *bright*, 4 rows under the top of the figure, when the tile is 7 rows or more. Where it doesn't fit and has two halves ("avg 5.7% · high 13% 23:20"), they're a row each.

A reading past its warning has an amber label, past its problem line a coral one, with all its text in ember.

The chart is a filled area to an eighth of a cell, with two shades a cell. Colour by height p (0 bottom, 1 top of the tile) in a column that reaches `top`: `mix(field, mix(fill, bright, max(0, p − .25) × 1.1), .55 + .45 × p/top)`. So it's deep at its foot and brighter the higher it goes. Columns past the warning line are amber all the way, past the problem line coral. Errors in a log's chart are a second area, coral, on top. The columns come from `Chart.Columns`, which knows about the last one of a live chart.

Times are white, on the chart's last row, over the picture. The needle of the moment is one column, the cell's own colours mixed .65 with white.

| | Rows |
|---|---|
| Overview | first row of tiles: CPU 62% wide, Memory the rest, 9 rows (short: 5). Second: Network and Drive, half each, 9 rows (short: 5). A phone: four tiles of 5 rows (short: 4), times only on the last |
| Other pages | one chart: the whole width; two: half each, or 62% and the rest if the second has bars. 10 rows, Logs and short 7. All with bars: as wide as each other. A phone: 6 rows each, under each other; three with bars 9 rows |
| In details | under each other, 4 to 9 rows each, as there's room. Same tile |

**Bars in place of a timeline** (cores, where memory is, an agent's week): the whole tile is `mix(field, black, .45)`. Name in *bright*, bold, under an empty row, its note after it if there's room, and its figure, if it has one, at the right end in white, bold. One row a part: its name in *bright*, then a bar with *field* as its empty part and `mix(fill, bright, max(0, part − .4))` as its full part, to an eighth of a column, and the value at the right end, white, bold. The bars start in one column and end in another.

## Tiles

7 rows each (a phone 6, short 5), with nothing between them, over the whole width. The left part, 17 columns or 60% if that's less, and 40% of a wide one, is the colour mixed with black (.3, or .14 under dark text), and the rest is the colour itself. On the left the name, bold, and under an empty row (none on a phone) the CPU in big digits, with `%` after it and `CPU` in its last row. On the right how it is, and beside the digits a row each: memory, `↓`, `↑`, bold. A long name goes on over the right part, with how it is after it. What the memory is is said on all tiles or on none. While something is done to it, or that wasn't seen yet, the right part is the action's (*An action*), with what's being done and how far, and no figures. Where how it is doesn't fit, it says less: `up 19h` for `up 19h 47m`, `1 of 2` for `1 of 2 up`.

**The least a tile can be** (`TileWidth`) is room for `100%` in big digits (a phone: `10%`) beside `↓ 1023K/s`, 26 columns, or more if most names (8 in 10) need it to stand beside how it is, up to half as much again. How many go in a row follows from that: see [docs/behaviour.md](../../../docs/behaviour.md#services).

**A sum** (`All apps`, `System`) is the same tile on *raised*, white text, so it stands back behind the apps.

**The colours**: 108 round the OKLCH circle in turns of three tones (lightness .43 with chroma .115, .71 with .12, .51 with .13), without those too near amber, coral or cream. Text is white or ground, whichever has more contrast; what's quiet is that mixed .1 (dark: .05) with the colour. All of it has a contrast of 4.5 or more (`TestTilesRead`).

A warning has an amber left part and a problem a coral one, with ember text, as a reading has. Selected: all of it is cream, the left part a shade darker, with ground as its text.

## What needs you

On Overview and on the page it's about, the same. A block each, from edge to edge like the lists under it, with nothing between them. The first 5 columns are the darker part, `mix(level, black, .14)`, with the sign at column 2: `⚠` a warning, `✕` a problem. The rest is the colour of its level (amber, coral), every other one mixed .07 with black. Text in ember from column 7: name bold; what's wrong; more about it in a column after the longest of those, where 12 columns are left for it. One or two are 3 rows tall, with the text in the middle; more of them, or a short screen, 1. On a phone the name wraps, what's wrong and more about it wrap under it (`Need.Lines`), and the block is as tall as that takes, with the sign on its first row of text. **Selected**: all but the sign's part is cream, with ground and tan, like everything that's selected, and `⏎ open` is at the right end. It was ember between two rows of amber once, which the owner found wrong.

Selected: the row is *ember*, its text its level's colour mixed .6 with white, and `⏎ open` at the right end.

## Titles

A section's title is cream and bold, at column 2, with an empty row above it. No line, no mark. The page's title and its note are the same, and go on over a second row where they don't fit. At the right end of that row, 2 columns in, is what the graphs show (`Moment.Range`: *Live*, *Last 12 hours*) in *soft*. A page with graphs and no note has the row for that alone.

## Sections

On Settings: a block for each, over the whole width, in rows that are all full (`SectionRows`). **Only the name is on its colour** (the owner: "we have to make the section blocks look more clean"), at column 2, bold, in white or ground, whichever reads better. How things are in it is a row like the others (`Line.Said`).

- **Beside**, where two of them fit (100 columns with the names there are): the block is the longest name + 3 wide, as tall as the most rows in that row of sections, and 2 more (none on a short screen). Right of it, on *even* and *odd* in turns like a chessboard, the rows from 2 columns in: names in *idle*, and what they are from the longest name + 1 on, 14 columns. Of what a tile has to spare the block gets a sixth, and so does the room between names and values.
- **Over**, where they don't, and on a phone: the name on a band, and its rows under it on *even* and *odd* in turns. The values start in the middle. On a phone there's an empty row between two.
- **Selected**: the block is *cream* with the name in its colour (`lit`), and all of the rest is *raised*, with names in white and coloured values bold.

An open section has its colour in the head of the popup, where other details have *raised*.

## Tables

Right under the title's row, which also holds the column names and the note in *soft*. Rows take turns between *even* and *odd*. From the left:

| | Desktop | Phone |
|---|---|---|
| name, white, bold, at column 2 | 22 columns; 6 more at a time, up to a quarter of the width, when the longest name in any of the page's tables needs it, so that they line up | the longest name + 4, from 14 to 18 |
| the amounts, half each, 2 columns between (phone 1) | what's left, less 2; from 100 columns 55% of that, as if every table had a side | what's left, less 1 |
| side or tag | the longest in any of the page's tables + 2, from 16 to 24; none when no row has one | none |
| more about it, in *soft* | from 100 columns, when a row has any: the rest | none |

An **amount** is its figure, white and bold, and after 1 column a thin line as long as its part of what's left, to half a column (`━`, and `╸` for the last half; at least that if it isn't nothing), in `mix(fill, bright, .7 × part)`. Nothing is drawn behind it or after it. Figures are in a column of their own, as wide as the widest, and at least 6: they end under each other, and lines start under each other. Where one is longer than 10 they're phrases ("90% of 5 hours"), and start under each other. A column's name stands over the figures the same way. Nothing at all ("0.0%") is *soft*, not bold, with no line. With under 3 columns for it there's no line either. A failure in place of an amount is *pale*, bold, with no line. A *Wide* row has the place of both. The owner chose this of five, over bars that filled their row: an empty bar was as loud as a full one, and figures stood across its edge (`TestLinesAreAmounts`).

A **told** row has its text where the figures start, in *idle*; *straw* if it's something new. Its side text is in the side column where others have amounts or there's more about them, also in a table that only tells, from 100 columns on, if what it tells leaves room for that in every row. Otherwise it's at the right end (`TestTablesLineUp`).

A table without a title, a note and column names starts with its rows.

In a table that's **noted** (an open section of Settings) the text has 23 columns, and the rest is for the note, in *soft*. What has no note has all of it.

**What `←` `→` change** has `<` and `>` around its value while it's lit, a cell between: bold, in the CPU's *fill*, a blue that stands out on cream, with nothing behind them (the owner's rule). One that can't go further is nearly cream. They're in cells that are empty otherwise, so nothing moves: the line of an amount starts two cells later in such rows. Where a long name leaves one cell, `<` is right before the value.

The tag is pale for a problem, straw for anything else; side text is soft.

| Row | Background | Name |
|---|---|---|
| calm | even, odd | white |
| warning | even, odd | amber |
| problem | *rust* | white |
| selected | *cream* | ground |

What a setting is (`Line.Tone`) is the colour of its value: mint for on, coral for off, lilac (`#cdb0ff`) for a value of your own, soft for not set. On cream these colours, a tag's and a level's stay, bold, and darker until they read (`lit(c)`): green `#0a7436`, red `#cd091d`, violet `#873fd7`, amber `#9e510b`.

On a selected row the line is *fill* and the figure ground. What's more about it is in tan, in its column or, where there's none, in a second row of cream under it.

**Limits** (`limits`, `meter`): the agent's name; then, in columns of the same width, the figure (4 columns, right-aligned, white, bold), after 1 column a line of `━` as long as its part, in `mix(fill, bright, .25)` of the agent's colour, on a track of `━` in `mix(row, soft, .3)` that's the whole limit, and in *soft* when it starts over. From a warning on, line and figure are amber, then coral and pale. Columns' names are over them in *soft*. Selected: cream, the track `mix(cream, tan, .3)`. This is the one line with something behind it: a limit has an end, and other amounts don't.

## Overview's lower half

**Sections** are beside each other, 2 columns apart, as many as can be 39 columns wide (so 2 at 80, 3 at 121, 4 at 162), and the last one ends at the screen's edge: the rankings, *Last 24 hours*, and *Worth knowing* in the columns that are left. What's empty says so in *soft*, over as many rows as it needs.

**Who was behind it**: a ranking each. A title ("CPU", "CPU at 18:45"), then rows as in a table with one amount. Names of things that are down are pale.

**Last 24 hours** (or *Last 7 days*: `Overview.Lately`): rows with the time in *soft* at column 2 and what happened at column 9 (13 for the week, whose times have the day: `EventsAt`). The event at the moment is on *raised*, bold. **Worth knowing**: rows in as many columns as it got, name left, what there is to say at the right end.

## A log line

The times are in a **gutter**, 12 columns wide (phone 9), and that's where a line's level is: a solid block is found at a glance while the text stays easy to read. Text starts a column after it, on ground, without taking turns. A source, where a log has several, is 11 columns (17 from 120 columns on, phone 7) before the text, bold.

| | Gutter | Time (column 2) | Source | Text |
|---|---|---|---|---|
| plain | even | soft | idle | white |
| warning | *amber* | ember, bold | amber | straw |
| problem | *coral* | ember, bold | pale | pale |
| selected | cream, or its level | tan, or ember | ground | ground, all on *cream* |

`×7` at the right end, in the text's colour, bold. What's filtered by is a cream block in the line (on the selected line the other way round). A day's name is a title. The fields after a message are *soft*. A phone's buttons over the lines are *raised*, the one that's on cream.

## Cards and details

What's on them, and in what order: [docs/behaviour.md](../../../docs/behaviour.md#what-opens).

**The popup** is on *panel*, over the page mixed .72 with ground; a card is 66 columns wide, details 100. From the top:

- The **head**: 4 rows in *raised*, amber or coral by its level. In the second, 4 columns in, the title in white, bold (ember on amber and coral), and at the right end `esc` **Close**, or **Back**; when that's lit it's a cream block. In the third how it is, not bold, but bold where it has a colour (`Word`): mint for what's fine or on, coral for off, lilac for a value of your own, each lighter until it reads, and `‹ 3 of 12 ›` at the right end. When short it's one row, with how it is after the title.
- On a card, its **readings** (`Design.Figures`): blocks that touch, in equal parts of the width, each the *field* of its kind, amber or coral by its level. The name in the second row in *bright*, bold, its note after it if there's room, and the figure in big digits in white, one row further down where it's 7 tall; ember on amber and coral.
- An empty row, then what there is to say, 4 columns from both sides. Tables and links reach out 2 columns further on both sides with their bands, so that their names are under everything else's.
- An empty row, then the **choices**, as far out as those bands, a row each, taking turns between *foot* and `mix(panel, foot, .55)`, with an empty row between two groups and one under them. The letter in *soft*, bold; the name in white, bold; what comes of it in *soft*, from column 25; and *suggested* or *now* after it in mint, bold. The first column is a solid edge: mint for what's called for, amber for careful, coral for drastic; an option of a setting has mint for on and coral for off, there and on its name. The one that's lit is cream with ground, and keeps its colours.

Charts are tiles. Fact names are in *soft*, up to 16 columns, values white; from 70 columns they're in two columns of the same width, and what's too long for one has the whole row. The log's title is cream, its lines on *ground*. The scrollbar is the right half of the popup's last column.

**On a phone** the head is 4 rows (2 under 20 rows), with the title and the state on rows of their own and `✕` at the right. All of it is on ground. Charts run from edge to edge, and touch the head if nothing is said before them, as a card's readings do (`TestPhoneChartsTouchTheHead`). Choices are blocks with a column of ground at both sides, 3 rows tall or 2 (from half a row to half a row, `▀`), with the text in the middle, on *raised* and `mix(raised, panel, .35)` in turns, without letters, what comes of it at the right end or, if it's too long for that, under the name. The way out is a block of *raised*, 3 rows (1 when under 20), over the tabs and under an empty row; the lit one is cream.

## An action

What's on its screen, and the bar: [docs/behaviour.md](../../../docs/behaviour.md#actions). Blocks draws the surfaces (`Design.Act`, `Design.Step`):

- **The head, the bar and the right part of a tile.** A question is on *raised*, white and *idle*. Under way it's a block that fills up: `#0f6b60` on `#0a403d`, white, with `#c9fff0` for what only tells. Over, it's one colour: mint with pine, amber or coral with ember.
- **A step** is a block, its first 6 columns (a phone 5) mixed with black .2. To come: *even* and *odd* in turns, *idle*, with what it does in *soft*. Done: `mix(#0c5752, panel, .55)`, white, its `✓` mint. **The one it's on is solid mint with pine**, and one that failed solid coral with ember.

## The phone's menu

Rows like a table's, 4 tall or less where they don't fit, taking turns between *even* and *odd*: the name in white, bold, at column 2, its figure at the right end, white, bold, and under it what there is to say in *soft*. The selected one is a block of cream with ground and tan.

## Different from the reference

Found while building Overview with real data. These hold, not the reference:

- The block of what needs you has each item's own colour; the reference had it all in coral, so warnings looked like problems.
- Tiles on Overview are 9 rows, not 10 and 7: the name needs an empty row over it, also in the second row.
- Nothing is over Overview's charts: the owner wants those first.
- The log has a chart and a gutter; the reference had chips like a second row of pages, and whole lines in rust.
- A phone's menu is plain rows; the reference had a chart behind each.
- A phone's menu is a tab like the others, with no sign, and no wider than it needs.
- Details are never beside the list: the owner didn't want them there. Lists have the whole width, with a column for more about each row.
- The head of calm details is *raised*, not cream: cream is what's selected, and under a cream head a lit row was lost.
- There's a title on Overview, under its charts ("One problem and two warnings."), and *Worth knowing* at its end.
- The label turns amber or coral when its reading is bad.
- In a tile of bars, a part that's at its warning or problem line is amber or coral.
- Amounts in lists are figures with a line; the reference had bars over the whole row.
- A told row may have a side text too, at its right end.
- The scrollbar is half a column, the page's colours mixed .2 with white, not .4: the reference's was too strong.

## Don't

Don't put a line, a border or a box around anything: a line is only ever an amount, after its figure. Don't use a colour that isn't an amount, a level or a kind to make something "nicer". Don't put space between tiles. Don't use half-blocks at corners. Don't make more than one thing on the page cream, but for titles and the page you're on. Don't cram: text needs its two columns from an edge, and a page's first line its empty row.
