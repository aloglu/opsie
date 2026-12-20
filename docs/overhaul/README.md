# The overhaul

opsie is getting a new look: three **designs** (Blocks, Ribbon, Horizon) in place of the one it has, which goes away entirely. Several AI agents take turns on this. Each starts knowing only what's in this repository, so this folder holds everything: what's wanted, how it's built, how every design looks to the cell, and how far it is.

## Read in this order

1. **[PROGRESS.md](PROGRESS.md)**: where it stands and what's next. Always first.
2. This page: what the owner wants, and the rules for every agent.
3. **[PLAN.md](PLAN.md)**: the stages, the architecture, and what each stage must do to be done.
4. **[BEHAVIOUR.md](BEHAVIOUR.md)**: what's on each page, the sizes, the keys, what opens how. The same in every design.
5. The design you're working on: **[BLOCKS.md](BLOCKS.md)**, **[RIBBON.md](RIBBON.md)** or **[HORIZON.md](HORIZON.md)**.
6. [internal/design/README.md](../../internal/design/README.md): what belongs to a design and what's shared, and how to add or remove one.

## Rules for every agent

These aren't advice. `make check` and CI fail without 3.

1. **Read before you write.** PROGRESS.md, then what it points to. If the code and the docs disagree, find out which is right, fix the other one, and say so in the log.
2. **One step at a time.** Work on the step PROGRESS.md gives as next. Don't start another design, or a stage further on, while one is unfinished.
3. **Leave it so that a stranger can go on.** Every time you stop (finished, interrupted, out of room, or about to ask the owner something), and after every step of the checklist:
   1. Update **Where it stands** and the checklist in PROGRESS.md. Say what's half done and what's broken. "Nothing" is a fine answer; leaving it out isn't.
   2. Add an entry at the top of the log.
   3. Run `make check`, then `make handoff`, which stamps the log as describing the code as it is now. When the code changed after the stamp, `make check` and CI fail.
   
   Don't leave this for the end: an agent can be cut off without warning. Update PROGRESS.md *before* starting something long, too.
