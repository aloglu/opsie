# How it behaves

What's on each page, where it goes, and what keys and taps do. It's the same in every design. Where the app's made-up figures appear below (photos, 512M…) they're the reference's.

It's all built, in `internal/tui` and the frame in `internal/design`. The rules behind it, each with its test, are in [design.md](design.md).

## Sizes

| | Columns | Layout |
|---|---|---|
| **Phone** | under 76 | One column. Pages along the bottom, 3 rows tall. No hints. Details, questions and the menu are full pages |
| **Desktop** | 76 and up | Pages in the top row, hints in the last. Lists over the whole width, details and questions in a popup |

**Short** is under 32 rows: charts are smaller and scroll away with the page, and the empty rows round them go. Otherwise charts stay in sight above a list that scrolls, if they leave it a third of the page.

**Empty rows**, where the screen isn't short: one over a page's first line or charts; one over its note, which on Overview is the title, and one over what needs you; on Logs one over and under the line between the chart and the log. A table has one over its title at every size. Text stays two columns from both edges, so also from the scroll bar.

**The scroll bar** is only there while you scroll: it comes when a key or the wheel moved what's on the screen, and goes three seconds after the last time. It's over what's there, so nothing moves for it. It's the right half of the last column (`Canvas.thumb`), and what's behind the cells stays: a phone's terminal goes on with that into its margin. Opening a page, or a log that follows its newest line, doesn't show it (`View.Bar`, `internal/tui/scrollbar.go`, `TestScrollBarComesAndGoes`).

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
| `6` | `services` | Services | tab | none: it's live. The details have a day |
| `7` | `logs` | Logs | tab | its own: the time the log covers |
| `8` | `security` | Security | menu | day |
| `9` | `agents` | Agents | menu | none |
| `0` | `settings` | Settings | menu | none |

**A page's name never shows that something is wrong there** (the owner's rule): Overview says that (`TestTabsStayCalm`). On a phone the menu is one more tab, always called `Other`: it's lit while it's open or you're on one of the pages behind it. **Nothing in the row depends on what's open or lit**, so nothing moves or grows (`TestPhoneBarStaysPut`). No signs: the owner tried them and didn't want them.

A page is **charts**, then at most one **note**, then **what needs you** that the page is about, drawn as on Overview, then **tables**. The note is the one thing to know (what matters, such as "Full on Tuesday at this pace, 30G is safe to free"; it wraps where it must). Each of what needs you opens the same details as on Overview. Only Overview and Logs are more than that.

### What the graphs show

