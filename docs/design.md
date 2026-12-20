# Design rules

How opsie behaves, on every page, at every size and in every [design](../internal/design/README.md). A change that breaks one needs a very good reason, written down here as an exception, with a test.

What's on each page and what each key does is in [overhaul/BEHAVIOUR.md](overhaul/BEHAVIOUR.md). What a design looks like is in its own spec ([Blocks](overhaul/BLOCKS.md)). This page is the rules behind both.

## Inconsistency is the enemy

Every interaction gives the result you expect, wherever you are. The same key, tap or gesture does the same thing on every page, for every item, at every size. Something that behaves one way here and another way there is a bug, even when each behaviour makes sense on its own.

Exceptions are extremely rare. Each one is listed below with its reason. If it isn't listed, it isn't allowed.

## Pages

- **A page is a list of items.** Selecting an item and pressing `enter`, or tapping it, opens its details. A page has no buttons of its own: actions live in details (`TestPagesHaveNoButtons`).
- **Nothing loops.** `↑` `↓` go through everything on the page in one order, the same in every design and at every size, and stop at the first and the last (`TestArrowsNeverLoop`).
- **Every page starts at its top** when you come to it, with the first row of its lists lit, though on a phone nothing. Tiles are only lit by going to them (`TestServicesStartsOnItsList`). Coming back from details goes back to the item you opened (`TestPagesStartAtTheTop`).
- **The selection stays on its item** when what's listed changes under it (`TestSelectionFollowsItsItem`).
- **Charts are at the top, and nothing is over them** (`TestChartsAreAtTheTop`). Services has its apps there, as the design draws them: tiles in Blocks, a list in the others (`TestServicesTiles`, `TestAppsAsAList`). Where they're tiles, every row has the same number of them, at any width and with any number of apps; where that can't be, *All apps* and *System* join them (`TestTileRows`).
- **Sections beside each other are as wide as each other and fill their rows**, whatever the width and however many there are (`TestSections`, `TestOverviewLinesUp`).
- **The pages' names never show that something is wrong there**: that's what Overview is for (`TestTabsStayCalm`).
- **The scroll bar is only there while you scroll**, and for three seconds after. Nothing moves for it (`TestScrollBarComesAndGoes`).
- **Nothing in a phone's bar moves** when something is lit or opened (`TestPhoneBarStaysPut`).
- **What needs you comes first** after them, worst first, on Overview and on the page it's about, and each thing is an item of its own. It looks the same on both. Overview has the worst five and one more item that opens the list of them all. What you open on Overview opens there, with a button to the page it's about (`TestOverviewListsWhatNeedsYou`, `TestOpenPage`, `TestDesignedItemsOpen`).
- **The tables of a page have the same columns** (`TestTablesLineUp`).
- **Every app has a colour of its own**, from its name, and no two are alike (`TestDistinctColors`).
- **A page has a time.** `←` `→`, a tap on a chart or dragging along it moves it, live graphs too, the same in every design (`TestDragThroughTime`); `[` `]` go from event to event. The figures are of that time. `esc`, or leaving the page, goes back to now (`TestTimeMachine`). Without a recorded day there's no time to move through, and it says why (`TestNoDayNoTimeMachine`).
- **Every page is in reach on a phone**: along the bottom or in the menu (`m`) (`TestPhoneReachesEverything`).
- **What's about the same thing is in the same place**: ports with the firewall on Security, all that takes room on Storage, all about backups in one section of Settings. A setting is with what it's about, not with what it does: how often sites are visited is with the sites (`TestWhereThingsAre`).
- **All there is to set is on the Settings page itself**, under the name of its section, never behind another list. The sections are in alphabetical order (`TestSettingsAreOnThePage`).
- **`←` `→` change the selected setting** where there's a set of values to go through: a choice, on or off, a number by a step. Choices go round and round, numbers end where they end. It does exactly what choosing it in its details does, and the row has an arrow on both sides of the value, to tap too, with the value staying in its place (`TestArrowsChangeSettings`, `TestTheSelectedSettingShowsItsArrows`). `enter` opens it as anything else. What has to be typed, and how many backups are kept, as files are deleted by that, only change there. So does what lets AI agents change the server, and turning that on asks first (`TestLettingAgentsActAsksFirst`).
- **The hints show the keys that work where you are**, and only those; a tap on one presses it (`TestHintsShowTheKeysThatWork`). They're the same in every design (`TestEveryDesignHasTheSameKeys`).
- **A message is in the row above them**, on a phone above the pages, and never covers them (`TestMessagesAreAboveTheKeys`).
- **A key means one thing.** `/` is Find on every page, also on Logs, where `f` filters the lines (`TestSlashFindsEverywhere`); the last row ends with `/ find  ? keys` on every page, and with details open, and drops other keys first. The filter is typed where its hint is (`TestFilterIsTypedInPlace`).
- **Find** (`/`) floats over the page, because it's a question you ask, not a place you go to. It finds things to do, pages, things, the sections of the settings and each setting, each kind under its own heading. Each opens as it does from its page, and a section, which is a place and not a thing, is gone to: its name is at the top with its first row lit (`TestFindHasSettingsSections`, `TestFindGoesToSettingsSections`).

