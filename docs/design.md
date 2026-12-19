# Design rules

These hold for every page and every size. A change that breaks one needs a very good reason, written down here as an exception, with a test.

## Designs

opsie is moving to designs: looks that share everything but how it's drawn. [internal/design/README.md](../internal/design/README.md) says what a design is, how to add one and how to remove one. They draw the first page so far. Where the rules below are about how something looks (the rail, the theme's colours, no gradients, the banner of what needs you as one item), they're the classic look's; the ones about how opsie behaves hold for every design.

On the first page of a design:

- **Each thing that needs you is an item**, and opens its own details; `esc` comes back to the page. The worst five are there, and a sixth item opens the list of them all (`TestDesignedItemsOpen`).
- **The page has a time.** `←` `→`, or a tap on a chart, moves it through the last 24 hours; `[` and `]` go from event to event, and opening an event goes to when it was. The figures and what was behind them are of that time. `esc` goes back to now, and so does leaving the page (`TestTimeMachine`).
- **`↑` `↓` go through the items in one order**, the same in every design and at every size.
- **A phone has a menu** (`m`, or ≡) with the pages that aren't along the bottom (`TestDesignedTaps`).

## Inconsistency is the enemy

Every interaction gives the result you expect, wherever you are. The same key, tap or gesture does the same thing on every page, for every item, at every size. Something that behaves one way here and another way there is a bug, even when each behaviour makes sense on its own.

Exceptions are extremely rare. Each one is listed below with its reason. If it isn't listed, it isn't allowed.

## How things open

- **Details open in the page's place**, at every size, for every item on every page. They never cover part of the page, and never open on one side here and the other side there. The title is on the first row with a `✕` at its end, a line says how the thing is, then come its actions, then the rest, which scrolls. `esc`, `q`, the `✕` or Back closes them, and you land on the item you opened. `TestDetailsOpenTheSameWayEverywhere` checks this for every page and size.
- **What opens ends in a `›`**, and only what opens: a row on a page, a card that opens as a whole (at the end of its title), a reading on Now, a link in a detail. A line that only tells, like the kernel under This server, is quiet: its label dim and its value grey. What opens keeps the page's own bright text (`TestEveryRowThatOpensEndsInAMark`, `TestFactsAreQuiet`).
- **Over a detail, the header is the page's name**, not what the page has to say: "Two things need you." over CPU would read as the CPU's heading (`TestDetailHeaderIsThePageName`).
- **A page is a list of items.** Selecting an item and pressing `enter` (or tapping it) opens its details. A page has no buttons of its own: actions live in details, and the footer lists the page's keys.
- **Letters choose actions inside details.** A letter that changes the server always asks first, with Cancel selected, and letters can't answer the question.
- **What needs you** is one banner on Now, an item like any other. The page's title counts them, so the banner names them instead, the worst first, and nothing is said twice. It opens the list of them, worst first, and each opens its own details; going back goes back the way you came (`TestNowListsWhatNeedsYou`).
- **Find** (`/`) floats over the page, because it's a question you ask, not a place you go to. It finds things to do, the pages, places to go, the sections of the settings and each setting, each kind under its own heading. A section goes to that section, at its top, without opening anything; a setting opens that setting (`TestFindHasSettingsSections`, `TestFindGoesToSettingsSections`).
- **Every page starts at its top** when you come to it, whatever was selected on it the last time. Coming back from details goes back to the item you opened (`TestPagesStartAtTheTop`).
- **Nothing loops.** On every page, `↓` goes down a column, on to the top of the next column beside it, then to the rows below, and stops at the last item; `↑` goes back the same way and stops at the first. It never comes round to where it started (`TestArrowsNeverLoop`).
- **A section shown on its own has ends.** On a wide screen Settings shows one section at a time: `↑` `↓` stay in it and stop at its first and last setting, and `←` `→` go to the next or previous section. On a phone the sections are one list, so `↓` runs on into the next (`TestSettingsSectionsHaveEnds`).
- **The keys are details** like anything else: `?` opens them over what's open, and Settings → opsie → Keys opens the same; going back goes back where you were (`TestKeysAreDetails`).
- **The hints show every key that works where you are.** The page's own keys come first; when there isn't room, the keys that are the same everywhere give way, but `? keys`, which lists them all, stays (`TestHintsShowTheKeysThatWork`).
- **Descriptions are short, and rare.** A description says what the name and value don't, in a sentence or two; most things need none. The Settings list has names and values only; what a setting does is in its details (`TestDescriptionsAreShort`).
- **An action says what came of it**, in words and in the colour of how things are, never just "working…" and then nothing. Checking everything again ends by naming what's fine now, what's new, or that nothing changed (`TestCheckSaysWhatItFound`).
- **Every action is a job, and works the same way.** Restarting, updating, stopping, sending a test alert, packing up for a move: each one runs as a job with its steps, in the details it was asked from (`TestEveryActionIsAJob`).
  - **It shows its steps as it goes**: what each one does, how long it took, and the last line the step printed, like Docker's download progress. Before it starts, a "What it means" line says what goes out while it runs, such as the sites behind a tunnel.
  - **Done means it works.** After the change comes a check: the container runs and is healthy, the tunnel is connected, the sites behind it answer, the service is active. It ends with what it found ("✓ Restarted cloudflared, and it works: running · 4 connections to Cloudflare · 12 of 12 sites answer") and how long it was out (`TestActionRunsAsAJob`).
  - **Esc leaves it running.** The header says what runs and how long it has taken, and when it's done it says so there until you've seen its details (`TestActionRunsAsAJob`).
  - **One at a time.** A second action waits its turn and says so; its details list it under Next (`TestSecondActionQueues`). **Stop after this step** finishes the step it's on and goes no further (`TestStopAfterThisStep`).
  - **A failure stops there**, and says which step, why, and the last lines the container wrote. What was waiting is held, not started, until you say **Go on with the rest** or **Drop the rest**. **Try again** runs at once, and after an update **Go back to** the version it ran before (`TestFailureHoldsTheRest`).
  - **Every job is kept.** What happened lists them, and each opens to its steps and what it printed, after opsie is closed too (`TestRunsAreKept`). An action that removes its thing leaves its details on the job's record (`TestRemovingShowsItsRun`).
