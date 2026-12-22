# Design rules

This document defines how opsie behaves on every page, at every screen size, and in every [design](../internal/design/README.md). Any exception must have a clear reason, be listed under [Exceptions](#exceptions), and have a test.

For the full page-by-page specification, see [behaviour.md](behaviour.md). Each visual design has its own spec: [Blocks](../internal/design/blocks/SPEC.md), [Ribbon](../internal/design/ribbon/SPEC.md), and [Horizon](../internal/design/horizon/SPEC.md).

## Core principle: consistency

Every interaction gives the same result everywhere. The same key, tap, or gesture does the same thing on every page, for every item, at every size. Inconsistent behavior is a bug.

## Pages

- **A page is a list of items.** Selecting an item and pressing `enter`, or tapping it, opens it. Pages have no standalone buttons; actions are on the card that opens (`TestPagesHaveNoButtons`).
- **Selection does not loop.** `↑` and `↓` move through all items in one order, identical across designs and screen sizes, and stop at the first and last items (`TestArrowsNeverLoop`).
- **Pages start at the top.** Opening a page highlights the first row of its lists (nothing is preselected on a phone). Tiles are highlighted only after user input (`TestServicesStartsOnItsList`). Closing what you opened returns focus to its item (`TestPagesStartAtTheTop`).
- **Selection follows its item.** When a list updates, selection stays on the same item (`TestSelectionFollowsItsItem`).
- **Charts sit at the top with nothing above them** (`TestChartsAreAtTheTop`). Services shows apps at the top according to the active design: tiles in Blocks, a list in Ribbon and Horizon (`TestServicesTiles`, `TestAppsAsAList`). When drawn as tiles, every row has an equal number of tiles at any width; *All apps* and *System* join as summary tiles when needed (`TestTileRows`).
- **Side-by-side sections have equal width** and fill their rows at every width (`TestSections`, `TestOverviewLinesUp`).
- **Page names stay calm.** Tab labels never change color to signal errors; Overview shows what needs attention (`TestTabsStayCalm`).
- **The scrollbar auto-hides.** It appears only while scrolling and for 3 seconds afterward, without shifting content (`TestScrollBarComesAndGoes`).
- **The phone navigation bar stays still.** Highlighting or opening an item never shifts labels in the phone bar (`TestPhoneBarStaysPut`).
- **Problems appear first.** Items that need attention appear worst-first on Overview and on their own page, using the same style. Warnings that say the same thing share one row that opens to each of them; problems never do (`TestAlikeWarningsShareARow`). Overview shows the worst five plus a row that opens the rest. Opening an item on Overview opens it in place with a button to jump to its page (`TestOverviewListsWhatNeedsYou`, `TestOpenPage`, `TestDesignedItemsOpen`).
- **Tables on a page align their columns** (`TestTablesLineUp`).
- **Each app gets a distinct color** derived from its name (`TestDistinctColors`).
- **Every chart page has a time cursor.** `←`, `→`, clicking a chart, or dragging along a chart moves through time—including from live charts—identically across designs (`TestDragThroughTime`). `[` and `]` jump between events. Figures update for that moment. Pressing `esc` or leaving the page returns to now (`TestTimeMachine`). Without recorded history, opsie states why time travel is unavailable (`TestNoDayNoTimeMachine`).
- **Each thing appears once.** A failed service is with what needs you, not also in the services list (`TestFailedServiceIsThereOnce`).
- **Phones never cut what needs you.** Names and what is wrong wrap onto as many rows as they need (`TestPhoneCutsNothingThatNeedsYou`).
- **Phones can reach every page** via the bottom bar or the menu (`m`) (`TestPhoneReachesEverything`).
- **Related items stay together.** Ports live with firewall rules on Security, disk consumers live on Storage, and all backup settings live in one Settings section. Settings live with the feature they control (`TestWhereThingsAre`).
- **All settings appear directly on the Settings page** under alphabetically ordered section headers (`TestSettingsAreOnThePage`).
- **`←` and `→` adjust inline settings.** Choices cycle continuously; numbers stop at their limits. Selected adjustable rows display `<` and `>` arrows that can be tapped without shifting the value (`TestArrowsChangeSettings`, `TestTheSelectedSettingShowsItsArrows`). `enter` opens any setting. Free-text fields, backup retention counts, and AI agent action permissions never change with arrows, and enabling agent actions asks for confirmation (`TestLettingAgentsActAsksFirst`).
- **The hint bar shows only active keys** for the current context, and tapping a hint triggers it (`TestHintsShowTheKeysThatWork`, `TestEveryDesignHasTheSameKeys`).
- **Status messages appear above the hint bar** (or above the page bar on a phone) and never cover hints (`TestMessagesAreAboveTheKeys`).
- **Each key has one meaning.** `/` opens Find everywhere, including on Logs where `f` filters lines (`TestSlashFindsEverywhere`). The hint bar ends with `/ find  ? keys` on every page and detail view. The Logs filter is typed in place on the hint row (`TestFilterIsTypedInPlace`).
- **Find floats over the page.** Pressing `/` searches actions, pages, items, settings sections, and individual settings, grouped by type. Choosing a settings section jumps directly to it with its first row selected (`TestFindHasSettingsSections`, `TestFindGoesToSettingsSections`).

## Cards and details

- **Every item opens as a card.** A card says what the item is, how it is, and what you can do about it. The first choice, **Details**, opens the complete information (`TestWhatOpensIsACard`). There are three exceptions:
  - A card that has room for everything has no **Details**.
  - An item with nothing to do about it opens as its details.
  - A list, such as the backups of an app, opens complete, with the choices below it.
- **Cards and details open the same way everywhere:** as a popup on desktop and as a full page on a phone (`TestDetailsOpenTheSameWayEverywhere`).
- **`esc` goes back one step:** from the details to their card, then to where you opened the card. **Close**, **Back**, `✕`, and a tap beside the popup do the same (`TestDetailsAreBehindTheCard`, `TestDetailViewsCloseWithTheirX`).
- **`[` and `]` step between sibling items** without closing the popup, stopping at the list ends (`TestJumpingBetweenDetails`). A card is followed by a card, and details by details.
- **Both follow one layout order.** A card has its title and status, live readings, an explanation, and the choices. Details have title and status, explanation, charts, facts, and extra content. All text on a card has a contrast of at least 4.5 (`TestEveryDesignDrawsCards`).
- **Interactive facts highlight and open** with `↑`/`↓` and `enter`, and `esc` returns (`TestFactsThatOpen`).

## Choices

- **A choice is always in the same place.** Choices have fixed groups: look, run, change, and snooze. In each group they go from harmless to destructive. The state of the item never moves them (`TestArrange`, `TestChoicesAreWhereTheyAlwaysAre`).
- **Each choice says what comes of it**, in a few words beside its name (`TestEveryFixSaysWhatComesOfIt`, `TestCardsSayItAll`).
- **Order, words, and color come from one shared table** (`internal/health/effect.go`, `TestEveryFixHasAnEffect`). The choices in a question carry the same severity color at their edge.
- **At most one choice is *suggested***, when something calls for it. A choice that ends or destroys something never is (`TestChoicesAreWhereTheyAlwaysAre`).
- **The first item is lit when something opens:** **Details** on a card, the current option of a setting, or the first row that opens (`TestFirstIsLit`). `enter` on it never changes the server without a question.
- **Arrows go down through everything there is, and stop at the ends.** `tab` also reaches **Close** or **Back** (`TestArrowsGoDownTheChoices`).
- **An action has the same letter everywhere** (`TestLettersAreTheSameEverywhere`). Letters work only when an item is open, never from a page list (`TestLettersOnThePageDontReachItems`). They do not conflict with each other or with navigation keys (`TestLettersAreTheirOwn`).
- **Server changes ask first.** **Cancel** is lit when the question opens (nothing is on a phone), so pressing `enter` twice changes nothing. Shortcut letters and taps answer only after half a second without a key or a tap, so holding a key down, or a double click, changes nothing either (`TestActionsAskFirst`, `TestDangerNeverStartsFocused`, `TestLettersNeedCalm`).
- **Nothing is preselected on a phone:** not on pages, cards, confirmations, menus, or Find. Pressing `enter` does nothing until an arrow key or `tab` selects an item (`TestNothingIsLitOnAPhone`). Text inputs still accept `enter` to submit.
- **Names of choices are short verbs** (at most a few words). Questions, Find results, and job records use the full description (`TestButtonsAreShort`).
- **Key help (`?`) opens like any other item** and returns to whatever was open (`TestKeysAreDetails`).
- **Setting names are short nouns** (`TestSettingsHaveShortNames`). Descriptions are rare and concise (`TestDescriptionsAreShort`).

## Actions

- **Actions report outcomes clearly** in text and status color. Manual refreshes state what changed (`TestCheckSaysWhatItFound`).
- **Every action has one screen**, from the question to the result. Its title, steps, output, and choices stay in place as it goes from one to the next (`TestActionsStay`, `TestEveryDesignDrawsActions`). All text on it has a contrast of at least 4.5 (`TestActionsCanBeRead`).
- **A bar shows the action on every page** while its screen is closed: what it does, which step it is on, how long it has taken, and how many actions wait. `p` or a tap opens it. It stays until you have seen the result (`TestEveryDesignDrawsTheBar`, `TestActionRunsAsAJob`). An app's tile or row shows the same in place of its state (`TestTileSaysWhatIsDone`, `TestTilesSayWhatIsDone`).
- **Every action runs as a tracked job** (`TestEveryActionIsAJob`):
  - Shows each step with its time, and what it prints (`TestJobShowsWhatItPrints`). The output follows its last line until you scroll (`TestOutputFollows`).
  - Names itself the same way throughout: *Restart photos?*, *Restarting photos*, *Restarted photos*, *Couldn't restart photos* (`TestEveryActionCanBeSaid`).
  - Runs a verification check after the change (container health, tunnel connection, site response, service status) and reports downtime (`TestActionRunsAsAJob`).
  - Keeps running when you press `esc`. Opening what it is done to shows the action first, until you have seen the result (`TestClosingAnActionGoesBack`, `TestOpeningShowsTheAction`).
  - Queues additional actions one at a time, with **Stop after this step** available (`TestSecondActionQueues`, `TestStopAfterThisStep`).
  - Stops on failure, displays the failing step and recent container logs, holds queued jobs until you choose **Continue** or **Discard rest**, and offers **Retry** or **Roll back** (`TestFailureHoldsTheRest`). **Retry** continues from the step that failed, or repeats the change if only the check after it failed (`TestRetryGoesOnFromTheStep`).
  - Asks before quitting while a job runs, and says what happens to it (`TestQuitAsksWhileSomethingIsDone`, `TestQuitSaysWhatHappens`).
  - Finishes the current step if opsie closes or the connection drops, then shows the result the next time opsie opens (`TestChangesAreSeenThrough`, `TestLeftJobIsPickedUp`).
  - Persists every job record to disk so you can inspect past runs later (`TestRunsAreKept`, `TestRemovingShowsItsRun`).
- **Cached data states its age.** On launch, opsie immediately fills every page with last-seen data and shows how old it is until fresh checks finish (`TestLaunchShowsLastSeen`, `TestEveryPageIsRemembered`, `TestMeasuringKeepsTheLast`).

## Charts

- **Columns preserve peak values** in each bucket so short spikes are not averaged out (`TestColumnsKeepTheHighest`).
- **Live charts end at the current reading** (`TestLiveChartsEndNow`). Without recorded history, charts roll left as new samples arrive (`TestRollingChartsMoveOver`).
- **Graph ranges are uniform (`live`, `12h`, `24h`).** Pressing `h` or tapping the range label switches the range across all pages and saves the choice. Live is the default (`TestGraphRanges`). Time travel from a live chart switches to the 24-hour history and returns to live at now (`TestLiveGraphsGoBackInTime`, `TestTwelveHoursReachTheDay`). Disk fullness always shows 7 days (`TestStorageKeepsItsWeek`).
- **Visual area represents actual magnitude**, never decoration (`TestAreaIsAnAmount`, `TestLinesAreAmounts`).
- **Detail history charts** start with the active range and let you cycle through live, 1h, 12h, 24h, and 7d, showing average and peak values (`TestHistoryCharts`, `TestNoHistoryOffersTheChecks`).
- **AI agents use their vendor colors** (`TestAgentsAreToldApart`).
- **Threshold colors come from the active design** based on warning and problem levels supplied by opsie.

## Motion

- **Only measured values animate.** Figures, chart columns, bars, and meters glide smoothly to each new reading in under 0.5 seconds, then rest (`TestReadingsGlide`, `TestGlideTurnsOnTheWay`).
- **Page and detail switches are instant** with no entry animation (`TestSwitchingDoesntMove`, `TestAnotherPageIsThereAtOnce`, `TestPagesAreKeptWarm`).
- **Key responses are fast.** Moving through time settles in 160 ms.
- **Live metrics update on one beat** so the screen refreshes once per reading.
- **List rows stay steady** unless their sort order changes meaningfully (`TestOrderIsSteady`).
- **Animations can be disabled** in Settings under Customize (`TestMotionCanBeOff`, `TestChartsMoveOnWithoutMotion`).
- **Idle screens draw zero frames** (`TestFramesOnlyWhileSomethingMoves`).

## Exceptions

1. **Logs tap behavior:** The first tap on a log line selects and expands it; the second tap opens its details (`TestTapOpensResult`, `TestDesignedTaps`, `TestTapOnALogLineSelects`).
2. **Blocks tile grid navigation:** On Services in the Blocks design, `↑`/`↓` move vertically between tile rows and `←`/`→` move horizontally between tiles. Tiles show live state only, so time navigation does not apply there (`TestTilesAreAGrid`).
3. **Settings inline arrows:** On Settings, `←` and `→` change the selected setting instead of moving through time, and finite choice lists loop (`TestArrowsChangeSettings`, `TestHintsShowTheKeysThatWork`).
