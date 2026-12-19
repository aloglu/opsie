# How it behaves

What's on each page, where it goes, and what keys and taps do. It's the same in every design. Where the app's made-up figures appear below (photos, 512M…) they're the reference's.

When this is built, it replaces the rules in [docs/design.md](../design.md) that describe the classic look; rules there about how opsie acts (jobs, questions, snoozing, "an action says what came of it") stay in force. See the table in [PLAN.md](PLAN.md#docs-design-md).

## Sizes

| | Columns | Layout |
|---|---|---|
| **Phone** | under 76 | One column. Pages along the bottom, 3 rows tall. No hints. Details, questions and the menu are full pages |
| **Small** | 76 to 103 | Pages in the top row, hints in the last. Details are a popup |
| **Wide** | 104 and up | As small, with details beside the list: the list is 64 columns, then one empty column, then the details. Not on Overview and Logs, which use the whole width, and where details are a popup |

**Short** is under 32 rows: charts are smaller, and scroll away with the page. Otherwise charts stay in sight above a list that scrolls. On Logs, and where details are beside the list, they always stay in sight, or aren't drawn when they'd take more than two thirds of the page (Logs: under 12 rows).

These numbers are in `frame.go`. (The reference has phones under 72; ten names need 76.)

Everything must fit from 30×10 to 200×60 without a line too wide or too many (there are tests). Rows of the screen on anything but a phone: 0 is the pages, the last is the hints, the page is what's between. On a phone the page is everything but the last three.

## The pages

| Key | ID | Name | On a phone | Time |
|---|---|---|---|---|
| `1` | `now` | Overview | tab | day |
| `2` | `cpu` | CPU | tab | day |
| `3` | `memory` | Memory | menu | day |
| `4` | `network` | Network | menu | day |
| `5` | `storage` | Storage | menu | week |
| `6` | `services` | Services | tab | day |
| `7` | `logs` | Logs | tab | day |
| `8` | `security` | Security | menu | day |
| `9` | `agents` | Agents | menu | week |
| `0` | `settings` | Settings | menu | none |

A page's name takes the colour of the worst thing on it that needs you (warning or problem), and is bold then. On a phone "≡ Menu" does it for the pages behind it, with how many of them: `≡ Menu 3`. On one of those pages it's `≡ Network`, as the page you're on; with the menu open, `✕ Close`.

A page is **charts**, then at most one **note** (a line that says what matters, such as "full on Tuesday at this pace, 30G is safe to free"), then **tables**. Only Overview and Logs are more than that.

### What's in a table

A table has a title, a note at its right ("10, one down"), up to three column names, and rows. A row is one of two:

- **Measured**: a name, a main amount, a second amount (both with how much of the most that is), and one of a tag or a side text. Tags are for what needs doing and have a level: `down`, `new version`, `safe to free`. Side texts only tell: `up 9d`, `5.0G unused`.
- **Told**: a name and a text. For what isn't an amount.

Each row has a level, and may have a *sub* text: more about it, shown under the row while it's selected, but not where its details are in view beside the list. Rows that add something ("+ Add a key") come last, with a `+`.

**Parts** are relative: the fullest bar in a column is the most anything has there, or 3% for CPU if that's more, so an idle server's bars aren't all full. An amount with a limit of its own (an agent's plan, an alert's threshold) is a part of that limit.

### Overview

1. **The title** ("One problem and two warnings.") and, away from now, the time and what happened then.
2. **What needs you**, worst first: the name, what's wrong, more about it. Five at most, then one item for the rest. Nothing at all when all is well.
3. **Four charts**: CPU, Memory, Network, Drive. 24 hours. Each leads to its page.
4. **Who was behind it** at that moment: the five that used the most CPU, memory and network (four on a phone).
5. **Today**: what happened, newest first.
6. **Worth knowing**: what isn't a warning, and which checks are fine.

### CPU

- Charts: CPU (note: `load 1.0 of 6`) and **Cores**, a chart of bars, one a core with its %. With more than 8 cores, the busiest 8 and "and 24 more, under 5%".
- *Processes*, busiest first: CPU, memory, what it's part of. Sub: its command line. The twenty busiest, then "N more", which opens all.

### Memory

- Charts: Memory (`of 11.5G`) and **Where it is**: apps, system, cache, free, swap.
- *Processes*, biggest first: memory, CPU, what it's part of.
- *Killed for running out*: who, when, and whether it hit its own limit or the server ran out. Only when there were any in the last week.

### Network

- Charts: In and Out, with the total of today.
- *Who uses it*: in, CPU. The six busiest.
- *Sites*: answers in, today's traffic where known. Note: `6 of 7 answer`.
- *Open ports*: who can reach it. Then "+ Open a port" if there's a firewall opsie manages.
- *The way in*: the tunnel, the addresses, DNS, the speed test.

### Storage

- Charts, a week: how full the main disk is (`73G of 98G`), and activity.
- Note: when it's full at this pace, and what's safe to free.
- *What takes it*: size, growth this week. Tag `safe to free`.
- *Other disks*, if there are any: how full each is.
- *Drive*: health, file system, and where the backups are (leads to Settings).

### Services

No charts; the rows have them in their details.

- *Containers* (by app: a Compose project is one row, and opens to its containers): CPU, memory. What's down first, then what has a new version, then by name. Tag or `up 9d`.
- *System services*: the same, for units that are the server's own work (what the System page shows today). Note: `none failed`.
- *Scheduled jobs*: timers and cron, by when they run next.
- *Docker*: images, volumes and build cache, what's unused, and clean-up.

### Logs

Every log in one list, oldest at the top, following the newest: what containers and units wrote, and what opsie did (`opsie`).

- Chart: lines over the day, with errors as a second area in the problem colour. Its figure is how many lines are shown.
- A row of **chips**: `All`, the source if one is chosen, `Errors`, `opsie's own`; and at its right `/ filter`, what's typed, `following`, or `at 18:45`.
- A line is the time (`23:59:06`, `23:59` on a phone), who wrote it (7 columns), and what. Errors and warnings are marked by the design. The selected line is shown whole, over as many rows as it needs. The same thing again and again is one line with how many: `×7`.
- Selecting a line moves the page's time to it. Moving the time goes to the first line of that time.

### Security

- Chart: failed logins, with today's count. Note: `nobody got in but you`, or who did.
- *Who's trying*: tries today, when last, as whom.
- *Who got in*: sessions open now, then logins.
- *Keys*: each key that can log in, and when it was last used. "+ Add a key".
- *Protection*: firewall, password login, root login, blocked addresses, and the checks there are now (what's exposed, certificates…).

### Agents

- Charts, a week: tokens an hour of the two used the most.
- Note: a limit that's nearly used up.
- *Limits*: one wide amount (`91% of week`), and when it starts over.
- *This week*: tokens and the model used the most.
- *Money*: OpenRouter, DeepSeek, this month. "+ Add a key".

### Settings

No charts and no time. Sections: **Updates** (what has a new version; Debian's packages; opsie itself; what's done without asking), **Backups** (each app's last backup and whether there's a copy elsewhere; the schedule; where copies go; keys; moving to another server), **Alert me when** (thresholds as amounts, which `-` and `+` change), then the rest of the settings under the sections they have today, and **opsie** (where alerts go, quiet hours, history, the MCP server, the design, keys, version).

## The time machine

Overview and the pages with a time have a moment, shared by all day pages; the week pages share another.

- `←` `→` move it two steps (a day is 288 steps of five minutes; a week page has as many columns as its recording). A tap on a chart goes there.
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
| `←` `→`, `[` `]` | Time, events. Nothing on Settings |
| `enter` | Open what's selected |
| `esc` | One step back: closes the question, then the item, then goes back to where you came from, then clears the filter, then goes to now. Never quits |
| `/` | Find: pages, things, actions and settings everywhere. **On Logs it filters the lines**, as that's what finding is there; Find itself is `ctrl+k` everywhere |
| `l` | The log of what's selected, on Logs |
| `m` | On a phone, the menu |
| `r` | Check everything again |
| `?` | All the keys |
| `q` | Closes what's open; on a page, quits |
| Logs | `v` only errors, `e` `E` the next and last error, `o` only opsie's own |
| `-` `+` | Change the selected threshold |

The exception for `/` on Logs needs its own line and test under Exceptions in `docs/design.md`.

**Letters of actions** work once the item is open, never from the list: on a page `r`, `l` and `o` already mean something. Beside the list the buttons are in view without the item being open; `enter` or a tap gives them the keys. (The reference lets letters through from the list. The app doesn't.)

Taps: the first tap on a row selects it, the second opens it; on a phone the first opens. A tap on a button presses it. A tap beside a popup closes it. The wheel scrolls.

## What opens

Opening an item shows its **details**. What they hold is the same wherever they're shown, in this order:

1. The **strip**: the title and how it is, on the colour of its level. In a popup or on a phone, also `✕` (`esc ✕`).
2. What it means, in a sentence or two, if there's something to say.
3. **Charts** of it, at the page's moment.
4. **Facts**: name and value. One a row where there are under 70 columns, beside each other otherwise.
5. The rest of its text, and links to other things.
6. **It last wrote**: its last lines of log, up to 8. `It wrote by 18:45` away from now.
7. **Buttons**, at the bottom, always in sight; what's between scrolls.

| | Where |
|---|---|
| Wide, pages with tables | Beside the list, for whatever is selected. `enter` moves the keys there: the row's highlight dims, the first button lights up. `esc` moves them back |
| Small, and Overview and Logs | A popup over the dimmed page: width min(92, columns − 4), as tall as it needs to be, at most all but the first and last two rows |
| Phone | A full page, with the tabs along the bottom |

An item of Overview goes to **its own page with it open**; `esc` comes back to Overview, to the item, at the same time of day. The same goes for any link from one page to another.

Details beside the list are loaded once the selection has stayed for about 200 ms, so holding `↓` doesn't start twenty lookups.

**Buttons**: a letter and a name. `←` `→` choose, also `↑` `↓` from row to row, `enter` presses, the letter presses at once. On a phone they're 3 rows tall, two beside each other, the last one over the whole width if it's alone, no letters, and the last is always `Close` (or `Back`).

**Scrolling** inside details: `↑` `↓` scroll when there's more to see, and reach the buttons at the end; `pgup` `pgdn` too. The buttons stay in sight.

## Questions

Anything that changes the server asks first, the same way everywhere:

- A popup, 60 columns, over everything else dimmed; on a phone a full page without the tabs, its buttons at the bottom.
- First row in the warning colour: `photos: raise limit to 1G?`.
- What it does and what it costs: "Restarts photos, allowed 1G of memory. The server has 7G to spare."
- `Cancel` and the action's own name. **Cancel is selected.** `enter` answers, `←` `→` choose, `esc` is Cancel. Letters don't answer. The action's button turns the warning colour when it's selected.
- Where there's a countdown or something to type first, it's in the same place.

## Running actions

Every action is a job with steps and a check at the end ([design.md](../design.md), "Every action is a job"). How that's shown:

- While it runs, the details it was asked from show its steps in the place of the facts: what it does, how long it has taken, the last line it printed.
- The pages' row says what runs (right end; on a phone, the row above the tabs), and what came of it until it's been seen.
- `esc` leaves it running.
- Logs keeps what it did, as lines of `opsie`.

The owner finds the way 1.2.1 shows jobs "a usability nightmare" (issue 2 of the project) without saying yet what hurt. Carry over how jobs *work*, keep how they're *shown* simple, and ask before building more than this.

## The phone's menu

The pages that aren't tabs fill the screen, each with its name, its figure (`3.5G`), a few words (`of 11.5G`, or what needs you), and its day as the design draws it. `↑` `↓` and `enter`, or a tap. `m`, `esc` or `✕ Close` closes it.

## Words

Short, plain and exact, in sentences: "killed 3 times at its 512M limit", not "OOMKilled (3)". No exclamation marks. Say the number. Amounts as `3.5G`, `847K/s`, `1.9%`; times as `18:45`, `4m ago`, `Mon 19:00`.
