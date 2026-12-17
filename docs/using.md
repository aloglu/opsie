# Using opsie

| Key | Does |
|---|---|
| `1`–`7`, `0` | switch pages; `0` is Settings |
| `/` | find anything |
| `tab` / `shift+tab` | next / previous page |
| `↑` `↓` / `j` `k` | move through the list; on wide screens, down a column and on to the next, except in Settings, where they stay in the section |
| `←` `→` / `h` `l` | move to the column beside it, where there is one |
| `g` `G` / `home` `end` | first / last item |
| `enter` | open the selected item |
| `PgUp` `PgDn` / `b` `f` `space` | scroll the page |
| `F5` | check everything again now, then say what changed (`r` too, where it isn't restart) |
| `?` | every key, as details (also in Settings, under opsie) |
| `q` | quit |

The line at the bottom shows the keys that work where you are: `s` sorts the processes on System, `c` frees up space on Storage, `t` runs a speed test on Network, `a` adds a key on Security, and on a wide screen `←` `→` move between the sections of Settings.

**Find.** Press `/` on any page and type part of a name: `restart blog`, `ssh`, `quiet hours`. It finds things to do, pages, places to go, sections of the settings and the settings themselves, each under its own heading. A section takes you to it; a setting opens it. `↑` `↓` choose, `enter` goes. Anything that changes the server still asks first.

**Wide screens** have the pages down the left side, each with a mark when something on it needs attention.

**Details** look the same wherever they open: the title with a `✕` that closes them, a line saying how the thing is, its actions, then the rest, which scrolls. They open in the page's place at every size, the same way for every item on every page, and closing them goes back to the item you opened them from. On a phone the actions are at the bottom, where your thumb is; on a bigger screen they're at the top, under the title. Each action shows its letter before its name, and an action has the same letter wherever it appears. A few buttons sit in a row; more than fit become a menu under a rule, one per line or in even columns, with the chosen one highlighted across its cell. The arrows move between them the way they look: `←` `→` along a row (running on to the next), `↑` `↓` to the row above or below. With one row of buttons, `↑` `↓` scroll the text instead. `tab` also moves along them. `enter` or `space` presses the chosen one, its letter chooses it, `PgUp` `PgDn` scroll a long description, and `esc` (or `q`, or the `✕`) goes back. When an action asks you to type something, `tab` or `↑` `↓` move between the field and **Cancel**.

In the log viewer, `↑` `↓` scroll (scrolling up stops following), `PgUp` `PgDn` scroll a page, `g` jumps to the oldest lines, `G` to the newest and follows them live, `w` toggles wrapping, `r` reads the log again, and `esc` goes back. Detail views open with a harmless button selected. Anything disruptive asks for confirmation with **Cancel** selected, and there the letters are ignored, so a stray key or a double Enter can't go ahead by accident. A letter that would change the server, like `r` for restart, always asks first: one key is easy to hit by mistake. Pressing or tapping the button itself is choosing it, and only what's disruptive asks.

**Opening.** opsie shows what it found the last time at once, with "Last seen … ago, checking again…" at the bottom, and swaps in fresh results as they come: what's on the server in about half a second, then the images and the sites. A site or registry asked recently isn't asked again until its time is up, the same as when opsie is left running. What it found is kept in `last-seen.json` in its state folder (`~/.local/state/opsie`), readable only by you.

**Actions show their steps.** When you restart, update or stop something, its details stay open on it: each step is listed as it runs, with the last line it printed, and after the change opsie checks that it works, that the container runs, the tunnel is connected and the sites behind it answer. It ends by saying what it found and how long things were out. You can press `esc` and get on with something else: the header says what's running, and when it's done it says so there until you've looked. Another action you ask for waits its turn. If a step fails, opsie stops there, says why with the last lines the container wrote, and waits for you before running anything else that was waiting; after a failed update it offers to go back to the version that was running. Every action is kept, with its steps and what it printed, in **What happened** on Now. They're stored in `runs.jsonl` in opsie's state folder.

Everything is also a tap target: every line and chart opens, buttons and pages press, the hints at the bottom work, and swiping scrolls.

## On a phone

Any SSH client that passes touches through as mouse events works: Termius, Blink, JuiceSSH and others. In portrait everything stacks into one scrolling column, the pages, Settings and Find sit along the bottom within reach of your thumb, with a block behind the page you're on, as far from the name on every side. The keys and **Quit opsie** are in Settings, under opsie, as they are at every size. Details fill the screen, with buttons big enough for a thumb at the bottom and a line between the rows of a longer list of them, a `✕` at the top right and **back** along the bottom; rows that would be cut off wrap onto a second line instead. Turn the phone sideways and the pages move to the top.
