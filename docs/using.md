# Using opsie

opsie organizes your server into ten pages: **Overview**, **CPU**, **Memory**, **Network**, **Storage**, **Services**, **Logs**, **Security**, **Agents**, and **Settings**.

Issues that need your attention appear first on **Overview** and at the top of their matching page.

## Keyboard and mouse controls

| Key | Action |
|---|---|
| `1`–`9`, `0` | Open a page (`0` is Settings) |
| `tab` / `shift+tab` | Go to the next or previous page |
| `/` | Open Find to search anywhere |
| `↑` `↓` or `k` `j` | Move selection up or down |
| `PgUp` `PgDn` | Scroll 15 rows (`space` also scrolls down) |
| `g` `G` or `home` `end` | Jump to the first or last item |
| `enter` | Open the selected item |
| `←` `→` | Move through time on chart pages and in details with charts; select tiles that are side by side; change the selected value in a section of Settings |
| `h` | Switch chart range: `live`, `1h`, `12h`, `24h`, or `7d` |
| `[` `]` | Jump to the previous or next event; with an item open, switch to the previous or next item |
| `esc` | Go back one step, clear a filter, or return to the current time |
| `l` | Open logs for the selected container or service |
| `r` or `F5` | Refresh all checks immediately and report changes |
| `?` | Show all keyboard shortcuts |
| `q` | Quit opsie (asks first while an action is running) |

The bottom bar displays the active keys for your current view. Mouse and touch work everywhere:

- Click or tap a row to open it (on **Logs**, the first tap selects and expands the line; the second opens what wrote it).
- Click or drag along any chart to inspect a past time.
- Click actions, range labels, and bottom hints.
- Use the scroll wheel to scroll lists and details.

## Charts and time travel

### Graph ranges

Charts show the last hour by default. Press `h` (or tap the range label under the charts) to switch between `live`, `1h`, `12h`, `24h`, and `7d`. The selection applies to all pages and to details, and saves to **Settings → Customize → Graph range**.

On `live`, each column is a new sample, and columns roll left as data arrives. Live charts start empty when you launch opsie. The details of apps, containers, and services have live charts too.

Exceptions:

- **Storage** always displays 7 days for disk fullness. `h` toggles disk read/write speed between live and 7 days.
- **Security** always displays the last 24 hours of failed logins.
- Apps, containers, services, and sites have history for the last 24 hours only.

### Moving through time

If [background checks](background-checks.md) are enabled, opsie records history for time travel:

- Press `←` or `→`, click a chart, or drag horizontally across a chart to inspect any point in the past 7 days. On a live chart, this shows the last hour. This works in details too.
- One press moves 1 minute in `1h`, 5 minutes in `12h`, 10 minutes in `24h`, and 1 hour in `7d`. The figures show the highest value in that time.
- A click goes to the peak of the column you clicked.
- Go back past the start of a chart to see the next longer range. When you return to the present, the charts show your range again.
- Press `[` or `]` to jump directly to recorded spikes, restarts, or alerts.
- Figures, charts, and per-app rankings update to show that moment. Tables without historical data stay current and say so.
- Press `esc` (or change pages) to return to the present.

## Find (`/`)

Press `/` on any page and type part of a name or action, such as `restart blog`, `ssh`, or `quiet hours`. Find searches actions, pages, items, settings sections, and individual settings. Select a result with `↑`/`↓` and press `enter`. Any action that modifies the server still asks for confirmation.

## Details and actions

Press `enter` on any item to open its card. The card is a popup on desktop terminals and a full screen on phones. It shows:

1. The title and current status
2. Live readings, such as CPU and memory
3. A short explanation
4. What you can do, with what comes of each action beside its name

The first choice is **Details** (`d`). It shows all information about the item: history charts, facts, links, and the last log lines. In the details:

- Press `h` to change the range of the charts, for these details only. The line under the title shows the range.
- Press `←` or `→` to move the charts through time.
- Press `[` or `]` for the previous or next item. The line under the title shows your position, such as `‹ 3 of 12 ›`. Cards have this too.
- Press `enter` on a highlighted fact or row to open it.
- Press `esc` to go back to the card.

If there is nothing to do about an item, or if the item is a list, it opens with all its information.

### Order and colors

An action is always in the same place, in one of these groups:

1. **Look:** details, logs, shell, folder, backups
2. **Run:** start, restart, stop
3. **Change:** update, rebuild, remove
4. **Later:** snooze

A color at the left edge shows the effect of an action:

- **No color:** the action interrupts nothing.
- **Amber:** the action interrupts something for a short time, such as a restart.
- **Red:** the action stops or deletes something.
- **Accent color and *suggested*:** opsie recommends the action (mint in Blocks and Ribbon, sky-blue in Horizon).