- **Old findings say they're old.** opsie opens with what it found the last time, so the pages are full at once, and the line at the bottom says how old that is ("Last seen 2h ago, checking again…") until both steps of the checks are in. Nothing else talks over it in the meantime (`TestLaunchShowsLastSeen`).
- **The same places at every size.** The pages, Settings and Find are in the rail on a wide screen and along the bottom on a phone, and the page you're on has a block behind it in both (`TestPhoneBarMarksThePage`). On a phone the block is a cell wider than the name on each side and, where there's room, half a row taller above and below, which is about as far, so it keeps its shape at every size. Help and Quit are keys, and in Settings at every size; there's no menu at the top of a phone (`TestPhoneHasNoMenu`).

## Exceptions

1. **Actions on a phone are at the bottom of the details**, where a thumb reaches; on bigger screens they're at the top, under the title. The input is different (thumb or pointer), so the place is too. Their order and their letters don't change.
2. **The banner of what needs you is selected in its own colour**, the worst item's amber or red itself, not the accent and not a shade of it. Text on it that wouldn't read is given the theme's ink, or the ground's own text, whichever reads best; text that reads keeps its colour (`TestBannerHighlightsInItsColor`).

## Charts and colour

- Colour comes from the theme, never from a page. A page asks for a role (a reading, a series, a level), and the theme decides what it looks like.
- Charts have a hierarchy: the main series stands out, the ones beside it are quieter, the axis and grid are quietest.
- **History in a detail** is the last hour, 24 hours and 7 days, one under the other, each with its scale on the left, its times along the bottom ending in "now", and the average and the highest with when it was. Each column is the highest it reached in its stretch, so a short spike isn't averaged away. Before there's any history it's what opsie has seen since it opened, with the button that turns the background checks on (`TestHistoryCharts`, `TestNoHistoryOffersTheChecks`).
- A reading with a warning line, like how full a disk is or how busy the CPU is, is the primary colour up to the line, warn past it and danger past the problem line. A chart's column, or a bar, is one colour all the way, for how high it went; with the Warning colors setting off, every one is the primary colour (`TestColumnsAreTheirReadingsColor`). Nothing else in a chart gets a colour of its own (`TestChartsMarkOnlyTrouble`). No gradients: a terminal shows one colour per cell, and many round colours to 256, so a gradient comes out as bands.