The owner chose these ranges: live, 1 hour, 12 hours, 24 hours, 7 days. `graphs` in `config.toml` (`live`, `1h`, `12h`, `24h`, `7d`), *Graph range* in Settings under Customize, and `h` (*range* in the hints, the owner's choice) on Overview, CPU, Memory, Network and Storage, in that order and round. One choice for all pages. It starts with **1 hour**: that's recorded, so no chart is empty when opsie opens.

- **Live**: the latest readings, a column each (`Chart.Rolling`), as many as fit, without times under them. A column is a beat of the refresh interval, also when a reading came late or two came close together (`TestBeats`). A tap on such a chart, or dragging along it, goes into the last hour, as `←` does; on its name, to its page.
- **The rest**: what's recorded. The last column is the reading now.
- **`Moment.Range`** says which it is ("Live", "Last 12 hours"), and a tap on it (`design.Range`) does what `h` does. It's at the right of the line under the charts. Pages without a note have that line for it alone, so nothing moves when you go through time. The only way to change it in passing on a phone.
- **Time**: `←`, `[`, an event or a tap goes into what's recorded. The page shows the shortest range that has the moment, from the chosen one on, and stays that wide until you're back at now. `←` on the first step goes to the next wider range. `esc`, or `→` on the last step, goes back to now and shows what's chosen again. Choosing live goes to now.
- **Over 7 days** the charts of the server have the whole week. What each app, service and site used is only kept for 24 hours: older than that, their tables say "Only kept for 24 hours."
- **In details** `h` has the same ranges, for those details only, and starts with the page's. The head says which: *details · last 24 hours*. An app's, a container's and a service's go live → 1h → 12h → 24h and round: opsie keeps what they use while it's open (`tape`), as long as a live chart is wide. A stretch nobody looked at isn't made up (`TestTapesHaveNoMadeUpReadings`). A site's start with 1h, as it's only visited now and then. Choosing live goes to now (`TestDetailsGoLive`).

The exceptions:

- **Storage**: *Used on /* is always a week, and what `←` `→` go through is that week. *Activity* is live, or of that week with any other choice, so `h` only goes between those two there.
- **Security** is always the last 24 hours.
- **Details of an app, a container, a service or a site** end at 24 hours. They have no live. If 7 days is chosen, they start with 24 hours.
- **A disk's details** start with 7 days, and have no live.
- **Without a recorded day** everything is live, and there's no `h`.

### What's in a table

A table has a title, a note at its right ("10, one down"), up to three column names, and rows. A row is one of two:

- **Measured**: a name, a main amount, a second amount (both with how much of the most that is), and one of a tag or a side text. Tags are for what needs doing and have a level: `down`, `update`, `safe to free`. Side texts only tell: `up 9d`, `5.0G unused`.
- **Told**: a name and a text. For what isn't an amount.

Each row has a level, and may have a *sub* text: more about it, in a column of its own from 100 columns on, and else under the row while it's selected. Rows that add something ("+ Add key") come last, with a `+`.

**A selected row keeps its colours**: names, values, tags and lines have the hue they had, darker or lighter where that's needed to read them on what's behind them now, with as much colour as there can be, and bold (`design.Readable`, `TestColorsStayOnWhatIsSelected`).

**Parts** are relative, in every list, Overview's too: the fullest in a column is the most anything has there, or 3% for CPU, 64M and 10K/s if that's more, so an idle server's aren't all full. An amount with a limit of its own (an agent's plan, an alert's threshold) is a part of that limit.

### Overview

1. **Four charts**: CPU, Memory, Network, Drive. Of [the range that's chosen](#what-the-graphs-show). Each leads to its page. **Nothing is ever over them** (the owner's rule).
2. **The title**, right under them ("One problem and two warnings.", "All is well."). When the main disk is full within two weeks at this pace, that's a line of its own under it, as a warning ("/ is full on Wednesday at this pace."), and the title of a server with nothing else is "Nothing needs you yet.". Away from now, the time and what happened then are in their place, in as many rows, so nothing moves.
3. **What needs you**, worst first: a sign of how bad it is, the name, what's wrong, more about it. Five at most, then one item for the rest. Nothing at all when all is well.
   - **Warnings that say the same of several things are one row** ("3 containers are open to the internet", and which), on Overview, on their page, in the list of the rest and, put off, in *Worth knowing*. `Result.Alike` says which are alike. The row is where the first of them would be. Its details have a link to each, and Snooze and Unsnooze for all of them. When only one is left, the row is that one's again. The title counts warnings, not rows, and so does "N more". Problems never share a row. In `alike.go`; `TestAlikeWarningsShareARow`, `TestSnoozingAlikeWarnings`.
   - **Apps that aren't backed up are one warning**, not one each: it's one thing to decide on. It counts Compose apps that aren't scheduled, have no backup from the last 30 days, and aren't in `backup.skip`. It opens to the apps, each leading to its backups, with *Schedule all* and *Don't warn* for all of them; each app's backups have *Don't warn* and *Warn again*. No alert is sent for it: nothing happened, there's something to set up (`TestAppsThatArentBackedUp`, `TestAppsWithoutBackups`).
   - **On a phone nothing of it is cut**: the name, and under it what's wrong, wrap onto as many rows as they take. More about it follows after ` · ` if all of that fits in three rows; if not, it's only in the details (`Need.Lines`, `TestPhoneCutsNothingThatNeedsYou`).
4. **Who was behind it** at that moment: three lists beside each other, *CPU by app*, *Memory by app* and *Network by app* (in and out together), six apps each, the most first. Now it's the last minute recorded; another moment is the most each reached in its five minutes. A row opens the app, here. Without a record it says why (*Not recorded yet.*). With the background checks off nothing will be, so the lists aren't there, and *Worth knowing* starts with *Background checks*, `off, so nothing is recorded`, which opens to turn them on (`TestNoDayNoTimeMachine`). `TestBehindItHasAll`.
5. **Last 24 hours**: what happened, newest first; with 7 days chosen, *Last 7 days*, with the day before the time. It has backups, what was done from opsie, what the checks found, the CPU being busy, and what the server itself keeps: its restarts ("The server was off for 4m"; under a minute only "The server restarted") and what apt installed. A restart or an update done from opsie is told once (`TestRestartsAreEvents`, `TestInstallsAreEvents`). Something killed for running out of memory is there as a warning; what's killed again within the hour is one line ("worker was killed for running out of memory, 2 times").
6. **Worth knowing**: what isn't a warning, and which checks are fine.

**4, 5 and 6 are sections beside each other**, as many as are wide enough in this design, all as wide as each other. *Worth knowing* takes the columns that are left in the last row, or a row of its own if none are, with its rows in as many columns. So there's no list as wide as the page while others aren't, at any width and with any number of them (`design.Sections`, `TestSections`, `TestOverviewLinesUp`). On a phone they're under each other.

### CPU

- Charts: CPU (note: `load 1.0 of 6`) and **Cores**, a chart of bars, one a core with its %. With more than 8 cores, the busiest 8 and "and 24 more, under 5%".
- *Processes*, busiest first: CPU, memory, what it's part of. Sub: its command line. The twenty busiest, then "N more", which opens all.

### Memory

- Charts: Memory (`of 11.5G`) and **Breakdown**: apps, system, cache, free, swap.
- *Processes*, biggest first: memory, CPU, what it's part of.
- *Out of memory*: the containers, services and programs of which Linux killed a process because there was no memory left, the last one first: how often and what was full (`3 times, 512M limit`, `its own limit`, `the server ran out`), and when last. Note: `in the last week`. It's there only when there were any, and not without admin access, as the kernel's log needs that. A row opens what it means, the container or service as a link, and each kill with the process and what it held, the last twenty (`TestKilledForRunningOut`).
- *Folders in memory*: `/tmp` and the like, when there's something in them.

### Network

- Charts: In and Out, with the total of today.
- *Containers*: the containers that move the most: in, out. Once Docker has said it twice.
  Away from now it's *Apps*: the apps that did, each in its busiest minute of the five, as that's what's recorded.
- *Sites*: how fast each answers, and the app it leads to. Note: `3 of 4 answer`. Away from now it's what the visits found then (`3 of 4 answered`): the worst of the five minutes, or the last one before, for as long as a visit counts (until the next is due and ten minutes more); else `not visited`. What else could be wrong with it, such as its app being stopped, is only known of now and isn't said then (`TestNetworkThen`). The site of an app that someone stopped (`Facts.RouteOff`) says `app stopped`, calm, and isn't counted: `all 3 answer · 1 stopped`. It isn't visited, nor a warning, so there's nothing to snooze. That of one that ended by itself says `app crashed`, or `app isn't running`, and is a problem (`TestSiteOfAStoppedApp`).
- A site's details have **its last day**, *Answers in*: the average and the highest, or how often it was down. Slow is in the warning's colour, and where it was down the chart is full height in the problem's, from the visit that found it so to the next (`Chart.Errors`). The figure is `down` while it is (`TestSiteChart`).
- *Connection*: the tunnel with its connections, the addresses, the speed test.

**The speed test has one popup**, before, during and after (`speedDetail`, `TestSpeedTestStaysInItsPopup`). It's a card with everything on it: latency, download and upload in the design's big figures (`Figures`), in the order they're measured, which go up as it measures, five times a second; then the server that answered, and *History*, the five before (20 are kept). While it runs, the head fills up like that of an action (`Detail.Stage`, `Test.Far`). Each direction ends when its time or its data is up, and it goes by the one that's closer, so it never jumps or goes back. Once it's over the head is that of an action that worked and says *finished*, for as long as the popup is open; opened later it says how long ago it was. It has no chart: nobody knows its time scale before (the owner, 2026-12-23). The one choice is `Run`, or `Stop` while it runs. It's an action, so it waits its turn and is in the bar, but it has no screen with steps (`homeOf`), and one that fails holds nothing back.

### Storage

- Charts, a week: how full the main disk is (`73G of 98G`), and activity.
- Note: when it's full at this pace, by its weekday if that's within a week, and what's safe to free.
- *Folders*: the biggest folders of the main disk, with their size and share. Each opens the folders in it.
- *Cleanup*: what can go without losing anything, with its size. Note: how much together.
- *Docker*: images, containers, volumes and build cache, with what's unused; each opens clean-up.
- *Other disks*, if there are any: how full each is.
- *Drive*: the space on the main disk with its file system, and what's read and written.

### Services

- **The apps** are at the top, in place of a chart. **How they look is the design's own** (the owner, 2026-12-20): Blocks has tiles, Ribbon a list of ribbons, Horizon a range of hills for each under one sky. What they say is the same, and so is what opens.
- **Tiles** (Blocks): one for each app (a Compose project is one, and opens to its containers), in rows that **all have the same number of them, whatever the width and however many there are** (below). Its name, how it is (`up 9d`, `update`, `crashed`, `stopped`, `down`), its CPU as the figure (100% is one core), its memory, and what comes in and goes out (`↓ ↑`), new with every reading. What's down first, then what has a new version, then by name.
- **A list** is a design whose `TileWidth` is the whole page. Then they're like any other list: no sums, the first is lit first, `↑` `↓` go through them, and `←` `→` do nothing, as the page has no time (`TestAppsAsAList`). The rest here is about tiles.
- **How many in a row** isn't a number anyone wrote down; it follows from the page (`TileRows` in `internal/design/tiles.go`). The design says how narrow a tile can be and still be read (`TileWidth`): from its longest possible readings, and from most of the names, never from what's read now, or the tiles would jump about. That gives how many fit beside each other, and a row has the most of those that go into the number of tiles. So 12 are 4 and 4 and 4, or 6 and 6, never 5 and 5 and 2, and each row takes the whole width.
- **Sums fill up.** Many numbers don't go into equal rows (13 only goes into rows of one). So there are two more tiles to spare, which say something too: **All apps**, what they use together, and **System**, what everything else on the server uses. They come last, in that order, and only when they're needed: as few as give the fewest rows (`TileSpares`). 13 apps at 200 columns are two rows of 7 with one of them, and at 120 five rows of 3 with both. They have no colour of their own, so they don't pass for an app, and they don't decide how wide a tile has to be. *All apps* opens the apps, the busiest first, and *System* the system's services. `TestTileRows` holds all this for 1 to 40 tiles at 30 to 300 columns.
- **Each app has a colour of its own**, worked out from its name (`design.Distinct`): it starts at the colour its letters add up to, and goes on until there's one that's well apart from those of the others. So no two are alike, and an app keeps its colour as far as it can. A design says which colours there are to choose from; none may look like a warning, a problem or what's selected. The text is whichever of two inks reads best on it.
- **The first row of the lists is lit first**, not a tile, though the tiles are over it. The page still starts at its top, also where that row is out of sight. On a phone nothing is lit (below). `↑` goes to the tiles (`TestServicesStartsOnItsList`).
- `←` `→` go to the next tile and `↑` `↓` to the one above or below, and from the last row on to the lists. `enter` or a tap opens the app, as a row would.
- An app's details have **its last day** as charts: CPU, Memory and Network, with the average and the highest and when that was. So do those of a service that runs, without a network. Only what's recorded has a chart (`TestUsedCharts`). The top is a round figure over the highest, so a small app shows its shape too.
- Without apps it's a chart, **Memory by service**, of the system's.

- *Apps* is there only to say why there are none: still looking, locked, or nothing runs yet, with "Restore apps from backups".
- *Not started*: folders in `apps_dir` with a compose file and nothing running.
- *System services*: CPU (100% is one core), memory, and `up 9d`, for units that are the server's own work. The busiest first, and what's alike by memory. Note: `none failed`, or how many did. One that failed is over the tables, in what needs you, and not here as well; it opens as the service it is from there, with its facts and its log (`TestFailedServiceIsThereOnce`). systemd only tells the CPU time used in all, so CPU is the difference between two readings, the second a second after the first; until then it's `…` (`TestServicesCPU`). No network or disk: systemd doesn't count those unless it's set up to.
- *Not running*, if there are any that start at boot.
- *Scheduled jobs*: timers and cron, by when they run next. Its schedule in words is in its details.

### Logs

**Everything that was written on the server, in one list**: the system's journal, every container's log, and what was done from opsie. Or one log of those. **Newest at the top** with today over it (the owner's rule), following the newest. The chart above it still runs from left to right, with now at its right end. What was written over several lines, such as a stack trace, reads down all the same (`TestTracesReadDown`), and what you're reading stays where it is when new lines come in over it (`TestLogsFollowAndScroll`). Like every page: a chart, then what it's about.

- **How far back**: the newest 2,000 lines at first, and 8,000 and then 20,000 as you get near the oldest, or when what's looked for leaves few; 20,000 is the most. The note says `reading further back…` meanwhile. While the page is open, what's new is read every two seconds. It's read once at the start too, so the page is full when you open it. Nothing of it is kept on disk. If one log has older lines that weren't read, nothing from before its oldest is listed, as that would look like it was quiet then (`TestMergeLogs`).
- **Who wrote it** is before each line, when there are several: the container, the service, or what the journal calls it; for what systemd says of a service, that service. The filter looks in it too, so `f caddy` is everything of and about caddy.
- **What belongs together stays together** though others wrote in between: a stack trace, and the same line again and again from the same log, which is one line at the last time it was written. The chart counts each at its own time (`TestEverythingInOneLog`).
- **Left out**, as it's there already: what's in the journal of a container's log, and sudo's two lines on opening and closing after the one that says what ran. Also what sudo says of opsie's own way in: that it started its helper, and that it looked whether sudo asks for a password (`TestOwnSudo`). What opsie then does is in its own log.
- **Put in words**: the firewall's (`Blocked 203.0.113.9 on port 23, tcp through eth0`) and sudo's (`me ran /usr/bin/apt update as root`).
- **What's an error**: what the program calls one, or if it only calls it a message, a line with *error*, *fatal*, *panic* or *exception* in it. Not the firewall at work, nor sshd about those who didn't get in: anyone on the internet can cause those, and they're on Security.
- **Without admin access** there's only what was done from opsie, and the note says why. If one of the logs can't be read, it says which.
- **Chart**: when the lines that are there were written, with the errors among them. Its name is the log's, its figure how many errors, its note `in 2000 lines`. With a filter it counts only lines with that; with only errors listed it still counts all. The needle is at the selected line; `←` `→` and a tap on it go to what was written then.
- **A line between**: which lines these are ("All logs", "Log", "opsie's actions", "Errors", "Lines with “job”"), and at the right `following the newest` or `line 581 of 591`. On a phone, which has no hints, buttons in its place: `Logs`, `Errors`, `Filter` (or what's filtered by), and `Newest` when it isn't following.
- **The lines**: the time (`23:59:06`, `23:59` on a phone) and what. A time that's the same as the one over it isn't said again, so what was written together reads as one. Days have their name over them, with an empty row before it, and can't be selected. The same thing again and again is one line with how many: `×7`. A time the program writes itself isn't said twice. What's filtered by is marked in them.
- **JSON** is written out: the message, then its other fields as `name=value`, quieter, those that are the same on every line (`service`, `pid`…) last. Its own level counts, and not the words in it.
- **While it follows, no line is lit** and each is one row. `enter` or `↓` lights the newest, which `↑` lets go of again; a tap or `e` lights another. The lit one is whole, over as many rows as it needs. `enter` again opens what it's about, over Logs: the action with its steps, or the container or service that wrote it, with a button to its page. Where there's nothing to open, such as for the kernel, it says so. `g` follows again, as it goes to the top everywhere.
- **`f` filters, and is typed in the hints**, right where `f filter` is; on a phone where the buttons are. `enter` keeps it, and the hint says what it is; `esc` clears it.
- **`i` hides who wrote the selected line**, only where all logs are together, and the line after it that isn't theirs is lit. On a phone it's a button, `Hide`, while a line is lit. The hint names who. It's saved as `logs.hide`, by the name that's before the line. The title says how many are hidden, and `s` lists them under *Hidden*: `enter` on one shows it again. Hidden ones aren't read either, so the same 2,000 lines go further back. Each one's own log still has everything (`TestHidingALog`).
- **`s`** opens the list of logs, as details: everything, opsie's own, the containers (those in trouble first), the services (failed first), each with how it is. The first is lit, as everywhere but on a phone; the head says which one is open. `esc` goes from one log back to everything, once there's nothing else to clear.

### Security

- Chart: failed logins, with the day's count. Note: `Every login used a known key`, or who did with something else.
- *Top addresses*: the busiest addresses, with their tries today, when last, and as whom. Note: how many more there are.
- *Logins*: sessions open now, then the day's logins.
- *Keys*: each key that can log in, and when it was last used. "+ Add key".
- *Protection*: firewall, password login, root login, sudo, fail2ban.
- *Open ports*: what listens, and who can reach it. Then "+ Open port" if there's a firewall opsie manages.
- *Firewall rules*, with "+ Block address".

### Agents

- Charts, a week: the tokens a day of **Claude Code, Codex and Antigravity**, always in that order and as wide as each other, as bars, one a day. Where one of them isn't there, or wasn't used in that week, what OpenRouter's keys spent takes its place: today, this week and this month. Three at most. The page has no time to move through.
- Note: a limit that's nearly used up.
- Everything of an agent or a service paid by use is in **its company's colour**, in charts and bars, so they're told apart at a glance. A design has each as a kind of its own (`design.Claude`…) and stays as near to it as it can:

  | Kind | What | The company's colour |
  |---|---|---|
  | `Claude` | Claude Code | clay, `#d97757` |
  | `OpenAI` | Codex | black and white: no hue |
  | `Google` | Antigravity | blue, `#4285f4` |
  | `OpenRouter` | OpenRouter | indigo, `#6467f2` (from memory, not checked) |

  An agent that has none yet is of the kind `Tokens`.
- *Limits*: a row for each agent, with *5 hours* and *Week* as columns beside each other. Each is what's used (`91%`), a line as long as that on a track that's the whole limit, and when it starts over (`in 3h 10m`, `Sat 07:20`). Models with a limit of their own have a row of their own (`Claude Code, Opus`). In the agent's colour, a warning from 70% and a problem from 90%. How old it is, if that's over ten minutes, is at the end. Where the columns don't fit, and on a phone, each limit has a row under the agent's name (`Line.Limits`, `TestLimitsTable`).
- *This week*: tokens and the model used the most.
- *Money*: OpenRouter's keys, this month. "+ Add key".

### Settings

No charts and no time. What needs you comes first, as on any page, and then **eight sections side by side**, each with the first of what's in it: at most five rows, a name and how it is (`mostFirst`). As many are beside each other as fit and go into their number (`SectionRows`): 1 on a phone, 2, or 4 on a very wide screen. `enter` or a tap opens one, with all that's in it in one or more tables. So everything there is to set is one `enter` away (`TestSettingsAreInTheirSections`). The owner chose this over all settings under each other on the page (2026-12-22).

| Section | Says | Holds when it's open |
|---|---|---|
| Agents | | accounts, and when spending is low |
| Alerts | `ntfy, Telegram`, `only in opsie` | *Thresholds* as amounts, with how it is now; *Rules*: the minimum level, logins, quiet hours, reminders, the week's summary, the server-down alert; *Channels*: ntfy, Telegram, a webhook |
| Backups | `1 of 13 apps` | *General*: which apps, when, where and how many, encryption, backing up or restoring everything, with the note `only on this server`; *Remote*; *Object storage*; *History*, each app's last one |
| Customize | | the design, animations, what the graphs show, how often live stats are read, the login summary |
| MCP | | remote access, the web address, passkeys, what agents may do, whether approving takes the passkey |
| Monitoring | | *General*: background checks, how often; *Sites* |
| System | | the apps' folder, hidden logs, allowed ports, the clock, restart, shut down |
| Updates | `2 updates` | opsie's version, the apps with a newer image, Debian's packages, when the lists were checked, automatic updates, services that still run old code, image checks, the apps updated on schedule and when |

**What a section says of itself** is said once on the page. A design has it with the name (`Section.Say`) or as a row like the others (`Line.Said`: *Channels*, *Backed up*), and never both. Blocks has the row: the owner didn't like it on the coloured block. So what a section says is always one of its rows too, except on Updates, whose rows add up to it (`TestWhatASectionSaysIsInItsRows`). Open, its head has it in full: `1 of 13 apps, the last 1d 16h ago`, or what the section is for where there's nothing to say.

**Its rows on the page are short**: 14 columns for how something is (`SectionSay`), so a list says how many (`4 apps`), the clock its city, and thresholds what's over one (`Swap 84%, over 60%`) or how many are (`2 over`). It's `inShort`, `whatsOver` and the rest of `sections.go` (`TestSectionsAreShort`, `TestASectionSaysWhatsOver`).

**Open, each row has a note** (`Table.Noted`): what comes of the value it has, or what it's for, in a few words, in a column of its own. When something was checked or how big it is has that place where there's more to say of that. Without the room for it (under 80 columns) there are none: the names and values stay. What's long, such as an address, has the whole row.

**`↑` `↓` `←` `→` go among the sections** the way they're drawn, and stop at the ends (`TestArrowsAmongTheSections`). They never change anything there.

**What opens a setting some other way** (Find, a check, Overview) opens it over its section, so `[` `]` go along that. Nobody opened the section, so closing the setting closes both (`through`, `TestTheSectionOnTheWayClosesToo`).

**Names are nouns**, one or two words, in the usual term for the thing (*Retention*, not *Keep*), for sections, tables and settings alike (the owner's rule, names approved one by one 2026-12-20). In a section of several tables each has a title; the first is *General* when it has none of its own. A setting whose short name only makes sense in its section (*Interval*, in Backups) has a full one too, `full` in `settings.go`: Find, its details and messages say *Backup interval*.

**Where a setting goes**: with what it's about, not with what it does. Whether to look for new images is with the updates, how long a site may be slow with the sites, low spending with the agents. The sections are in alphabetical order, which the code sees to; in each, what's read or changed most is first. Only settings, and what's done about them: the keys (`?`), quitting (`q`) and what was done (`o` on Logs, or Find) aren't here. Within one, what's set comes before what only tells (each app's last backup). A table of one row isn't a table: it joins another.

**In a section, `←` `→` change the lit one at once**, where there's a set of values to go through, and do nothing on the others. The row has an arrow on both sides of the value (`< all >`), to tap too:

- a choice, and on or off: the one before or after, in the order its details have them, and from the last to the first. With two, either arrow switches;
- a number: a step, the least it can be (1%, 0.1 of a load, 5 seconds of the check interval, 0.5 of the refresh interval), or 1 where that's 0. It ends where its range does, and a warning at its problem; that arrow is quiet then.

**Letting AI agents change the server asks first** (the owner's rule: "intentional and informed decisions"): *Routine fixes* and *Destructive actions* have no arrows, and turning one on in its details asks, with what an agent can then do. Turning it off doesn't ask. *Confirm approvals* asks nothing, as it only makes things stricter, but can't be turned on without a passkey. It's `asks` in `settings.go`; a setting that gives anyone else a say over the server gets one too (`TestLettingAgentsActAsksFirst`).

**How a setting is has a colour** (`Line.Tone`), the same for its value on the page and in its section, for the word in its head when it's open, and for its options there (`TestSettingsHaveATone`, `TestOptionsHaveTheirColor`). Rows have no coloured edge: that's for choices, where it says what they do.

| Tone | What |
|---|---|
| `On` | on: green |
| `Off` | off: red |
| `Own` | a value of your own, where it isn't the default |
| `Careful`, `Drastic` | what lets in more than usual: an agent that may act, a reading that's over its threshold |
| `Unset` | not set: quiet |
| `Usual` | the default: like any other text |

Each section has a colour of its own (`Section.All`, `design.Distinct`), on the page and in its head when it's open. A threshold that's passed now has its row in the level's colour, and says the reading.

**Lists are chosen, not typed** (the owner's complaint: "why do I have to type in the name of the app?"). *Scheduled apps* and *Exempt apps* of Backups, *Scheduled apps* of Updates, *Hidden logs* and *Allowed ports* open as a list of what's there, a box each: `[✓]` or `[ ]`. `enter`, `space` or a tap ticks one, which is saved at once and leaves the list open, so several take as many presses. Under it are *Choose all* and *Clear*. What's in the setting but not on the server now stays in the list, ticked, so it can be taken out: it says *not on this server now*, or of a log *left out*, as a hidden one isn't read (`TestWhatIsPickedButNotThere`). *Add by name* is there for logs and ports, which may come later. It's `pick.go` (`TestAppsArePicked`, `TestPickAllOrNone`, `TestPickLogsAndPorts`).

It's written to `config.toml` and works right away, and the message says the new value. What has to be typed isn't changed with them, and neither is how many backups are kept, as files are deleted by that (`typed` in `settings.go`). What's typed is checked as it's typed, and says how to write it (`checkInput`, `TestWhatIsTypedIsChecked`). `enter` or a tap opens any of them: the choices as buttons, or a field. `esc` comes back to the row, and `[` `]` go to the next one's. How it's worked out: `beside` and `turn` in `settings.go`.

Values are said with their units, and the default as plain text: its card says that it is. It's in `sections.go`. Find has each section, also by the titles in it, and opens it.

## When things come in

The owner: "The information comes in way too late throughout the app." So:

- **The first frame is whole.** It waits up to a quarter of a second for what's quick to read, the history and the server's own use, and has the rest from the last launch (`early` in `model.go`, `lastseen.go`). Nothing is built up bit by bit before your eyes.
- **Every page is full when you open it.** What each page shows is read at launch, not when it's opened, and what was shown last time is kept on disk until then: the checks, what containers use, services, crontabs, agents and their limits, backups, folder sizes, what can be cleaned (`TestEveryPageIsRemembered`). Opening a page reads it again, with the last reading in sight.
- **Nobody outside the server is asked for a page that isn't open**: the plans' limits and the paid services are asked for when Agents is.
- **Nothing waits for something slower.** What containers use, their list, and the room Docker takes are three messages; so are the agents' logs, each one's limits, and the services. Don't put a slow reading in the same message as a quick one.
- **"Reading…" is only for what was never read.** Reading again leaves the last answer in sight (`TestMeasuringKeepsTheLast`).
- **What containers use** is read from the kernel's control groups by the helper (`containers.go` in `priv`), as often as the server's own use. `docker stats` takes two seconds for the same numbers, and is only for servers that keep their control groups elsewhere.
- **Everything live is read every second**, the server's own use, processes, containers and services, all on the same beat (`beat` in `model.go`); `refresh_seconds` changes it. When the terminal loses focus (`BlurMsg`), live polling backs off to 10 s and animations pause until focus returns (`FocusMsg`). System metrics read persistent `/proc` file descriptors directly with zero `gopsutil` dependency. What systemd's services use comes from the kernel's control groups (`systemd.Uses`), and systemd units, timers, failed units, logind sessions, and timedatectl state are read directly over the system D-Bus socket (`internal/dbus`) with zero subprocess forks (falling back to CLI tools when D-Bus is unavailable); `systemd.Invalidate()` drops caches after actions.
- **Pages that aren't open are kept warm** (`nextReading`): processes and what containers use every five seconds, the list of containers every 15, services every 45. So a page has current numbers in its first frame, and what comes in right after only changes them a little (`TestPagesAreKeptWarm`).
- **Containers are listed by Docker itself**, over its socket (`inspectAll` in `priv`), with an `/events`-invalidated inspect cache so unchanged containers aren't re-inspected every poll; the `docker` command is the fallback when the socket isn't at its usual place.
- **History binary sidecars** (`metrics.bin`, `apps.bin`, `services.bin`) sit beside the `.jsonl` files and are read via `mmap` with header validation and transparent JSONL fallback.
- **The agents' logs** are read lazily when opening the Agents page or the phone menu (rather than at launch, avoiding hundreds of MB of RSS when Agents isn't visited) and resume from where the last reading stopped (`reader.go` in `agents`, `agents.cache`).

Measured on the owner's server, 2026-12-19, from the key to a page that's full: Services 0.7 s before and 0.06 to 0.1 s now, Network 2.2 s and under 0.05 s, Storage 1.3 s and under 0.05 s. Before making something slower than that, look for another way.

## How things move

The owner: "graphs moving much more smoother. As well as the numbers switching smoother." The rules are in [design.md](design.md#motion). How it works:

- `design.Glide` (`internal/design/glide.go`) changes the *content* before a design draws it, so every design has it without doing a thing. `Aim` takes new content and finds what's measured in it, by page and ID; `Move` puts it where it is by now. It starts fast and slows down as it gets there.
- **A chart moves over, it doesn't change shape.** `Chart.First` says which step its first one is, so what's new comes in on the right and the rest shifts to the left, with the needle. Columns only grow and shrink where the value did.
- What glides: a chart's figure, columns, last column and bars; the amounts in tables and rankings; apps' figures, facts and pips; the needle of the moment. A number in a text keeps its form on the way (`1010K/s`, `5.0%`). Names, states and levels are those of now.
- What wasn't on the screen before is there at once, and so is a chart of another length.
- `motion` (`internal/tui/motion.go`) asks for 60 frames a second while something is on its way: 400 ms for a reading, 160 ms for a key; 30 a second in the slow second half. It stops as soon as nothing more can be seen of it. The setting `motion` turns it off. A frame draws the same content again, without making it.
- **What comes in waits for the next frame** (`waiting`), 12 ms if none is on its way, so that readings that come in together are drawn once. Keys and taps are drawn at once. What the lists, the hints and the page all ask for is worked out once a frame (`once`).
- **Keep frames cheap**: no reading of files, no looking things up and no slow sums while drawing. A color that goes by an amount goes in steps (`inSteps` in Blocks), or whole rows are sent again for every frame.

Measured on the owner's server at 160×50, 2026-12-20, comparing `main` (`b6e0a1e`, 30 fps + Bubble Tea v2), checkpoint `25d9788` (60 fps + Bubble Tea v2), and Wave 4 (60 fps + direct `internal/term` runtime + Horizon backdrop cache + instant first paint) with the real 4.8 MB history fixture and `/home/debian`:

| At 160×50, 2026-12-20 | `main` (30 fps) | Checkpoint `25d9788` (60 fps) | Wave 4 (60 fps, `internal/term`) |
|---|---|---|---|
| Launch → first frame (JSONL / `mmap` sidecars) | 202.9 ms | 110.9 ms / 98.5 ms | **45.6 ms / 26.0 ms** |
| Overview (Blocks, 24h) | 1.73% CPU, 265 MB RSS | 2.07% CPU, 55 MB RSS | **1.33% CPU, 51 MB RSS** |
| Overview (Horizon, 24h) | 1.93% CPU, 227 MB RSS | 2.40% CPU, 55 MB RSS | **1.53% CPU, 52 MB RSS** |
| Services (Blocks) | 2.07% CPU, 245 MB RSS | 2.40% CPU, 55 MB RSS | **1.53% CPU, 56 MB RSS** |
| Overview blurred (Horizon, focus-out) | 1.87% CPU, 0.8 KB/s | 1.13% CPU, 0.0 KB/s | **0.27% CPU, 0.0 KB/s** |

Previously (`main`), `systemctl` and `loginctl` subprocess forks added ~1.2% child CPU on Services; direct D-Bus eliminates those forks.

**opsie drives the terminal directly** (`internal/term` + `design.Painter`), without Bubble Tea v2, `bubbles`, or `lipgloss`: `internal/term` manages raw `termios`, `SIGWINCH`/`SIGINT`/`SIGTERM`, `SYS_PPOLL` pausable stdin reading (VT/CSI/Kitty/SGR+X10 mouse/bracketed paste/focus/DEC 2026), OSC 52 clipboard, and `ExecProcess` subprocess handoff with zero background renderer tickers. `design.Painter` compares the 12-byte pointer-free canvas against the last frame (with SIMD row skipping) and writes only changed cells; `EnterAlt` flushes the mode burst and frame 1 in a single write syscall. A preview and the tests get the same canvas as text.

### A slow connection

opsie answers a key in 1 to 10 ms. What takes longer is the way to the terminal: a page is 5 to 45 KB. Two things keep that short (`painter.go`, `pace.go`):

- **Nothing waits in line** (`TestPace`). After each frame the painter asks the terminal for its status (`ESC [ 5 n`), and the answer says that the frame arrived. While frames are late, the next one waits, and only the newest is sent. So on a slow connection things move less smoothly, but a key is answered as fast as the connection can. A terminal that never answers gets every frame.
- **Frames are small.** Only cells that changed are written. Colours within 2 of 255 of each other count as one, both beside each other and from one frame to the next, and what's kept is what the terminal shows, so that never adds up (`TestPainterWritesWhatChanged`). Empty stretches are cleared, not written.

Before another program gets the terminal, such as `sudo` for a password, and before opsie ends, the answers still on their way are read (`Painter.Settle`): they'd be taken for keys.

Measured 2026-12-22 at 200×60 over a connection of 60 KB/s and 120 ms, from the key to the answer on the screen, for 16 keys, one each half second:

| | Before: middle, worst | Now: middle, worst |
|---|---|---|
| Blocks | 419 ms, 615 ms | 282 ms, 414 ms |
| Horizon | 1595 ms, 4261 ms | 581 ms, 961 ms |

What processes do is read with as few calls as there can be (`ProcSampler`): what hardly changes about one is kept for ten rounds, and so is all about the kernel's own threads.

## The time machine

Overview and the pages with a time have a moment, shared by all day pages; the week pages share another.

- `←` `→` move it one notch: 1 minute in 1h, 5 in 12h, 10 in 24h, an hour in 7d (`span.notch`). A notch is what the figures, the tables and the needle are of, so nothing recorded is passed over: a figure is the highest of its notch (`TestNothingIsPassedOver`).
- **They do the same in details with charts**, for those details only: what's open has a time of its own (`moment.go`). The page behind it doesn't move, has no needle it didn't have, and keeps its figures, and so does the card behind its details (the owner's rule: "if there's something in the foreground, that's what I am interacting with"; `TestThePageBehindStays`). It starts at the page's time, and the next item (`[` `]`) at the one before's (`TestTheNextItemKeepsTheTime`). `←` at the start of a range widens it, as on a page, and stops where nothing is kept (`TestDetailsWiden`).
- A tap on a chart goes to the highest step of its column, as that's what the column shows, or to the one with trouble (`TestATapFindsThePeak`).
- **Everything along a chart goes by `internal/design/plot.go`**: its columns, the needle, the times, the marks and the taps. So they agree at every width (`TestATapShowsItsColumn`). A design draws with `Chart.Col`, `Chart.Columns` and `Pen.Timeline`, and works nothing of it out itself.
- **A stretch in the past stays put.** Further back than the range reaches from now, the chart is of the time round the moment. It keeps that while the moment moves inside it (`TestAWindowStaysPut`).
- **Dragging along a chart moves the moment with the pointer**, on every page, in every design, at every range (`TestDragThroughTime`). It starts with a press on a chart (`design.Travel`) and goes by that chart's columns until the button is up, wherever the pointer is: before its start is the start, past its end is now. What's drawn is where the pointer is, without gliding, once a frame (`motion.dragged`). Live graphs show the last hour while you do. On Logs it goes along the lines.
- `[` `]` go to the event before and after.
- Away from now there's a line: `At 18:45  chat held the CPU over 60%` … `esc back to now`. Charts have a needle at the moment; their figures are of that moment.
- **What's recorded is shown as it was**: charts, what apps used, sites' answers, agents' limits, the log. **What isn't is shown as it is now, and says so**: a table of things that have no history keeps its rows and its note becomes "as it is now". Don't invent the past, and don't hide the table.
- Opening an event goes to its time. Leaving a page, or `esc`, goes back to now.

## Keys

| Key | What |
|---|---|
| `1`…`9`, `0` | Go to a page. Works from an open item too. Not in a question or a text field |
| `p` | Open the action in [the bar](#the-bar). Not in a question or a text field |
| `↑` `↓` `k` `j` | Select. Through everything on the page in one order; stops at the ends |
| `pgup` `pgdn` | 15 rows; `space` goes down too |
| `g` `G` | First, last |
| `←` `→`, `[` `]` | Time, events (on Logs: errors). In a section of Settings `←` `→` change what's selected. In details with charts `←` `→` move in time. **With something open, `[` `]` go to the item before and after**, in the list it was opened from |
| `enter` | Open what's selected |
| `esc` | One step back: closes the question, then the details, then the card, then goes back to where you came from, then clears the filter, then goes to now. Never quits |
| `/` | Find: pages, things, actions and settings everywhere, in a popup 20 rows tall at most, as tall whatever is found. The same on every page, and nothing else opens it |
| `tab`, `shift+tab` | The next page, the one before |
| `l` | The log of what's selected, on Logs |
| `m` | On a phone, the menu |
| `r` | Check everything again |
| `?` | All the keys |
| `q` | Closes what's open; on a page, quits. While something is being done it asks first, as `ctrl+c` does everywhere |
| Logs | `f` filter the lines, `v` only errors, `e` `E` the next error down the list and up it, `[` `]` the one before and after in time, `s` another log, `o` opsie's own, `g` follow the newest |

`h` and `l` aren't left and right on a page: `l` is the log. There are no letters that belong to one page but Logs' (1.2.1 had `s`, `c`, `t` and `a`): what they did is an item, or in Find.

**Letters of actions** work once the item is open, never from the list: on a page `r`, `l` and `h` already mean something. (The reference lets letters through from the list. The app doesn't.)

Taps: a tap on a row opens it. On Logs the first selects and the second opens, as the line that's selected is the one shown whole. A tap on a choice does it. A tap beside a popup is `esc`. The wheel scrolls what's in front, and nothing past its ends (`TestWheelAtTheTop`).

## What opens

Opening an item shows its **card**: what it is, how it is, and what can be done about it. The first thing there is **Details**, which opens all there is to say. `internal/tui/card.go` decides what opens how, `internal/design/details.go` draws it (`TestWhatOpensIsACard`):

| | When | What's in it | Lit first |
|---|---|---|---|
| **Card** | There's something to do about it | The short of it, and what can be done | *Details* |
| Card without *Details* | All there is to say fits: 8 rows of text, with no charts, log, rows or links | All of it, and what can be done | The first choice, or the option a setting has now |
| **Details** | *Details* was chosen (`d`) | All there is to say, and nothing to do | The first thing that opens, or *Back* |
| Whole | There's nothing to do about it | All there is to say | The first thing that opens, or *Close* |
| List | It's opened for its rows: a folder's contents, backups, updates to install, services to restart, warnings that are alike | All of it, and what can be done under it | Its first row |

### The card

From the top:

1. The **head**, two lines on the colour of its level. The title and the way out: `esc Close` or `esc Back` (on a phone `✕`). Under them how it is, and `‹ 12 of 51 ›` when there are others to go to, at every size (`TestEveryDesignSaysWhereItIs`). A popup in a short window has one line for all of it. **What's fine is green**: *running*, *answers*, *healthy* (`Detail.Fine`). What runs is green too when there's something to say about it that isn't a problem, such as a stopped container in its app (`TestRunningIsGreen`).
2. How the last thing that was done to it went, until that's old, and that it was put off.
3. Its **readings** now, in big digits beside each other: an app's CPU, Memory and Network, a disk's use, an agent's tokens. 7 rows, 6 on a phone, or 5 there if what's under them doesn't all fit, 5 when short. Where there's no room for them, or under 14 columns for each, they're facts.
4. The first paragraph of what it means. Without that and without readings, its first four facts that don't open anything.
5. **Before this**, when something went wrong and something changed in the hour before it began: *Updated photos · 4m earlier*. It's what was done to the same thing, or to the app or tunnel behind a site, and else the latest; the details have five. It opens the action, or *Events*. It's only there for what can break (`breaks` in `before.go`), not for findings such as updates that wait, and what changes nothing that runs isn't told (`TestWhatChangedBefore`, `TestFindingsHaveNothingBefore`).
6. The question it asks, if it does: *Is it meant to be open?* What can be done is then the answers to it: *Yes, allow it*, *No, make it private*, *Ask me tomorrow* (`Result.Ask`, `Fix.Answer`).
7. The **choices**, a row each: a letter, a name, and what comes of it.

A card is 66 columns wide, or 78 with three readings, which on a phone are in two rows (`figureRows`), and as tall as it needs to be. The choices are always in sight; if there's too much over them, that scrolls. On a phone what's under the readings scrolls, down to an empty row over the way out. A choice is a block there, with a column free at both sides like the way out: 3 rows tall, or 2 if they don't fit otherwise, and one more if what comes of it is under its name. Nothing is in the middle of 2 rows, so those blocks start and end half a row in (`bigList`, `TestPhoneChoicesAreInTheMiddle`). While choices are out of sight under the others, the empty row says how many, `3 more ↓` in *soft*, and in details that go on `more ↓`. A tap there scrolls on by what's in sight less two rows (`ScrollTo`, `TestPhoneSaysThereIsMore`).

### The details

The same popup, 100 columns wide, with *details* after the title. In this order:

1. The head.
2. What it means.
3. **Charts** of it, at the page's moment. `h` has [the same ranges as the pages](#what-the-graphs-show), and `←` `→` move in time; on a phone they're as wide as a page's (`TestPhoneChartsAreAsWideInDetails`), and right under the head if they come first and the design fills them (`Design.Inside`), there's a button for the range beside *Back*, and a tap on a chart goes there. Their note has the average and the highest.
4. **Facts**: name and value. One that opens something is in the link's colour. One a row where there are under 70 columns, beside each other otherwise.
5. The rest of its text, then tables as on a page whose rows open, and links to other things.
6. **It last wrote**: its last lines of log, up to 8, newest first as on Logs. `It wrote by 18:45` away from now.

`esc` goes back to the card, with *Details* lit, and from there to where it was opened. What's opened from the details goes back to them (`TestDetailsAreBehindTheCard`).

### Where they are

| | Where |
|---|---|
| Desktop | A popup over the dimmed page, the same on every page: as wide as above, or what there is less 12 (less 4 under 100 columns), as tall as it needs to be up to all but two rows at each end (short: one), and a third of what's left over it. The hints stay bright: they're the keys that work in it |
| Phone | A full page, with the tabs along the bottom |

An item of Overview opens **right there**, over Overview, and never takes you to another page by itself (the owner's rule). If it belongs on another page there's a choice for that, `Open Memory`, which goes there with the item lit (`homeFix`, `TestOverviewListsWhatNeedsYou`, `TestOpenPage`). What Find finds goes to its own page with it open; `esc` comes back to where you were, at the same time of day. A link to something of the same page opens in their place, and `esc` goes back a step.

**The next one**: `[` and `]`, or a tap on `‹` and `›` round `12 of 51` in the head, go straight to the item before or after: of the page under it, or of the details it was opened from. After a card it's a card, after details it's details. They stop at the ends, and leave out what only does something ("+ Add key") or only moves the page (an event). Closing lands on the last one shown. In `jump.go`.

### What can be done

**A choice** is a verb, or two or three words at most (the owner's rule; the names were approved as a list 2026-12-20), as the title says of what. `Fix.Label` is that, and `Fix.Full` the whole of it, with what it's done to, for its question, Find and the jobs (`Name()`).

**Beside it is what comes of it**, in a few words that don't repeat the name: *Stop · off until you start it*. `internal/health/effect.go` has them for everything opsie can do; a view says it itself (`Fix.Say`) only where it knows more: *Update · a new image is out*. 34 characters at most, 24 for what's suggested (`TestEveryFixSaysWhatComesOfIt`, `TestCardsSayItAll`). Beside *Details* is what's in there that the card doesn't have.

**Their order and colour** come from what they do, and from nothing else. The same table says for each what it's for (its *group*) and how much it does to the server (its *effect*); no view or design says it for itself, and `TestEveryFixHasAnEffect` fails for an action that isn't in it. `health.Arrange` puts them in order: by group, with an empty row between, and there by effect. **So each is where it was the last time, whatever state the thing is in** (the owner's complaint: "the hierarchy doesn't make sense").

| Group | What |
|---|---|
| Look | *Details*, then its log, a shell, a folder, backups, check again; what goes to another page is last |
| Job | About an action that failed or waits: retry, roll back, continue, discard |
| Run | Start, restart, stop, back up |
| Change | Update, rebuild, allow, block, turn on or off, remove |
| Later | Snooze |

| Effect | What | Colour at its edge |
|---|---|---|
| Opens, Checks | Shows something else, or reads it again | None |
| Starts | Starts what's off | None |
| Changes | Changes something, nothing is interrupted: back up without stopping, lower priority | None |
| Interrupts | Stops it for a while, or could shut you out: restart, update, rebuild, the firewall on | Careful, amber |
| Ends | Stop, turn off, remove a rule | Drastic, red |
| Destroys | Can't be undone: force stop, delete, trim, restore | Drastic, red |

**What's called for** says *suggested* and has a colour of its own (Main), and doesn't move for it. It's one thing at most: what the view itself marks (`Fix.Wanted`: an update that's out, updates to install, a first backup); or else what starts something that's off; or, when something's wrong with it, the first that does something without ending or destroying anything. So on a container that's down it's `Start`, on one that's unhealthy `Restart`, and on one that's fine nothing. What ends or destroys never is, nor what a view leaves to you (`Fix.Aside`: running a timer's job now, remote access, starting the rest of an app that's fine). `TestArrange`, `TestChoicesAreWhereTheyAlwaysAre`.

**Letters**: the same thing has the same letter wherever it is (`TestLettersAreTheSameEverywhere`): `d` is always *Details*, `l` the log, `r` restart, `s` stop, `a` start, `u` update, `b` backups, `x` remove, `z` snooze, `g` go to the page. No other thing gets one of these, except the options of a setting. `letters.go` has the rest. A phone doesn't show them.

**Keys**: `↑` `↓` go through what opens and then the choices, from the top down, and so do `←` `→`. Past the first and the last they scroll. `tab` goes on to the way out, and round. `enter` does what's lit, a letter does its choice at once, and what changes the server asks first (`TestArrowsGoDownTheChoices`). `pgup` `pgdn` scroll; where there's a list they move 15 rows along it.

**On a phone nothing is lit until you choose it**: on no page, on no card, in no question or Find, nor in the menu (`TestNothingIsLitOnAPhone`). `enter` and `space` do nothing then, and the first arrow or `tab` lights what's first. Where you type, `enter` ends it all the same: it goes to the first result in Find, and on from a field. What you opened is lit when you come back to it, as you chose it. A design has nothing to do for this: no ID is selected, `Detail.Picked` is -1, and so is `Act.Picked`.

**What's lit when it opens**, on anything wider, is what the table at the top says (`TestFirstIsLit`). On a card that never does anything to the server by itself: it's *Details*, or something that asks first, with Cancel lit. On the speed test it's `Run`, which changes nothing; pressing `enter` twice on its row doesn't start it (`TestSpeedTestKeys`). Find starts on its first row. While what it shows is still coming in and no key was pressed, what's first then is lit. Coming back to a list, the row that was opened is lit.

## Actions

Anything that changes the server has **one screen**, from the question to how it went (`internal/tui/act.go`, `internal/design/act.go`). It takes the place of the details it was asked from: a popup as wide as those, on a phone a full page, without the tabs while it asks. The title, the steps, what it prints and the choices stay where they are from the first to the last (`TestActionsStay`).

From the top:

1. The **head**: what it is, what there is to say about it, and the time it has taken in big digits. It fills from the left with how far it is.
2. The **steps**, a band each: number, name, what it does, how long it took. The one it's on is the brightest thing on the screen. An action with one step has no list.
3. What it means, what it costs, and how to do it by hand; something to type; or the actions that wait for this one.
4. **Output**: what it prints, 10 rows of it, the last line lit. It follows the newest until it's scrolled, and again from its end.
5. The **choices**, a row each: the key, the name, and what comes of it. The edge has the colour of what it does. The first is always the harmless one.

| Stage | Title | Under it | Choices |
|---|---|---|---|
| Question | *Update photos?* | *4 steps* | `Cancel`, `Update`, `Without a backup` |
| Something to type | *Block an address* | | `Cancel`, the action's name |
| Countdown | *Restarting server* | *Cancel stops it*, and the seconds left | `Cancel` |
| Running | *Updating photos* | *step 2 of 4* | `Close`, `Stop after this step` |
| Waiting | its name | what it waits for | `Close`, `Discard` |
| Done | *Updated photos* | how it is now, if no step says it | `Close`, `Logs`, `Roll back` |
| Failed | *Couldn't update photos* | *failed at step 4 of 4* | `Close`, `Logs`, `Roll back`, `Retry`, `Continue`, `Discard rest` |

Only what can be done is there: `Roll back` when there's something to go back to (after an update that worked it asks first, and it's on the app's card too, `wayback.go`), `Continue` and `Discard rest` when actions are held back. `Without a backup` is there for an update that would back up first. Cancelling something that's planned has `Leave it` in place of `Cancel`.

**What's lit** is the first choice, at each stage anew, and on a phone none. `↑` `↓` and `tab` choose, `enter` does it, `esc` is the first. **A letter does its choice, and so does a tap, but only after half a second without a key or a tap**: `r` held down on Restart doesn't restart (`TestLettersNeedCalm`). `esc` and `enter` never wait. `pgup` `pgdn` scroll the output, or the whole where it's all in one on a small screen. `[` and `]` go to the next one's details once it's no longer a question, and `/`, `?`, `p` and the pages' keys work then too.

**Closing never stops it.** While it's under way, closing it goes to the page, and the bar has it. When it's over, the details are under it.

### The bar

While an action runs and its screen isn't open, a bar is on every page and in every details: over the hints, on a phone over the tabs; 3 rows, 1 when short. It says what it's doing, *2 of 4 · Download*, *2 waiting*, for how long, and `p open`. It fills as the head does. When it's over it says how it went, in that colour, until it's been seen; after a failure also as long as others are held back. `p` or a tap opens it. What there's no room for goes from the least of it.

In the place of how an app is, its tile or its row on Services says *updating* and *2 of 4*, and then *updated* or *failed*, until it's been seen.

### The rest

- **Opening what it's done to** shows the action first, while it runs and until how it went was seen. After that the details have a fact at the top, *Last action*, that opens it again. **What was done is said once**: the fact has it, *Updated photos · took 1m*, and over it is only what there's to add, such as *Running.*
- **Several at once**: one runs, the others wait in their order. The screen of the one that runs lists them under *Waiting*.
- **After a failure** the ones that waited are held back. `Retry` goes on from the step that failed, or, when that only looks whether it works, from the last one before it that did something. It says which: *from step 3*.
- **Every action has a check at the end**, that what it did works, and says what it finds.
- **Quitting** while one runs asks, like every question: *Quit?*, with Cancel lit. It says what becomes of the step it's on (it finishes by itself, or stops where it is when opsie itself does the work, or only the check is left), which steps don't run any more, and how many actions wait behind it. It keeps up with the job while it's open. Cancel goes back to what was open, a question included. `ctrl+c` again quits.
- What was left to finish shows as the job it was the next time opsie opens, with its own times. It doesn't close what's open. Steps that didn't run say "Stopped before the next step, as opsie was closed."
- Logs keeps what it did, under opsie's own. A kept one opens on the same screen, with the day it was.
- What an action says is made of its name and what it's done to (`saying.go`): *Update photos*, *Updating photos*, *Updated photos*, *Couldn't update photos*. A new action needs its verb in the table there, or `TestEveryActionCanBeSaid` fails.

### Scheduled updates

The background service makes them (`internal/daemon/updates.go`), so there's no screen of steps for one. The app only chooses them and tells how they went (`schedule.go`, `TestScheduleUpdates`):

- An app's card has `Schedule updates`, last of what changes it, and it asks first: *every night at 04:30*. For an app that has them it's `Unschedule updates`. An app that only runs images it builds itself has neither.
- Its details have *Updates*: `every night · 04:30 · went back 5h ago`, and under it why, if there's a why.
- *Scheduled updates* is one row under *Worth knowing*. It's a warning only when the background checks aren't running, as then none are made. An app that doesn't work has a warning of its own.
- *Last 24 hours* says *Updated photos on schedule*, and *Rolled back photos, as its update didn't work* (`TestScheduledUpdatesAreEvents`).
- `Roll back` is there after one, as after any update.

## The approval page

The one part of opsie that's in a browser: where an AI agent that connects from elsewhere sends its user (`internal/mcp/page.go`, `TestApprovalPage`). It's shared, not a design's: it has Blocks' colours whichever design is chosen, so that people know the page they let an app in on. The pages that add a passkey and approve an action are made the same way. One column, at most 660 pixels, in the system's monospaced font, on *ground*, with flat blocks and no round corners:

- `opsie` on cream; the title, *Connect Claude to this server?*; the address it sends back to, in white, to cancel if it's unknown, as an app can call itself anything.
- *What this app can do on your server*: three tiles, each headed just *Can* or *Can't*, and under it the plain list: *Restart apps, install updates, run backups, block addresses*. Nothing that sums it up, no full stop. Blue, amber and coral for what it can, *panel* for what it can't. The coral one is headed *Asks*, as each of those waits for the owner's approval, and the sentence under the tiles says so. Never "on" and "off": that reads as if approving turned them on. Under them one whole sentence: *To change what apps can do, open opsie on your server and go to Settings → MCP.* The owner's rules for the words (2026-12-20): clear, concise, direct, and written for someone who has never seen opsie, so no "this" or "it" that only its makers can place.
- What was wrong with the passkey, on rust, and **Cancel** and **Approve**, which is green, `#57c46a` with `#0b2611` (the owner's wish; the app may get that green too, if they like it). Cancel tells the app no. There's nothing to type: the browser asks for the passkey after **Approve**.
- A phone has the same colours, words and order; only the tiles are under each other and the buttons share the width.
- **Adding a passkey**: what it's for, its name, and **Create passkey**.
- **Approving an action**: *Claude wants to delete a backup* as the title, what it's about on *panel*, **Deny** and **Approve**, and when the time for it ends. Opening the page does nothing by itself. The button says only *Approve* even when it takes a passkey: more doesn't fit on a phone, and the browser asks for it anyway.
- What can't be asked (expired, a bad link, no passkey yet) is a page with a title and what to do, never bare JSON.

No pictures, and nothing loaded from anywhere else; the page's security policy forbids it. The only script is `passkey.js`, on pages that ask the browser for a passkey. `PAGES=<folder> go test ./internal/mcp -run ApprovalPage` writes the pages there to look at.

## The phone's menu

The pages that aren't tabs fill the screen, each with its name, its figure (`3.5G`), a few words (`of 11.5G`, or what needs you). A plain row each, all alike: **no charts and no colours of their own** there (the owner's rule). `↑` `↓` and `enter`, or a tap. `m`, `esc` or `Other` again closes it.

## Words

Short, plain and exact, in sentences: "killed 3 times at its 512M limit", not "OOMKilled (3)". No exclamation marks. Say the number. Amounts as `3.5G`, `847K/s`, `1.9%`; times as `18:45`, `4m ago`, `Mon 19:00`.