## Details

- **They open the same way for every item of every page**: in a popup, and on a phone as a page of their own. `esc` closes them everywhere, and so does a tap on the `✕` or **Close** in their head. You land on the item you opened (`TestDetailsOpenTheSameWayEverywhere`, `TestDetailViewsCloseWithTheirX`).
- **`[` and `]` go to the next one** without closing it, through the list it was opened from, and stop at its ends; so do the arrows in the head (`TestJumpingBetweenDetails`).
- **They hold the same things in the same order**: the title and how it is, what it means, charts, facts, the rest, and the buttons at the bottom, which stay in sight while the rest scrolls.
- **A fact that opens something lights up** with the arrows like a row does, and `enter` opens it; `esc` comes back (`TestFactsThatOpen`).
- **Letters choose actions inside details**, never from the list, where they mean something else (`TestLettersOnThePageDontReachItems`). No two actions share one, and none takes a letter that moves around (`TestLettersAreTheirOwn`).
- **What changes the server asks first**, with Cancel lit (on a phone nothing), and letters can't answer (`TestActionsAskFirst`). So `enter` twice by accident changes nothing (`TestDangerNeverStartsFocused`).
- **On a phone nothing is lit until you choose it**: not on a page, in details, in a question, in the menu or in Find. You tap there, and a lit row or button reads as chosen. `enter` does nothing then, and the first arrow or `tab` lights the first (`TestNothingIsLitOnAPhone`). While you type, `enter` ends it as in any field.
- **The first button is lit** on anything wider; with nothing to do, the first row that opens, or else Close (`TestFirstButtonIsLit`).
- **What a button does decides where it is and what colour it has**, in one table for all of opsie (`internal/health/effect.go`), never button by button. What's called for now comes first; then from what only opens something to what can't be undone. What's called for, what interrupts, and what ends or destroys something each have a colour, and the question that follows has it too (`TestEveryFixHasAnEffect`, `TestArrange`, `TestButtonsGoFromHarmless`, `TestPalettesRead`).
- **A button is a verb, or a few words**: the details it's in say of what. Its question, Find and the list of jobs say it in full (`TestButtonsAreShort`).
- **The keys are details** like anything else: `?` opens them over what's open, and going back goes back there (`TestKeysAreDetails`).
- **Names in Settings are nouns**, one or two words; where one needs its section to make sense, Find and its details say it in full (`TestSettingsHaveShortNames`).
- **Descriptions are short, and rare.** One says what the name and value don't, in a sentence or two; most things need none. The list of settings has names and values only (`TestDescriptionsAreShort`).

## Actions

- **An action says what came of it**, in words and in the colour of how things are, never just "working…" and then nothing. Checking everything again ends by naming what's fine now, what's new, or that nothing changed (`TestCheckSaysWhatItFound`).
- **Every action is a job, and works the same way.** Restarting, updating, stopping, sending a test alert, packing up for a move: each one runs as a job with its steps, in the details it was asked from (`TestEveryActionIsAJob`).
  - **It shows its steps as it goes**: what each one does, how long it took, and the last line it printed, like Docker's download progress (`TestJobShowsWhatItPrints`). Before it starts, it says what goes out while it runs, such as the sites behind a tunnel.
  - **Done means it works.** After the change comes a check: the container runs and is healthy, the tunnel is connected, the sites behind it answer, the service is active. It ends with what it found and how long it was out (`TestActionRunsAsAJob`).
  - **Esc leaves it running.** The pages' row says what runs, and what came of it until you've seen its details (`TestActionRunsAsAJob`).
  - **One at a time.** A second action waits its turn and says so (`TestSecondActionQueues`). **Stop after step** finishes the step it's on and goes no further (`TestStopAfterThisStep`).
  - **A failure stops there**, and says which step, why, and the last lines the container wrote. What was waiting is held until you say **Continue** or **Discard rest**. **Retry** runs at once, and after an update **Roll back** to the version it ran before (`TestFailureHoldsTheRest`).
  - **Every job is kept**, and opens to its steps and what it printed, after opsie is closed too (`TestRunsAreKept`). An action that removes its thing leaves its details on the job's record (`TestRemovingShowsItsRun`).
