# How it behaves

What's on each page, where it goes, and what keys and taps do. It's the same in every design. Where the app's made-up figures appear below (photos, 512M…) they're the reference's.

It's built, in `internal/tui` and the frame in `internal/design`, but for what's marked *(stage 6)*: that needs something recorded or read that isn't yet. The rules behind it, each with its test, are in [docs/design.md](../design.md).

## Sizes

| | Columns | Layout |
|---|---|---|
| **Phone** | under 76 | One column. Pages along the bottom, 4 rows tall (3 when short). No hints. Details, questions and the menu are full pages |
| **Desktop** | 76 and up | Pages in the top row, hints in the last. Lists over the whole width, details and questions in a popup |

**Short** is under 32 rows: charts are smaller and scroll away with the page, and the empty rows round them go. Otherwise charts stay in sight above a list that scrolls, if they leave it a third of the page.

**Empty rows**, where the screen isn't short: one over a page's first line or charts; one over its note, which on Overview is the title, and one over what needs you; on Logs one over and under the line between the chart and the log. A table has one over its title at every size. Text stays two columns from both edges, so also from the scrollbar.

These numbers are in `frame.go`. (The reference has phones under 72; ten names need 76.)

Everything must fit from 30×10 to 200×60 without a line too wide or too many (there are tests). Rows of the screen on anything but a phone: 0 is the pages, the last is the hints, the page is what's between. On a phone the page is everything but the last four, or three when short.

## The pages

| Key | ID | Name | On a phone | Time |
|---|---|---|---|---|
| `1` | `now` | Overview | tab | day |
| `2` | `cpu` | CPU | tab | day |
| `3` | `memory` | Memory | menu | day |
| `4` | `network` | Network | menu | day |
| `5` | `storage` | Storage | menu | week |
| `6` | `services` | Services | tab | day |
| `7` | `logs` | Logs | tab | its own: the time the log covers |
| `8` | `security` | Security | menu | day |
| `9` | `agents` | Agents | menu | none |
| `0` | `settings` | Settings | menu | none |

A page's name takes the colour of the worst thing on it that needs you (warning or problem), and is bold then. On a phone each of the four has a sign over its name (`⌂` Overview, `▣` CPU, `▦` Services, `▤` Logs; in `tabs`), and the menu is one more like them: `≡` over `Menu`, which does that for the pages behind it, with how many of them: `≡ 3`. On one of those pages its name is in place of `Menu`; with the menu open, `✕` over `Close`.

A page is **charts**, then at most one **note** (what matters, such as "Full on Tuesday at this pace, 30G is safe to free"; it wraps where it must), then **tables**. The first table is *Needs you* when something on the page does: the same items as on Overview, each opening the same details. Only Overview and Logs are more than that.

### What's in a table

A table has a title, a note at its right ("10, one down"), up to three column names, and rows. A row is one of two:

- **Measured**: a name, a main amount, a second amount (both with how much of the most that is), and one of a tag or a side text. Tags are for what needs doing and have a level: `down`, `new version`, `safe to free`. Side texts only tell: `up 9d`, `5.0G unused`.
- **Told**: a name and a text. For what isn't an amount.

Each row has a level, and may have a *sub* text: more about it, in a column of its own from 100 columns on, and else under the row while it's selected. Rows that add something ("+ Add a key") come last, with a `+`.

**Parts** are relative: the fullest bar in a column is the most anything has there, or 3% for CPU if that's more, so an idle server's bars aren't all full. An amount with a limit of its own (an agent's plan, an alert's threshold) is a part of that limit.

### Overview

