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
| `enter` | Open details for the selected item |
| `←` `→` | Move through time on chart pages; change the selected value on Settings |
| `h` | Switch chart range: `live`, `12h`, or `24h` |
| `[` `]` | Jump to the previous or next event; with details open, switch to the previous or next item |
| `esc` | Close details, clear a filter, or return to the current time |
| `l` | Open logs for the selected container or service |
| `r` or `F5` | Refresh all checks immediately and report changes |
| `?` | Show all keyboard shortcuts |
| `q` | Quit opsie (asks first while an action is running) |

The bottom bar displays the active keys for your current view. Mouse and touch work everywhere:

- Click or tap a row to open it (on **Logs**, the first tap selects and expands the line; the second opens its details).
- Click or drag along any chart to inspect a past time.
- Click buttons, range labels, and bottom hints.
- Use the scroll wheel to scroll lists and details.

## Charts and time travel

### Graph ranges (`live`, `12h`, `24h`)

On **Overview**, **CPU**, **Memory**, and **Network**, charts show live readings by default. Each column is a new sample, and columns roll left as data arrives.

Press `h` (or tap the range label under the charts) to switch between `live`, `12h`, and `24h`. The selection applies to all pages and saves to **Settings → Customize → Graph range**. Live charts start empty when you launch opsie.

Exceptions:

- **Storage** always displays 7 days for disk fullness. `h` toggles disk read/write speed between live and 7 days.
- **Security** always displays the last 24 hours of failed logins.

### Moving through time

If [background checks](background-checks.md) are enabled, opsie records history for time travel:

- Press `←` or `→`, click a chart, or drag horizontally across a chart to inspect any point in the past 24 hours (or 7 days on Storage). Dragging on a live chart switches temporarily to 24-hour history.
- Press `[` or `]` to jump directly to recorded spikes, restarts, or alerts.
- Figures, charts, and per-app rankings update to show that moment. Tables without historical data stay current and say so.
- Press `esc` (or change pages) to return to the present.

## Find (`/`)

Press `/` on any page and type part of a name or action, such as `restart blog`, `ssh`, or `quiet hours`. Find searches actions, pages, items, settings sections, and individual settings. Select a result with `↑`/`↓` and press `enter`. Any action that modifies the server still asks for confirmation.

## Details and actions

Pressing `enter` on any item opens its details—as a popup on desktop terminals and as a full screen on phones.

Details always follow the same order:

1. Title and current status
2. Plain-language explanation
3. History charts (press `h` inside details to cycle through live, 1h, 12h, 24h, and 7d)
4. Key facts (highlighted links can be opened with `enter`)
5. Recent log lines (where applicable)
6. Action buttons pinned to the bottom

### Button colors and safety

Buttons appear in order of impact:

- **Recommended action** (when one applies): highlighted in the design's accent color (mint in Blocks and Ribbon, sky-blue in Horizon).
- **Normal actions** (view logs, open shell, inspect): neutral button color.
- **Interrupting actions** (restart, reload): amber.
- **Destructive actions** (stop, remove, delete, reboot): red.

Each button shows a single-letter shortcut that works only while the detail view is open. Use `←`/`→` or `tab` to select a button and `enter` to run it.

Every action that changes the server asks first and shows its steps. **Cancel** is selected by default. Select another choice with `↑`/`↓` and press `enter`, or press its letter. Letters and taps work only after a half-second pause, which prevents accidental changes.

### Running actions

When you run an action (such as updating or restarting an app), the same screen shows each step live with its time and the command output. After the change completes, opsie verifies that the service or container is healthy and reports total downtime.

- Press `esc` to close the screen. The action continues, and a bar at the bottom of every page shows its progress and result. Press `p` or tap the bar to open the action again.
- Starting a second action queues it automatically. The bar shows how many actions wait, and the open screen lists them.
- Select **Stop after this step** to run no further steps.
- If a step fails, opsie stops, shows the error and recent container logs, and holds back queued actions. **Retry** continues from the failed step, or repeats the change if only the check after it failed. **Roll back** returns a failed update to the previous images. **Continue** runs the held actions, and **Discard rest** removes them.
- If you quit while an action is running, opsie asks first. The current step finishes in the background. Later steps and queued actions do not run.
- If your connection drops, the current step also finishes. The next time you open opsie, it shows how that step ended.
- Past actions are saved in `~/.local/state/opsie/runs.jsonl` and can be viewed in **Logs → opsie's own** or **Overview → Everything that happened**.

## Logs

The **Logs** page merges the systemd journal, all Docker container logs, and opsie's own action history into one live stream, newest lines at the top.

- Starts with the newest 2,000 lines and loads older lines as you scroll (up to 20,000).
- Formats structured JSON log lines into readable text with the message first.
- Moving down pauses live following and expands the selected line to full length. Press `g` to return to the top and resume following.
- Use `←`/`→` or click the chart to jump to a time window.

| Key | Action on Logs |
|---|---|
| `f` | Filter by text or source name (`esc` clears the filter) |
| `v` | Toggle errors-only view |
| `e` / `E` | Jump to the next or previous error (`]` and `[` also work) |
| `s` | Choose a single log source (`esc` returns to all logs) |
| `o` | Show opsie's own action log and audit log |
| `enter` | Open details for the service or container that wrote the line |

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
- Details and confirmations fill the full screen with large bottom buttons.
- Nothing is preselected until you tap or press an arrow key.

Rotate the phone horizontally to switch back to the top navigation bar.

## Designs

opsie requires a true-color terminal (supported by nearly all modern terminal emulators).

Open **Settings → Customize → Design** to choose from three designs:

- **`blocks`** (default) — Solid color panels and a responsive tile grid for Docker apps on Services.
- **`ribbon`** — Gradient ribbons, hatched tracks, and a ribbon list for apps on Services.
- **`horizon`** — Sky-and-hill landscape charts and layered app hills on Services.

All three designs show the same information and use the same keys.