4. **Docs change with the code, in the same step.** A changed colour, key, size, page or type changes its spec here. A behaviour that changed changes [design.md](../design.md) and the guide it's in. Nothing in the docs may describe something that's no longer so.
5. **Decisions are written down**, with their reason, under [Decisions](#decisions). Only the owner overrules the ones marked *owner*. If you think one is wrong, ask; don't work around it.
6. **Say what you checked, and what you didn't.** "Looks right" means you looked at a rendered frame at 120×40, 80×24 and 46×44. Never report a test as passing that you didn't run, or that you made pass by weakening it.
7. **Ask the owner rather than guess** when something about the look or the pages is open and not covered here. Write the question under **Questions for the owner** in PROGRESS.md as well.
8. **Change only what the step needs.** Don't drop or restyle something nobody mentioned; if a step does drop something, list it in the log.
9. **Don't commit or push unless the owner says so.** The work is on the branch `designs`, which stays. It's merged to `main`, and released, only when the owner likes how far it's come and says so; they then see it for real with `opsie update`. What's pushed is signed, without exception. Between releases it's looked at as a development build.

Safety, learned the hard way:

- **Never call `Preview()` or `priv.Start` from a Go test.** They start a root helper with `sudo` by running the program's own binary again, which in a test is the test itself: it multiplies, as root.
- Don't print `config.toml` or the output of `opsie paths`' files: they hold real tokens.
- The server you're on is real. Previews and `make run` read it; don't run its actions (restart, update, clean up, block, remove) to try something out. Tests have a made-up server (`testModel`).
- opsie rereads `config.toml` while it runs, so a setting changed only in memory is lost.

## What the owner wants

In their own words, shortened, oldest first:

- "Ugly, bland, and like a generic terminal app" was the verdict on the first tries. "Too little changed from the current opsie."
- "Something expressive, but that doesn't mean something loud."
- "Charts to be beautiful, coloured on a scale where warranted. Use the full colour space of a modern terminal. I couldn't care less if it looks bad on some vanilla terminal."
- "A proper hierarchy between sections in a page."
- "A nice popup on desktop; on mobile a separate page. TUI modals are naturally bad and unusable on mobile."
- On a later try: "Way over the top. It concerns itself too much with looking good and not enough with the utility. This is, in essence, a sysadmin tool used to manage a VPS. But it also wants to look nice and play nice." Going through dozens of lines of logs has to be comfortable.
- "Graphs look cool. The time machine is a good idea: quickly glance at what happened in a CPU, RAM, network or drive spike."
- "You're taking the graph design and slapping it on a more traditional UI. That's unacceptable. A good design is coherent with shared language."
- "I hate those corners with a tile or two missing, supposedly trying to give the feeling of rounded corners. Adapt to the medium, properly."
- Standing rule of the project: **"Inconsistency is the enemy."** The same thing done the same way gives the same result everywhere.
- On this stage: "I don't want the current theme of opsie to remain. **Blocks will be the default, the other two will be the options.** Build Blocks to be the default, properly, then we can work on the other two."
- On the future: "Maybe very soon I may need to discard a theme, so any AI agent should be able to figure out what to discard and what not to."

The owner says "theme" for what the code calls a *design*.

## Decisions

| | What | Why |
|---|---|---|
| *owner* | Three designs: Blocks, Ribbon, Horizon. A fourth from the demos, "One picture", is discarded | Chosen from demos. Don't bring it back |
| *owner* | Blocks first and whole, then Ribbon, then Horizon | "Properly", and slowly |
| *owner* | The old look goes entirely: its colours, its themes, its settings, its drawing | Done. Don't bring it back, also not as an option |
| *owner* | The ten pages in [BEHAVIOUR.md](BEHAVIOUR.md), with Updates and Backups inside Settings | Agreed page by page |
| *owner* | On a phone: four tabs along the bottom, the rest behind "Other" | Their idea |
| *owner* | No details beside the list: they read as a context menu. Lists have the whole width | Said of the built pages, 2026-12-19. The reference and its pictures still show them beside it |
| *owner* | Room round things: nothing crammed against an edge or a chart | The same day |
| *owner* | Nothing over the charts | Of Overview's title, 2026-12-19 |
| *owner* | A phone's bar has names only, the menu too, and nothing in it moves or grows when it's lit | Signs were asked for and built the same day, and "a bad idea" |
| *owner* | Every page is headed by a chart, or on Services by tiles | 2026-12-19. Settings has none, as it has nothing that's measured |
| *owner* | Services has a live tile for each app, in a colour worked out from its name, no two alike, in place of a chart and a list | Charts of all apps' CPU were built first and "need an overhaul" |
| *owner* | The tiles on Services are Blocks' own; Ribbon and Horizon have the apps in their own language | "Services design should be unique to blocks", 2026-12-20 |
| *owner* | Designs never differ in what they can do: the same ranges, dragging, keys and hints | "They shouldn't be functionally different", the same day |
| *owner* | Every row of tiles has the same number of them, at any size, by a logic that adapts, never a fixed number of columns | "Each row should have equal number of tiles, regardless of the terminal size". Full rows of 3, 3, 3 and 4 were built first and weren't good enough |
| *owner* | On a phone nothing is lit before you choose it, anywhere: pages, details, questions, the menu, Find | "No preselection should apply to everywhere on mobile", 2026-12-19. What's lit first, below and above, is for wider screens |
| *owner* | Services starts with the first row of its lists lit, not a tile; on a phone with nothing | "The tiles can still be highlighted but needs user input", 2026-12-19 |
| | Two sums, *All apps* and *System*, join the tiles when the number doesn't divide | 13 only goes into rows of one, and the owner has 13 apps |
| *owner* | In Blocks' lists an amount is a figure with a thin line after it, and nothing behind it | "Line is a clear winner", of five mockups, 2026-12-19. The others (a shaded cell, a filled row, a day in each row, a band over the list) weren't chosen. Ribbon and Horizon have their own pips and meters |
| *owner* | Information is there when a page opens: see [When things come in](BEHAVIOUR.md#when-things-come-in) | "Way too late throughout the app" |
| *owner* | The first **button** of a popup is always lit, but on a phone | "By first item, I meant the first button", not the first link |
| *owner* | Buttons are in order, and coloured, by how important or destructive they are, and so is the question. From one table of what things do, never button by button | "No hard coding here, structure based changes as always" |
| *owner* | The phone's menu is called Other, and its pages are plain rows | Charts behind them were "awful" |
| *owner* | Agents' charts are Claude Code, Codex and Antigravity, alike; OpenRouter only fills in. No DeepSeek | "OpenRouter is enough" |
| *owner* | Agents are in their companies' colours | The same day |
| *owner* | Overview's sections are beside each other, all as wide, and fill their rows | "We have full row for last 24 hours. I do not like this", 2026-12-19 |
| *owner* | What needs you is as wide as what's under it, has a sign, and is selected as everything is | The same day |
| *owner* | The pages' names never show that something is wrong | "We already inform the user in Overview", the same day |
| *owner* | What's opened on Overview opens there, with a button to its page | "It shouldn't kick me into the relevant section", the same day. Asked for warnings; apps do the same, as the same key should do the same everywhere |
| *owner* | An agent's limits are beside each other on one row, and not tiles | "I don't need something fancy like tiles", the same day |
| *owner* | The scroll bar is only there for three seconds after scrolling, and nothing moves for it | The same day |
| *owner* | Logs are newest first; time along the charts stays left to right | "Today should be at the top", 2026-12-19 |
| *owner* | `/` is Find everywhere, and a key means one thing. Logs' filter is `f` | "I hate inconsistent design", 2026-12-19 |
| *owner* | All settings are on the Settings page, under their sections; `←` `→` change one, `enter` opens it to choose there | "I don't think it makes sense to hide all the settings in a pop up modal", 2026-12-20. A list of sections that opened was built first |
| *owner* | The lit setting has coloured arrows on both sides, always, and choices go round | "If no setting to the left of that setting, we should toggle/loop", 2026-12-20 |
| *owner* | Those arrows have no background of their own | "I hate the new colors", of white on blue cells, the same day |
| *owner* | Messages ("Graph range: live") are in the row above the hints, not over them | 2026-12-20 |
| *owner* | The graphs are live, or of 12 or 24 hours; live is the default | 2026-12-20 |
| *owner* | Letting AI agents change the server is never done with an arrow, and asks first, saying what it means | "Users should be making intentional and informed decisions for settings like that", 2026-12-20 |
| *owner* | Everything that goes to GitHub is signed: commits, tags, and releases, with a key GitHub never has | "No exceptions", 2026-12-20. See [Releasing](../development.md#releasing) |
| *owner* | The page where agents ask for access is designed too. It looks like Blocks in every design, and shows what an agent may do | Asked for 2026-12-20. See [BEHAVIOUR.md](BEHAVIOUR.md#the-approval-page) |
| *owner* | The MCP server has no pictures: no icons, none on its sign-in page | "I don't want any images", 2026-12-20 |
| *owner* | Settings' sections are in alphabetical order; opsie's own is *Customize*; the keys, quitting and actions taken aren't settings | The same day |
| *owner* | Names in Settings are short nouns in the usual terms, never half sentences: see [BEHAVIOUR.md](BEHAVIOUR.md#settings) | "Shorter the better without sacrificing on descriptive nature". The names were approved as a list, 2026-12-20. Don't rename them without asking |
| *owner* | Buttons are a verb, or three words at most | "They too are too long", 2026-12-20. Approved as a list; *Live backup* asks first, as it can leave a database needing repair |
| *agent* | Numbers don't go round | A threshold that went from 100% to 1% would set off everything |
| *agent* | `←` `→` don't change how many backups are kept | Files are deleted by it, and an arrow is easily pressed by accident |
| *agent* | What's opened on Logs opens there too, as on Overview; `esc` goes from one log to everything | Follows from the owner's rule that the same key does the same everywhere |
| *agent* | The firewall's blocks, and sshd's complaints about strangers, aren't errors on Logs | There are thousands a day, and errors have to mean something |
| *owner* | Popup on a desktop, full page on a phone, no imitation of rounded corners | See above |
| *owner* | Changing the backend for this is fine | For example recording what each app used |
| *owner* | Readings come every second, and what's measured glides to them, unless that's turned off; switching pages shows nothing half read; all of it has to take little of the CPU | "Reduce stutters between switches, make readings much more faster, and graphs moving much more smoother. As well as the numbers switching smoother", 2026-12-19. How: [BEHAVIOUR.md](BEHAVIOUR.md#how-things-move) |
| *owner* | A design must be removable by anyone, without reading the rest | So a design is one folder and two lines, and tests hold it to that |
| | A design only draws. What's said, its order, and what keys do are shared | Otherwise every page is written three times, and they drift apart |
| | Text has a *role* (quiet, warning, key), never a colour; a design's palette gives the role its colour | The details of 90-odd things are built as styled text; this keeps them all, for every design |
| | Designs paint their own dark ground, whatever the terminal's background | They're built on it. Light versions are for later, if asked for |
| | Old settings (`theme`, `background`, `[charts]`) are ignored without a complaint | Nobody's opsie should break or nag on an update |
| | The reference drawings are not the spec where [BLOCKS.md](BLOCKS.md) lists a difference | Those were improved after looking at real data |

## The reference

`reference/` is the demo the owner approved: the source of every drawing here, with a made-up server. It's JavaScript, and only for looking at; none of it ships. When a spec leaves something open, the reference decides.

```bash
cd docs/overhaul/reference
node render.mjs blocks over               # prints a page in colour, 120×40
node render.mjs ribbon svc 120x40 down m  # press down, then m: the question before an action
node render.mjs horizon svc 46x44 enter   # a phone, with an item open
node render.mjs blocks over 46x44 menu    # a phone's menu
node render.mjs blocks mem --plain        # only the text
```

| File | What |
|---|---|
| `blocks.js`, `ribbon.js`, `horizon.js` | The designs. Each part is one function: `nav`, `tile`/`charts`, `needs`, `who`, `table`, `line`, `detail`, `menu` |
| `app.js` | Sizes, keys, taps, the list beside its details, popup, question, buttons |
| `shared.js` | The pages across the top and bottom, hour labels, the lower half of Overview |
| `server.js` | The made-up server, and what each page says (`look`) |
| `cells.js` | The canvas: colour mixing, filled charts, big digits |
| `horizon-original.go.txt`, `horizon-paint.go.txt` | Horizon as first drawn, in Go. The same picture; use it for how to do it in Go |

`images/` has the same as pictures, for agents that can't run it. Each is a sheet of frames, left to right, top to bottom:

| File | Frames |
|---|---|
| `<design>-wide-1.png` | 120×40: Overview now, Overview three events back, CPU, Memory |
| `<design>-wide-2.png` | 120×40: Network, Storage, Services, the question before an action |
| `<design>-wide-3.png` | 120×40: Logs, Security, Agents, Settings |
| `<design>-phone-1.png` | 46×44: Overview, the menu, CPU, Services, an item open, the question |
| `<design>-phone-2.png` | 46×44: Network, Storage, Logs, Security, Agents, Settings |
| `<design>-small.png` | 80×24: Services, an item open as a popup |

## When it's all done

Delete this folder, the `handoff` targets in the `Makefile`, the step in `.github/workflows/ci.yml` and the part of `AGENTS.md` about it. By then, what's here that still matters must be in `internal/design/README.md` and `docs/design.md`. Ask the owner first.