1. **Four charts**: CPU, Memory, Network, Drive. 24 hours. Each leads to its page. **Nothing is ever over them** (the owner's rule).
2. **The title**, right under them ("One problem and two warnings.", "All is well."). When the main disk is full within two weeks at this pace, that's a line of its own under it, as a warning ("/ is full on Wednesday at this pace."), and the title of a server with nothing else is "Nothing needs you yet.". Away from now, the time and what happened then are in their place, in as many rows, so nothing moves.
3. **What needs you**, worst first: the name, what's wrong, more about it. Five at most, then one item for the rest. Nothing at all when all is well.
4. **Who was behind it** at that moment: the apps that used the most CPU. Memory and network beside it: *(stage 6)*.
5. **Today**: what happened, newest first.
6. **Worth knowing**: what isn't a warning, and which checks are fine.

### CPU

- Charts: CPU (note: `load 1.0 of 6`) and **Cores**, a chart of bars, one a core with its %. With more than 8 cores, the busiest 8 and "and 24 more, under 5%".
- *Processes*, busiest first: CPU, memory, what it's part of. Sub: its command line. The twenty busiest, then "N more", which opens all.

### Memory

- Charts: Memory (`of 11.5G`) and **Where it is**: apps, system, cache, free, swap.
- *Processes*, biggest first: memory, CPU, what it's part of.
- *Folders kept in memory*: `/tmp` and the like, when there's something in them.
- *(stage 6)* *Killed for running out*: who, when, and whether it hit its own limit or the server ran out. Only when there were any in the last week.

### Network

- Charts: In and Out, with the total of today.
- *Who uses it*: the containers that move the most: in, out. Once Docker has said it twice.
- *Sites*: how fast each answers, and the app it leads to. Note: `3 of 4 answer`.
- *The way in*: the tunnel with its connections, the addresses, the speed test.

### Storage

- Charts, a week: how full the main disk is (`73G of 98G`), and activity.
- Note: when it's full at this pace, by its weekday if that's within a week, and what's safe to free.
- *What takes it*: the biggest folders of the main disk, with their size and share. Each opens the folders in it.
- *Safe to free*: what can go without losing anything, with its size. Note: how much together.
- *Docker*: images, containers, volumes and build cache, with what's unused; each opens clean-up.
- *Other disks*, if there are any: how full each is.
- *Drive*: the space on the main disk with its file system, and what's read and written.

### Services

No charts; the rows have them in their details.

- *Apps* (by app: a Compose project is one row, and opens to its containers): CPU, memory. What's down first, then what has a new version, then by name. Tag or `up 9d`. Note: how many, and how many are in trouble.
- *Not started*: folders in `apps_dir` with a compose file and nothing running.
- *System services*: memory, and `up 9d`, for units that are the server's own work; what failed first. Note: `none failed`.
- *Enabled, not running*, if there are any.
- *Scheduled jobs*: timers and cron, by when they run next. Its schedule in words is in its details.

### Logs

**One log at a time**, oldest at the top, following the newest. It opens on opsie's own: what was done from it, and what came of it. Everything merged into one list comes in *(stage 6)*, step 6.4. Like every page: a chart, then what it's about.

- **Chart**: when the lines that are there were written, with the errors among them. Its name is the log's, its figure how many errors, its note `in 1000 lines`. With a filter it counts only lines with that; with only errors listed it still counts all. The needle is at the selected line; `←` `→` and a tap on it go to what was written then.
- **A line between**: which lines these are ("What it wrote", "What was done from opsie", "Only errors", "Lines with “job”"), and at the right `following the newest` or `line 581 of 591`. On a phone, which has no hints, buttons in its place: `Logs`, `Errors`, `Filter` (or what's filtered by), and `Newest` when it isn't following.
- **The lines**: the time (`23:59:06`, `23:59` on a phone) and what. A time that's the same as the one over it isn't said again, so what was written together reads as one. Days have their name over them, with an empty row before it, and can't be selected. The same thing again and again is one line with how many: `×7`. A time the program writes itself isn't said twice. What's filtered by is marked in them.
- **JSON** is written out: the message, then its other fields as `name=value`, quieter, those that are the same on every line (`service`, `pid`…) last. Its own level counts, and not the words in it.
- **While it follows, no line is lit** and each is one row. `enter`, `↑`, a tap or `e` lights one, which is then whole, over as many rows as it needs. `enter` again opens what it's about: the action with its steps, or whatever wrote it. `G` follows again.
- **`/` types in the hints**, right where `/ filter` is; on a phone where the buttons are. `enter` keeps it, and the hint says what it is; `esc` clears it.
- **`s`** opens the list of logs, as details: opsie's own, the containers (those in trouble first), the services (failed first), each with how it is, and the one that's open lit.

### Security

- Chart: failed logins, with the day's count. Note: `Nobody got in but with a key listed here`, or who did with something else.
- *Who's trying*: the busiest addresses, with their tries today, when last, and as whom. Note: how many more there are.
- *Who got in*: sessions open now, then the day's logins.
- *Keys*: each key that can log in, and when it was last used. "+ Add a key".
- *Protection*: firewall, password login, root login, sudo, fail2ban.
- *Open ports*: what listens, and who can reach it. Then "+ Open a port" if there's a firewall opsie manages.
- *Firewall rules*, with "+ Block an address".

### Agents

- Charts, a week: tokens a day of the two used the most, as bars, one a day. The page has no time to move through.
- Note: a limit that's nearly used up.
- *Limits*: one wide amount (`91% of week`), and when it starts over.
- *This week*: tokens and the model used the most.
- *Money*: OpenRouter, DeepSeek, this month. "+ Add a key".

### Settings

No charts and no time. A short list of **sections**, each with how things are in it and, as its sub text, what's in it. Opening one shows its tables in the details; a setting opens in their place, and `esc` goes back to the section, to that row. A section takes the colour of the worst thing in it.

| | Section | Says | Holds |
|---|---|---|---|
| *Look after it* | Updates | `2 updates` | opsie's version, the apps with a newer image, Debian's packages, when the lists were checked, what installs on its own, services that still run old code |
| | Backups | `1 of 13 apps, the last 1d 16h ago` | each app's last one, backing up or restoring everything; *Schedule*; *Off-server copies* |
| | This server | `up 9d` | restart or shut down, the clock |
| *Keep watch* | Alerts | `sent to ntfy` | *Alert me when*: the thresholds as amounts, with how it is now, where `-` and `+` change the lit one by 1% (load by 0.1), never a warning past its problem; *Where alerts go* |
| | Checks | `every 30 seconds, also while opsie is closed` | background checks, how often; *Sites*; *Images* |
| *Set up* | Apps and Docker | `~/apps` | the apps' folder; ports public on purpose |
| | Agents | `Claude, OpenRouter` | accounts, and when spending is low |
| | MCP server | `on` | remote access, what agents may do |
| | opsie | `blocks` | the design, the summary at login, actions taken, the keys, quit |

Names and values, with `default` at the right of what you haven't changed. It's in `sections.go`. Find has each section, also by the titles in it.

## The time machine

Overview and the pages with a time have a moment, shared by all day pages; the week pages share another.

- `←` `→` move it two steps. A day is 288 steps of five minutes, a week 336 of half an hour. A tap on a chart goes there.
- `[` `]` go to the event before and after.
- Away from now there's a line: `At 18:45  chat held the CPU over 60%` … `esc back to now`. Charts have a needle at the moment; their figures are of that moment.
- **What's recorded is shown as it was**: charts, what apps used, sites' answers, agents' limits, the log. **What isn't is shown as it is now, and says so**: a table of things that have no history keeps its rows and its note becomes "as it is now". Don't invent the past, and don't hide the table.
- Opening an event goes to its time. Leaving a page, or `esc`, goes back to now.

## Keys

| Key | What |
|---|---|
| `1`…`9`, `0` | Go to a page. Works from an open item too. Not in a question or a text field |
| `↑` `↓` `k` `j` | Select. Through everything on the page in one order; stops at the ends |
| `pgup` `pgdn` `b` `f` `space` | 15 rows |
| `g` `G` | First, last |
| `←` `→`, `[` `]` | Time, events (on Logs: errors). Nothing on Settings. **With details open, `[` `]` go to those of the item before and after**, in the list they were opened from |
| `enter` | Open what's selected |
| `esc` | One step back: closes the question, then the item, then goes back to where you came from, then clears the filter, then goes to now. Never quits |
| `/` | Find: pages, things, actions and settings everywhere. **On Logs it filters the lines**, as that's what finding is there; Find itself is `ctrl+k` everywhere |
| `tab`, `shift+tab` | The next page, the one before |
| `l` | The log of what's selected, on Logs |
| `m` | On a phone, the menu |
| `r` | Check everything again |
| `?` | All the keys |
| `q` | Closes what's open; on a page, quits |
| Logs | `v` only errors, `e` `E` the next error and the one before, `s` another log, `o` opsie's own, `G` follow the newest |
| `-` `+` | Change the selected threshold |

`h` and `l` aren't left and right on a page: `l` is the log. There are no letters that belong to one page but Logs' (1.2.1 had `s`, `c`, `t` and `a`): what they did is an item, or in Find.

**Letters of actions** work once the item is open, never from the list: on a page `r`, `l` and `o` already mean something. (The reference lets letters through from the list. The app doesn't.)

Taps: a tap on a row opens it. On Logs the first selects and the second opens, as the line that's selected is the one shown whole. A tap on a button presses it. A tap beside a popup closes it. The wheel scrolls.

## What opens

Opening an item shows its **details**. What they hold is the same wherever they're shown, in this order:

1. The **head**: the title and how it is, on the colour of its level, `‹ 12 of 51 ›` when there are others to go to, and the way out: `esc Close` or `esc Back` (on a phone `✕`).
2. What it means, in a sentence or two, if there's something to say.
3. **Charts** of it, at the page's moment. Where there's history, the button `h` goes from a day to the last hour to 7 days. Its note has the average and the highest.
4. **Facts**: name and value. One that opens something is in the link's colour, and `↑` `↓` reach it like a row. One a row where there are under 70 columns, beside each other otherwise.
5. The rest of its text, then tables as on a page whose rows open (a section of Settings), and links to other things.
6. **It last wrote**: its last lines of log, up to 8. `It wrote by 18:45` away from now.
7. **Buttons**, at the bottom on a band of their own, always in sight; what's between scrolls. With no buttons there's no band.

| | Where |
|---|---|
| Desktop | A popup over the dimmed page, the same on every page: 100 columns wide, or what there is less 12 (less 4 under 100 columns), as tall as it needs to be up to all but two rows at each end (short: one), and a third of what's left over it. The hints stay bright: they're the keys that work in it |
| Phone | A full page, with the tabs along the bottom |

An item of Overview goes to **its own page with it open**; `esc` comes back to Overview, to the item, at the same time of day. The same goes for any link from one page to another. A link in details to something of the same page opens in their place, and `esc` goes back a step.

**The next one**: `[` and `]`, or a tap on `‹` and `›` round `12 of 51` in the head, go straight to the details of the item before or after: of the page under them, or of the details they were opened from (a section's settings). They stop at the ends, and leave out what only does something ("+ Add a key") or only moves the page (an event). Closing lands on the last one shown. In `jump.go`.

**Buttons**: a letter and a name. `←` `→` choose, also `↑` `↓` from row to row, `enter` presses, the letter presses at once. On a phone they're 3 rows tall, two beside each other, the last one over the whole width if it's alone, no letters, and the last is always `Close` (or `Back`). In a popup that one is in the head, where `tab`, `→` and `↑` from the buttons reach it, and it's lit when there's nothing else to do.

**Scrolling** inside details: `↑` `↓` scroll when there's more to see, and reach the buttons at the end; `pgup` `pgdn` too, and where there's a list they move 15 rows along it. Coming back to a list, the row that was opened is lit. The buttons stay in sight.

## Questions

Anything that changes the server asks first, the same way everywhere:

- A popup, 60 columns, over everything else dimmed; on a phone a full page without the tabs, its buttons at the bottom.
- First row in the warning colour: `photos: raise limit to 1G?`.
- What it does and what it costs: "Restarts photos, allowed 1G of memory. The server has 7G to spare."
- `Cancel` and the action's own name. **Cancel is selected.** `enter` answers, `←` `→` choose, `esc` is Cancel. Letters don't answer. The action's button turns the warning colour when it's selected.
- Where there's a countdown or something to type first, it's in the same place.

## Running actions

Every action is a job with steps and a check at the end ([design.md](../design.md), "Every action is a job"). How that's shown:

- While it runs, the details it was asked from show its steps in the place of the facts, and leave out what it means and the charts: what it does, how long it has taken, the last line it printed.
- The pages' row says what runs (right end; on a phone, the row above the tabs), and what came of it until it's been seen.
- `esc` leaves it running.
- Logs keeps what it did, under opsie's own.

The owner finds the way 1.2.1 shows jobs "a usability nightmare" (issue 2 of the project) without saying yet what hurt. Carry over how jobs *work*, keep how they're *shown* simple, and ask before building more than this.

## The phone's menu

The pages that aren't tabs fill the screen, each with its name, its figure (`3.5G`), a few words (`of 11.5G`, or what needs you), and its day as the design draws it. `↑` `↓` and `enter`, or a tap. `m`, `esc` or `✕ Close` closes it.

## Words

Short, plain and exact, in sentences: "killed 3 times at its 512M limit", not "OOMKilled (3)". No exclamation marks. Say the number. Amounts as `3.5G`, `847K/s`, `1.9%`; times as `18:45`, `4m ago`, `Mon 19:00`.
