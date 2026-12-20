# Using opsie

opsie has ten pages: **Overview**, **CPU**, **Memory**, **Network**, **Storage**, **Services**, **Logs**, **Security**, **Agents** and **Settings**. **Overview** says when something needs you, and it also comes first on the page it's about.

| Key | Does |
|---|---|
| `1`–`9`, `0` | go to a page; `0` is Settings |
| `tab` / `shift+tab` | the next page / the one before |
| `/` | find anything |
| `↑` `↓` / `k` `j` | move through the page |
| `PgUp` `PgDn` | fifteen rows; `space` goes down too |
| `g` `G` / `home` `end` | first / last item |
| `enter` | open the selected item |
| `←` `→` | move through time, where the page has a day or a week; on Settings, change the selected setting |
| `h` | what the graphs show: live, 12 hours or 24 hours |
| `[` `]` | the event before / the next one; with details open, those of the item before / after |
| `esc` | back: from details, then to now |
| `l` | the log of what's selected |
| `r` or `F5` | check everything again now, then say what changed |
| `?` | every key |
| `q` | quit |

The line at the bottom shows the keys that work where you are. Everything can be tapped too: a tap opens a row (on Logs the first selects the line, which shows it whole), a tap on a chart goes to that time, buttons and hints press, and the wheel scrolls.

**Live, 12 hours or 24 hours.** The graphs of Overview, CPU, Memory and Network are live: a column is a reading, and they move over with each new one. `h` goes on to the last 12 hours, then the last 24, and back to live. The line under the graphs says at its right which it is, and a tap on that does the same. It counts for every page, opsie remembers it, and it's in Settings as **Graph range**. Live graphs start empty when you open opsie. On Storage, how full the disk is always has its seven days, and `h` has its activity live or over the same week. Security's chart is always of the last 24 hours.

**Through time.** `←` `→`, a tap on a chart or dragging along it goes to a moment in them (from live graphs, into the last 24 hours): the figures are of that time, and on Overview so are the apps that used the most CPU, memory and network. `[` and `]` go straight to when something happened. `esc` is back to now. What isn't recorded stays as it is now, and says so. It needs the [background checks](background-checks.md), which keep the history.

**Find.** Press `/` on any page and type part of a name: `restart blog`, `ssh`, `quiet hours`. It finds things to do, pages, places to go, logs, sections of the settings and the settings themselves, each under its own heading. Each opens what it names. `↑` `↓` choose, `enter` goes. Anything that changes the server still asks first.

**Details** look the same wherever they open: the title and how the thing is, what it means, its charts, its facts, the last lines of its log, and its buttons at the bottom. They're a popup over the page, and on a phone a page of their own. A name in blue opens something else: `↑` `↓` reach it, `enter` opens it, and `esc` comes back.

Each button shows its letter before its name, and an action has the same letter wherever it appears. The letters work once the item is open, not from the list. `←` `→` or `tab` choose a button, `enter` presses it, `PgUp` `PgDn` scroll what's above, and `esc` goes back to the item you opened. When an action asks you to type something, `tab` moves between the field and **Cancel**. In the details of something with a history, `h` goes from live to the last hour, 12 hours, 24 hours and seven days.

Details open with the first button selected. Buttons go from harmless to drastic, after the one that's called for now, if there is one: that's green. Amber ones interrupt something, such as a restart, and red ones stop or delete something. The question that follows has the same colours. Anything that changes the server asks first with **Cancel** selected, and there the letters are ignored, so a stray key or a double Enter can't go ahead by accident.

**Logs** is everything that was written on the server in one list, the newest line at the top, and follows it: the system's journal, every container, and what was done from opsie, with who wrote each line before it. `s` lists them, to open only one, and `esc` goes back to everything. It starts with the newest 2,000 lines and reads further back as you go down, to 20,000. The chart is when its lines were written, errors in red: `←` `→` or a tap goes to a time. Moving down stops following and lights a line, which is shown whole however long it is; `g` goes back to the newest. Lines written as JSON are put as text, the message first.

| Key | On Logs |
|---|---|
| `f` | only lines with what you type, or from who you type; `esc` clears it |
| `v` | only errors |
| `e` `E` | the next error / the one before (`]` `[` too) |
| `s` | all the logs, to open another |
| `o` | what was done from opsie |
| `enter` | open what the line is about |

**Opening.** opsie shows what it found the last time at once, on every page, with "Last seen … ago, checking again…", and swaps in fresh results as they come: what's on the server in about half a second, then the images and the sites. A site or registry asked recently isn't asked again until its time is up, the same as when opsie is left running. What it found is kept in `last-seen.json`, and what it added up from your AI agents' logs in `agents.cache`, in its state folder (`~/.local/state/opsie`), readable only by you.

**Actions show their steps.** When you restart, update or stop something, its details stay open on it: each step is listed as it runs, with the last line it printed, and after the change opsie checks that it works, that the container runs, the tunnel is connected and the sites behind it answer. It ends by saying what it found and how long things were out. You can press `esc` and get on with something else: the top row says what's running, and when it's done it says so there until you've looked. Another action you ask for waits its turn. If a step fails, opsie stops there, says why with the last lines the container wrote, and waits for you before running anything else that was waiting; after a failed update it offers to go back to the version that was running. Every action is kept, with its steps and what it printed: on Logs, under **opsie's own**, and in **Everything that happened** on Overview. They're stored in `runs.jsonl` in opsie's state folder.

## On a phone

Any SSH client that passes touches through as mouse events works: Termius, Blink, JuiceSSH and others. Under 76 columns everything stacks into one scrolling column. Overview, CPU, Services and Logs are along the bottom, within reach of your thumb, and **Other** (or `m`) has the rest, each with its reading. Details and questions fill the screen, with buttons big enough for a thumb at the bottom, **Close** among them. `?` has the keys and `q` quits, there too. Turn the phone sideways and the pages move to the top.

## How it looks

opsie needs a terminal with true color, which nearly all have today. **Settings → Customize → Design** picks how everything is drawn; `blocks` is the one there is so far. What's on a page and what the keys do is the same in every design.