Each action has a letter. The letter works only while the item is open, and it is the same everywhere: `l` is always logs, and `r` is always restart. You can also select an action with `↑`/`↓` and press `enter`.

Every action that changes the server asks first and shows its steps. **Cancel** is selected by default. Select another choice with `↑`/`↓` and press `enter`, or press its letter. Letters and taps work only after a half-second pause, which prevents accidental changes.

### Running actions

When you run an action (such as updating or restarting an app), the same screen shows each step live with its time and the command output. After the change completes, opsie verifies that the service or container is healthy and reports total downtime.

- Press `esc` to close the screen. The action continues, and a bar at the bottom of every page shows its progress and result. Press `p` or tap the bar to open the action again.
- Starting a second action queues it automatically. The bar shows how many actions wait, and the open screen lists them.
- Select **Stop after this step** to run no further steps.
- If a step fails, opsie stops, shows the error and recent container logs, and holds back queued actions. **Retry** continues from the failed step, or repeats the change if only the check after it failed. **Roll back** returns a failed update to the previous images. An update that worked [can be rolled back](docker.md#roll-back-after-an-update) too. **Continue** runs the held actions, and **Discard rest** removes them.
- If you quit while an action is running, opsie asks first. The current step finishes in the background. Later steps and queued actions do not run.
- If your connection drops, the current step also finishes. The next time you open opsie, it shows how that step ended.
- Past actions are saved in `~/.local/state/opsie/runs.jsonl` and can be viewed in **Logs → opsie's own** or **Overview → Everything that happened**.

## Logs

The **Logs** page merges the systemd journal, all Docker container logs, and opsie's own action history into one live stream, newest lines at the top.

- Starts with the newest 2,000 lines and loads older lines as you scroll (up to 20,000).
- Formats structured JSON log lines into readable text with the message first.
- Moving down pauses live following and expands the selected line to full length. Press `g` to return to the top and resume following.
- Use `←`/`→` or click the chart to jump to a time window.
- Press `i` on a line to hide what wrote it, such as a busy app. The title shows how many are hidden. Press `s` to see them, and select one to show it again. A hidden log is still complete when you open it alone. You can also tick them in **Settings → System → Hidden logs**.
- opsie leaves out the `sudo` lines about its own start.

| Key | Action on Logs |
|---|---|
| `f` | Filter by text or source name (`esc` clears the filter) |
| `v` | Toggle errors-only view |
| `e` / `E` | Jump to the next or previous error (`]` and `[` also work) |
| `s` | Choose a single log source (`esc` returns to all logs) |
| `o` | Show opsie's own action log and audit log |
| `i` | Hide what wrote the selected line |
| `enter` | Open the service or container that wrote the line |

## Startup, performance, and focus

- **Instant startup:** On launch, opsie immediately displays the last-seen state from `~/.local/state/opsie/last-seen.json` (marked with its age) and loads recorded history from binary sidecar files, then swaps in fresh server readings within a fraction of a second.
- **Lazy agent scanning:** AI agent session logs are read only when you open the **Agents** page (or the phone menu), keeping startup fast and memory usage low.
- **Unfocused terminals:** When your terminal window loses focus, opsie pauses animations and slows live polling to every 10 seconds until focus returns.

## Phone layout

Any SSH app that sends touch events as terminal mouse clicks works (such as Termius, Blink, or JuiceSSH).

Below 76 columns, opsie switches to phone layout:

- Content stacks into a single scrollable column.
- **Overview**, **CPU**, **Services**, and **Logs** appear in a bottom bar.
- **Other** (or `m`) opens the remaining pages with a summary reading for each.
- Cards, details, and confirmations fill the full screen, with rows large enough to tap.
- Nothing is preselected until you tap or press an arrow key.

Rotate the phone horizontally to switch back to the top navigation bar.

## Slow connections

On a slow connection, opsie skips frames so that it stays quick. Two things help more:

- **Turn on compression in SSH**: `ssh -C server`, or `Compression yes` for the server in `~/.ssh/config`. A page then takes about a third of the data.
- **Use the `blocks` design.** Its pages are the smallest of the three.

## Designs

opsie requires a true-color terminal (supported by nearly all modern terminal emulators).

Open **Settings → Customize → Design** to choose from three designs:

- **`blocks`** (default) — Solid color panels and a responsive tile grid for Docker apps on Services.
- **`ribbon`** — Gradient ribbons, hatched tracks, and a ribbon list for apps on Services.
- **`horizon`** — Sky-and-hill landscape charts and layered app hills on Services.

All three designs show the same information and use the same keys.