- **Old findings say they're old.** opsie opens with what it found the last time, so the pages are full at once, and says how old that is ("Last seen 2h ago, checking again…") until the checks are in (`TestLaunchShowsLastSeen`). That goes for every page, not only the checks (`TestEveryPageIsRemembered`), and reading something again leaves the last reading in sight (`TestMeasuringKeepsTheLast`).

## Charts

- **A column is the highest it reached in its stretch**, so a short spike isn't averaged away (`TestColumnsKeepTheHighest`).
- **A live chart ends with the reading now**: its last column goes up and down with the figure, and the day is whole in the ones before it (`TestLiveChartsEndNow`). Before there's a recorded day a chart is the latest readings, a column each, which move over for a new one (`TestRollingChartsMoveOver`).
- **Graphs are live, or of the last 12 or 24 hours** (`h`, or a tap on what says so under them), on every page alike, and it's remembered. Live is the default (`TestGraphRanges`). Going back in time from live shows the day, and now is live again (`TestLiveGraphsGoBackInTime`); what's older than 12 hours is still in reach from them (`TestTwelveHoursReachTheDay`). How full a disk is has its week whatever is chosen, as it hardly changes in a day (`TestStorageKeepsItsWeek`).
- **An area is an amount.** A chart is as full, and a line in a list as long, as its value is of what it can be, never decoration (`TestAreaIsAnAmount`, `TestLinesAreAmounts`).
- **History in details** starts with what the page's graphs show, with a button that goes on: live, the last hour, 12 hours, 24 hours, 7 days. It has the average and the highest with when it was (`TestHistoryCharts`). Before there's any, it's what opsie has seen since it opened, with the button that turns the background checks on (`TestNoHistoryOffersTheChecks`).
- **Agents are told apart** by their companies' colours (`TestAgentsAreToldApart`).
- **Colour says how something is** past its warning or problem line. What colour that is belongs to the design; opsie only says the level.

## Motion

- **What's measured glides to its new reading; nothing else moves.** Figures, charts, bars and lines go from what was on the screen to what it is now, in under half a second, and then stand still until the next reading, so there's time to read them (`TestReadingsGlide`). A reading that comes in on the way goes on from where things are (`TestGlideTurnsOnTheWay`).
- **Another page, or other details, are there at once**, whole, with nothing moving in (`TestSwitchingDoesntMove`, `TestAnotherPageIsThereAtOnce`, `TestPagesAreKeptWarm`).
- **An answer to a key is quick.** What going to another time changes gets there in a sixth of a second.
- **Everything live is read at the same moment**, so the screen changes once and not bit by bit.
- **Rows keep their places** unless what they're in order by really changed (`TestOrderIsSteady`).
- **It can be turned off**, in Settings under Customize: readings are then there at once (`TestMotionCanBeOff`), and charts still move on with each (`TestChartsMoveOnWithoutMotion`).
- **No frames are drawn while nothing moves** (`TestFramesOnlyWhileSomethingMoves`).

## Exceptions

1. **On Logs the first tap selects a line and the second opens it**, where elsewhere a tap opens (`TestTapOpensResult`, `TestDesignedTaps`): the line selected is the one shown whole, and none is while the page follows the newest (`TestTapOnALogLineSelects`).
2. **Among tiles, which only Blocks has on Services, `↑` `↓` go to the one above or below, and `←` `→` to the next**, where elsewhere `↑` `↓` go through everything and `←` `→` through time: they're beside each other, and an arrow that goes another way than it points is worse. They're about now, so there's no time to move through. They stop at the edges, and every tile is in reach (`TestTilesAreAGrid`).
3. **On Settings `←` `→` change what's selected**, where elsewhere they go through time: nothing there has a time, and the owner asked for it. The hints say so on every row where they do something, and on no other (`TestArrowsChangeSettings`, `TestHintsShowTheKeysThatWork`). Choices there go round, where elsewhere nothing loops: there are only a few, all in sight of each other, and with two either arrow is a switch.
