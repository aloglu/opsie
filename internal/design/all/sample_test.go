package all

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aloglu/opsie/internal/design"
)

// A made-up server, for the tests of every design and for looking at them:
//
//	FRAMES=/tmp/frames go test ./internal/design/all -run TestFrames
//
// writes each of these screens, in each design and at each size, to a file
// to print in a terminal.

func curve(n int, base float64, spells ...[3]float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		x := float64(i) / float64(n)
		v := base * (1 + .35*math.Sin(x*61)*math.Sin(x*23))
		for _, s := range spells {
			v += s[2] * math.Exp(-math.Pow((x-s[0])/s[1], 2))
		}
		out[i] = design.Clamp(v)
	}
	return out
}

func hours() (out []design.Tick) {
	for h := 1; h < 8; h++ {
		out = append(out, design.Tick{At: float64(h)/8 - .05, Text: fmt.Sprintf("%02d", h*3)})
	}
	return out
}

var (
	busy  = curve(288, .12, [3]float64{.1, .012, .5}, [3]float64{.5, .03, .25}, [3]float64{.73, .015, .6})
	level = curve(288, .31, [3]float64{.74, .03, .05})
	quiet = curve(288, .03, [3]float64{.1, .012, .85}, [3]float64{.74, .02, .3})
	drive = curve(288, .04, [3]float64{.1, .015, .6}, [3]float64{.5, .04, .2})
	now   = design.Moment{Live: true}
	then  = design.Moment{At: .73, When: "18:45", Event: design.Note{Text: "chat held the CPU over 60%", Level: design.Warn},
		Marks: []design.Mark{{At: .73, Level: design.Warn}, {At: .93, Level: design.Bad}}}
)

// sample is the first page, with some of everything on it.
func sample() *design.Screen {
	o := &design.Overview{
		Title: "One problem and a warning.",
		Needs: []design.Need{
			{ID: "need:a", Name: "photos", Say: "not answering since 00:21", More: "Killed 3 times at its 512M limit.", Level: design.Bad},
			{ID: "need:b", Name: "Storage", Say: "full on Tuesday", Level: design.Warn},
		},
		Charts: []design.Chart{
			{Kind: design.CPU, Name: "CPU", Figure: "97", Unit: "%", Note: "6 cores", Level: design.Bad, Values: busy, Warn: .8, Bad: .95, Page: "CPU", Key: "2", Hour: 1.2, Hours: 24, Ticks: hours()},
			{Kind: design.Memory, Name: "Memory", Figure: "3.5", Unit: "G", Note: "of 11.5G", Values: level, Warn: .9, Bad: .97, Page: "Memory", Key: "3", Hour: 1.2, Hours: 24, Ticks: hours()},
			{Kind: design.Network, Name: "Network", Figure: "1023", Unit: "K/s", Note: "top is 26M/s", Values: quiet, Page: "Network", Key: "4", Hour: 1.2, Hours: 24, Ticks: hours()},
			{Kind: design.Disk, Name: "Drive", Figure: "9.5", Unit: "M/s", Note: "top is 116M/s", Values: drive, Page: "Storage", Key: "5", Hour: 1.2, Hours: 24, Ticks: hours()},
		},
		Moment: then,
		Behind: []design.Ranking{{Kind: design.CPU, Title: "CPU", Rows: []design.Share{
			{ID: "app:chat", Name: "chat", Value: "169%", Part: 1}, {ID: "app:写真", Name: "写真", Value: "2.6%", Part: .02}, {ID: "app:wiki", Name: "wiki", Value: "0.0%"}}}},
		Events: []design.Event{{ID: "event:1", When: "23:33", Say: "photos was killed", Level: design.Bad}, {ID: "event:2", When: "18:45", Say: "chat held the CPU", Level: design.Warn, Here: true}},
		Also:   []design.Row{{ID: "also:1", Name: "SSH keys", Say: "1 key"}, {ID: "also:2", Name: "New images", Say: "2 images"}, {ID: "also:3", Name: "Sudo", Say: "on", Level: design.Warn}},
	}
	s := base("Overview")
	s.Selected, s.Overview = "need:a", o
	return s
}

func base(page string) *design.Screen {
	s := &design.Screen{Host: "harbor", Clock: "01:14",
		Hints: []design.Hint{{Key: "↑↓", Label: "select"}, {Key: "⏎", Label: "open"}, {Key: "/", Label: "find"}, {Key: "?", Label: "keys"}}}
	for i, n := range []string{"Overview", "CPU", "Memory", "Network", "Storage", "Services", "Logs", "Security", "Agents", "Settings"} {
		p := design.Page{ID: n, Key: fmt.Sprint((i + 1) % 10), Name: n, On: n == page, Main: i < 2 || i == 5 || i == 6}
		switch n {
		case "Memory":
			p.Say, p.Figure = "of 11.5G", "3.5G"
		case "Network":
			p.Say, p.Figure = "coming in", "1.7M/s"
		case "Storage":
			p.Say, p.Figure = "full on Tuesday", "74%"
		case "Security":
			p.Say, p.Figure = "failed logins, nobody got in", "444"
		case "Agents":
			p.Say, p.Figure = "Claude's week", "41%"
		case "Settings":
			p.Say = "3 updates, 1 backup not copied"
		}
		s.Pages = append(s.Pages, p)
	}
	return s
}

func amount(k design.Kind, v string, part float64) *design.Amount {
	return &design.Amount{Kind: k, Value: v, Part: part}
}

// tiles is a page of them, with a table under it.
func tiles() *design.Screen {
	s := base("Services")
	use := []design.Fact{{Name: "Memory", Value: "12M", Part: .4}, {Value: "↓ 1.2K/s"}, {Value: "↑ 1023K/s"}}
	s.Sheet = &design.Sheet{Moment: now, TilesTitle: "Apps", Tiles: []design.Tile{
		{ID: "app:photos", Name: "photos", Level: design.Bad, State: "down", Say: "not running"},
		{ID: "app:chat", Name: "chat", Level: design.Warn, State: "4 restarts", Figure: "2.5", Unit: "%", Of: "CPU", Facts: use, Day: busy},
		{ID: "app:wiki", Name: "wiki", State: "update", Figure: "0.0", Unit: "%", Of: "CPU", Facts: use},
		{ID: "app:long", Name: "an-app-with-a-long-name", State: "up 19h 47m", Figure: "400", Unit: "%", Of: "CPU", Facts: use},
		{ID: "app:cjk", Name: "写真サーバー", State: "up 3m", Figure: "12", Unit: "%", Of: "CPU", Facts: use[:1]},
		{ID: "app:new", Name: "new", Say: "running"},
		{ID: "sum:apps", Name: "All apps", State: "6", Figure: "415", Unit: "%", Of: "CPU", Facts: use, Sum: true},
		{ID: "sum:system", Name: "System", State: "the rest", Say: "reading…", Sum: true}},
		Tables: []design.Table{{Title: "Services", Rows: []design.Line{{ID: "unit:ssh", Name: "ssh", Text: "running"}}}}}
	s.Selected = "app:wiki"
	return s
}

// limits is a page with a table of them: one with all, one with a column
// that's empty, and one with none.
func limits() *design.Screen {
	s := base("Agents")
	limit := func(name string, part float64, l design.Level, till string) design.Limit {
		return design.Limit{Kind: design.Claude, Name: name, Value: fmt.Sprintf("%.0f%%", part*100), Part: part, Level: l, Till: till}
	}
	s.Sheet = &design.Sheet{Moment: now, Tables: []design.Table{{Title: "Limits", Note: "used, and when it starts over", Cols: []string{"5 hours", "Week"}, Rows: []design.Line{
		{ID: "agent:a", Name: "Claude Code", Limits: []design.Limit{limit("5 hours", .42, design.Calm, "in 3h 10m"), limit("Week", .76, design.Warn, "Sat 07:20")}, Sub: "as of 2h ago"},
		{ID: "agent:a:1", Name: "Claude Code, Opus", Limits: []design.Limit{{}, limit("Week", 1, design.Bad, "Sat 07:20")}},
		{ID: "agent:b", Name: "Codex", Text: "none recorded yet"}}}}}
	s.Selected = "agent:a"
	return s
}

// sheet is a page of tables with each kind of row in it.
func sheet() *design.Screen {
	s := base("CPU")
	row := func(name string, cpu, mem float64, of string) design.Line {
		return design.Line{ID: "pid:" + name, Name: name, Main: amount(design.CPU, fmt.Sprintf("%.1f%%", cpu), cpu/3), Also: amount(design.Memory, fmt.Sprintf("%.0fM", mem), mem/352),
			Side: of, Sub: "the command of " + name, Day: busy}
	}
	photos := row("photos", 1.9, 96, "")
	photos.Level, photos.Tag = design.Bad, design.Note{Text: "down", Level: design.Bad}
	wiki := row("wiki", .4, 90, "")
	wiki.Tag = design.Note{Text: "update", Level: design.Warn}
	s.Sheet = &design.Sheet{
		Charts: []design.Chart{
			{Kind: design.CPU, Name: "CPU", Figure: "13", Unit: "%", Note: "load 1.0 of 6", Values: busy, Warn: .9, Hour: 1.2, Hours: 24, Ticks: hours()},
			{Kind: design.CPU, Name: "Cores", Parts: []design.Part{{Name: "1", Value: "10%", Part: .1}, {Name: "2", Value: "18%", Part: .18}, {Name: "3", Value: "8%", Part: .08},
				{Name: "4", Value: "99%", Part: .99, Level: design.Bad}, {Name: "5", Value: "16%", Part: .16}, {Name: "6", Value: "0%"}}},
		},
		Moment: now,
		Note:   design.Note{Text: "photos was killed 3 times at its own limit", Level: design.Warn},
		Needs:  []design.Need{{ID: "result:photos", Name: "photos", Say: "down", More: "killed 3 times", Level: design.Bad}, {ID: "result:load", Name: "Load", Say: "9 of 6", Level: design.Warn}},
		Tables: []design.Table{
			{Title: "Processes", Note: "busiest first", Cols: []string{"CPU", "Memory", "Part of"}, Rows: []design.Line{photos, row("synapse", 2.5, 352, "chat"), row("navidrome", 1.5, 180, "music"), row("写真サーバー", 1.2, 29, "photos"), wiki, row("restic", 0, 0, "backup")}},
			{Title: "Limits", Cols: []string{"Used", "", "Starts over"}, Rows: []design.Line{
				{ID: "limit:a", Name: "Claude Code", Main: amount(design.Claude, "91% of week", .91), Wide: true, Level: design.Warn, Side: "Mon 19:00"},
				{ID: "site:a", Name: "photos site", Main: &design.Amount{Kind: design.Network, Value: "no answer", Off: true}, Also: amount(design.Disk, "9.1G", .8), Level: design.Bad}}},
			{Title: "Keys", Note: "2 keys", Rows: []design.Line{{ID: "key:a", Name: "laptop", Text: "ed25519, used 28m ago"}, {ID: "key:b", Name: "Debian", Text: "7 packages", New: true, Side: "today"}, {ID: "key:add", Name: "Add a key", Add: true}}},
			{Title: "Who got in", Empty: "Nobody but you."},
		},
	}
	s.Selected = "pid:photos"
	s.Detail = detail()
	return s
}

// sections is a page of those, and section one that's open.
func sections() *design.Screen {
	s := base("Settings")
	names := []string{"Agents", "Alerts", "Backups", "Customize", "MCP", "Monitoring", "System", "Updates"}
	rows := [][]design.Line{
		{{Name: "Spending alerts", Text: "on", Tone: design.On}, {Name: "Low balance", Text: "10%"}, {Name: "Claude plan limits", Text: "off", Tone: design.Off}},
		{{Name: "Channels", Text: "only in opsie", Said: true}, {Name: "Swap", Text: "84%, over 60%", Level: design.Warn}, {Name: "Weekly summary", Text: "not set", Tone: design.Unset}},
		{{Name: "Backed up", Text: "1 of 12 apps", Said: true}, {Name: "Retention", Text: "9 backups", Tone: design.Own}, {Name: "Encryption", Text: "off", Tone: design.Off}},
		{{Name: "Design", Text: "a design"}, {Name: "Animations", Text: "on", Tone: design.On}, {Name: "Graph range", Text: "12h", Tone: design.Own}, {Name: "Refresh interval", Text: "0.5 seconds"}},
		{{Name: "Remote access", Text: "on", Tone: design.On}, {Name: "Listen address", Text: "127.0.0.1:7337"}, {Name: "Passphrase", Text: "not set"}, {Name: "Routine fixes", Text: "off"}, {Name: "Destructive actions", Text: "off", Tone: design.Off}},
		{{Name: "Background checks", Text: "alerts failing", Level: design.Bad}, {Name: "Check interval", Text: "30 seconds"}},
		{{Name: "Apps folder", Text: "~/apps"}, {Name: "Clock", Text: "Buenos Aires"}, {Name: "Uptime", Text: "2d 5h"}},
		{{Name: "opsie", Text: "v1.10.0 is out", New: true}, {Name: "System packages", Text: "all the newest", Fine: true}},
	}
	says := map[string]string{"Alerts": "only in opsie", "Backups": "1 of 12 apps", "Updates": "1 update"}
	s.Sheet = &design.Sheet{Needs: []design.Need{{ID: "result:apps", Name: "11 apps aren't backed up", Say: "photos, chat, music", Level: design.Warn}}}
	for i, name := range names {
		s.Sheet.Sections = append(s.Sheet.Sections, design.Section{ID: "sec:" + name, Name: name, Say: says[name], Rows: rows[i], All: names})
	}
	s.Selected = "sec:Alerts"
	return s
}

func section() *design.Screen {
	s := sections()
	s.Detail = &design.Detail{ID: "sec:Alerts", Title: "Alerts", State: "only in opsie", Place: "3 of 9", Section: &s.Sheet.Sections[1], Lit: "level", Tables: []design.Table{
		{Title: "Thresholds", Cols: []string{"Over", "", "Now"}, Rows: []design.Line{
			{ID: "disk", Name: "Disk warning", Main: amount(design.Disk, "85%", .85), Wide: true, Side: "48%"},
			{ID: "swap", Name: "Swap warning", Main: amount(design.Memory, "60%", .6), Wide: true, Side: "84%", Level: design.Warn, Tag: design.Note{Text: "84%", Level: design.Warn}}}},
		{Title: "Rules", Noted: true, Rows: []design.Line{
			{ID: "level", Name: "Minimum level", Text: "warn", Sub: "warnings and problems", Turns: true, Less: true, More: true},
			{ID: "hours", Name: "Quiet hours", Text: "not set", Sub: "only problems get through", Tone: design.Unset},
			{ID: "hook", Name: "Webhook", Text: "https://example.com/a-hook/of/my-own", Sub: "a JSON POST", Tone: design.Own},
			{ID: "lists", Name: "Package lists", Text: "all the newest", Side: "checked 9h ago", Fine: true}}}}}
	return s
}

func detail() *design.Detail {
	return &design.Detail{ID: "pid:photos", Title: "photos", State: "not answering since 00:21", Level: design.Bad, Moment: now,
		About: []string{"Killed 3 times since 23:33 for reaching " + design.Caution.Say("its 512M memory limit") + ". Nothing has answered on its port since 00:21."},
		Charts: []design.Chart{
			{Kind: design.CPU, Name: "CPU", Figure: "1.9", Unit: "%", Note: "top is 100%", Values: busy, Hour: 1.2, Hours: 24, Ticks: hours()},
			{Kind: design.Memory, Name: "Memory", Figure: "96", Unit: "M", Note: "limit is 512M", Values: level, Hour: 1.2, Hours: 24, Ticks: hours()}},
		Facts:      []design.Fact{{Name: "Version", Value: "2.4.1"}, {Name: "Site", Value: "photos.example.org", ID: "site:photos"}, {Name: "Backup", Value: "every night at 03:00"}},
		Text:       []string{design.Quiet.Say("Made by Compose in ") + design.Link.Say("~/apps/photos")},
		Tables:     []design.Table{{Title: "Kept", Rows: []design.Line{{ID: "in:a", Name: "Nightly", Text: "every night"}, {ID: "in:b", Name: "Disk warning", Main: amount(design.Disk, "80%", .8), Wide: true, Side: "75%"}}}},
		LinksTitle: "Containers", Links: []design.Row{{ID: "ctr:a", Name: "photos-server", Say: "stopped 1h ago", Level: design.Bad}, {ID: "ctr:b", Name: "photos-db", Say: "up 9d"}},
		LogTitle: "It last wrote",
		Log: []design.LogLine{{When: "00:19:05", Who: "docker", Say: "photos exited with 137, starting it again", Level: design.Warn}, {When: "00:19:24", Who: "photos", Say: "server listening on :2283"},
			{When: "00:52:00", Who: "docker", Say: "health check failed, connect ECONNREFUSED 127.0.0.1:2283", Level: design.Bad, Times: 14}},
		Choices: choices()[1:],
	}
}

// choices are what can be done about photos, in their groups.
func choices() []design.Choice {
	return []design.Choice{{Key: "d", Label: "Details", Say: "charts, site, containers"}, {Key: "l", Label: "Logs", Say: "what it wrote"},
		{Key: "r", Label: "Restart", Say: "off for a moment", Tone: design.Careful, Group: 1}, {Key: "s", Label: "Stop", Say: "off until you start it", Tone: design.Drastic, Group: 1},
		{Key: "m", Label: "Raise limit to 1G", Say: "and restarts it", Tag: "suggested", Tone: design.Main, Group: 2}}
}

// card is the short of the same, and warned one of a warning that asks.
func card() *design.Screen {
	s := sheet()
	d := s.Detail
	s.Detail = &design.Detail{ID: d.ID, Title: d.Title, State: d.State, Level: d.Level, Place: "2 of 8", Brief: true, Moment: now, Charts: append(slices.Clone(d.Charts),
		design.Chart{Kind: design.Network, Name: "Network", Figure: "1.2", Unit: "K/s"}), Choices: choices()}
	return s
}

func warned() *design.Screen {
	s := sheet()
	s.Detail = &design.Detail{ID: "result:a", Title: "photos is open to the internet", State: "warning · 2283/tcp", Level: design.Warn, Brief: true, Moment: now,
		About: []string{"Anyone can connect to port 2283. The firewall doesn't stop it, as Docker goes past it.", "", "Is it meant to be open?"},
		Choices: []design.Choice{{Key: "d", Label: "Details", Say: "app, port, image"}, {Key: "y", Label: "Yes, allow it", Say: "opsie stops warning about it", Group: 1},
			{Key: "v", Label: "No, make it private", Say: "only this server reaches it", Tone: design.Careful, Group: 1}, {Key: "z", Label: "Ask me tomorrow", Say: "snoozes it", Group: 2}}}
	return s
}

// An update at each of its stages, over the page it was started from.

func steps(states ...design.StepState) []design.Step {
	list := []design.Step{
		{Name: "Back up", About: "photos stops while its 1.2G is copied"},
		{Name: "Download", About: "new images for photos-server"},
		{Name: "Recreate", About: "stop the old containers, start new ones on the new images"},
		{Name: "See that it works", About: "running, 2 sites answer"}}
	for i, s := range states {
		list[i].State = s
		if s != design.Waiting && s != design.Skipped {
			list[i].Took = []string{"0:14", "0:21", "0:06", "0:18"}[i]
		}
	}
	return list
}

func printed(lines ...string) (out []design.LogLine) {
	for _, l := range lines {
		a := design.LogLine{Say: l}
		if strings.Contains(l, "Error") {
			a.Level = design.Bad
		}
		out = append(out, a)
	}
	return out
}

func asked(s *design.Screen) *design.Screen {
	s.Act = &design.Act{ID: "1", Title: "Update photos?", Say: "4 steps", Steps: steps(), Prints: true,
		About: []string{"While it restarts, it's out of service: photos.example.org won't answer until it's back. Nothing in its folder or its volumes is removed."},
		Choices: []design.Choice{{Key: "esc", Label: "Cancel", Say: "nothing is changed"}, {Key: "u", Label: "Update", Say: "all four steps", Tone: design.Careful},
			{Key: "w", Label: "Without a backup", Say: "no copy of its data to go back to", Tone: design.Drastic}}}
	return s
}

func going() *design.Screen {
	s := sheet()
	s.Act = &design.Act{ID: "1", Title: "Updating photos", Say: "step 3 of 4", Stage: design.Going, Part: .66, Clock: "0:41", Prints: true,
		Steps:  steps(design.Done, design.Done, design.Running),
		Next:   []design.Row{{ID: "2", Name: "Restart wiki", Say: "starts when this is done"}},
		Output: printed("Container photos-server Recreate", "Container photos-server Stopping", "Container photos-server Stopped", "Container photos-server Starting"),
		Choices: []design.Choice{{Key: "esc", Label: "Close", Say: "it goes on, and every page shows how far it is"},
			{Key: "s", Label: "Stop after this step", Say: "nothing more is started"}}}
	return s
}

func worked() *design.Screen {
	s := sheet()
	s.Act = &design.Act{ID: "1", Title: "Updated photos", Say: "running · 2 of 2 sites answer", Stage: design.Over, Part: 1, Clock: "1:02", Prints: true,
		Steps:  steps(design.Done, design.Done, design.Done, design.Done),
		About:  []string{"The 2 sites behind it were out for about 14s."},
		Output: printed("photos-server is starting", "photos-server is healthy", "photos.example.org answers"),
		Choices: []design.Choice{{Key: "esc", Label: "Close", Say: "back to photos"},
			{Key: "l", Label: "Logs", Say: "what it writes now"}}}
	return s
}

func failed() *design.Screen {
	s := sheet()
	list := steps(design.Done, design.Done, design.Failed, design.Skipped)
	list[2].About = "photos-server stopped again right after it started, and it did that three times in a row: its log usually says why"
	s.Act = &design.Act{ID: "1", Title: "Couldn't update photos", Say: "failed at step 3 of 4 · photos is off", Stage: design.Over, Level: design.Bad, Part: .7, Clock: "1:12:47", Prints: true,
		Steps:  list,
		Next:   []design.Row{{ID: "2", Name: "Restart wiki", Say: "held"}, {ID: "3", Name: "Update chat", Say: "held"}},
		Output: printed("Container photos-server Started", "[server] Reading the configuration", "[server] Error: DATABASE_URL is not set", "[server] Exiting with code 1", "Container photos-server exited (1)"),
		Choices: []design.Choice{{Key: "esc", Label: "Close", Say: "photos stays off"},
			{Key: "l", Label: "Logs", Say: "all of what it wrote"},
			{Key: "b", Label: "Roll back", Say: "to 2.4.0, which worked", Tag: "suggested", Tone: design.Careful},
			{Key: "r", Label: "Retry", Say: "from step 3", Tone: design.Careful},
			{Key: "c", Label: "Continue", Say: "with the 2 that wait"},
			{Key: "d", Label: "Discard rest", Say: "the 2 that wait aren't done", Tone: design.Drastic}}}
	return s
}

func typed() *design.Screen {
	s := sheet()
	s.Act = &design.Act{ID: "1", Title: "Raise the limit of photos", About: []string{"How much memory may it use?"},
		Input:   &design.Input{Value: "512 MB or so", At: 12, Error: "Say a number, like 512M or 1G."},
		Choices: []design.Choice{{Key: "esc", Label: "Cancel", Say: "nothing is changed"}, {Key: "⏎", Label: "Raise the limit", Tone: design.Careful}}, Picked: 1}
	return s
}

// barred is a screen with the action in its bar, as it is while act's own
// screen is closed.
func barred(s, act *design.Screen, short string) *design.Screen {
	a := act.Act
	s.Bar = &design.Bar{ID: a.ID, Title: a.Title, Say: a.Say, Stage: a.Stage, Level: a.Level, Part: a.Part, Clock: a.Clock, Key: "p"}
	if len(a.Next) > 0 {
		s.Bar.Wait = fmt.Sprint(len(a.Next), " waiting")
	}
	if s.Sheet != nil && len(s.Sheet.Tiles) > 0 {
		now := *s.Bar
		now.Title, now.Say = short, "3 of 4"
		s.Sheet.Tiles[3].Now = &now
	}
	return s
}

func logs() *design.Screen {
	s := base("Logs")
	l := &design.Log{Moment: now, Title: "What it wrote", Note: "line 70 of 80", Filter: "refused", Selected: 70, Empty: "Nothing matches. esc clears it.",
		Chart: &design.Chart{Kind: design.Seen, Name: "Every log", Figure: "326", Note: "lines, errors red", Values: curve(96, .3, [3]float64{.1, .01, .3}, [3]float64{.97, .02, .6}), Errors: curve(96, 0, [3]float64{.97, .02, .5}), Hour: 1.2, Hours: 24, Ticks: hours()},
		Chips: []design.Chip{{ID: "all", Label: "All", On: true}, {ID: "err", Label: "Errors"}, {ID: "own", Label: "opsie's own"}}}
	for i := range 80 {
		a := design.LogLine{When: fmt.Sprintf("00:%02d:%02d", i/2, i%2*30), Who: "feeds", Say: "refreshed 52 feeds, 7 new entries"}
		switch i % 7 {
		case 2:
			a = design.LogLine{When: a.When, Who: "docker", Say: "photos exited with 137 (killed at its memory limit), starting it again", Level: design.Warn}
		case 4, 5:
			a = design.LogLine{When: a.When, Who: "docker", Say: "photos: health check failed, connect ECONNREFUSED 127.0.0.1:2283", Level: design.Bad, Times: i}
		case 0:
			a = design.LogLine{When: a.When, Who: "proxy-with-a-name", Say: "GET photos.example.org/api/entries?limit=50 502 1ms, upstream refused the connection " + strings.Repeat("and so on ", 9)}
		}
		if i == 10 || i == 11 {
			a = design.LogLine{Mark: true, Say: []string{"", "Today"}[i-10]}
		}
		l.Lines = append(l.Lines, a)
	}
	s.Log = l
	return s
}

func found() *design.Screen {
	s := sheet()
	s.Selected = "find:2"
	s.Find = &design.Find{Input: design.Input{Value: "pho", At: 3}, Selected: "find:1", Empty: "Nothing like that.", Groups: []design.Group{
		{Title: "Do", Rows: []design.Row{{ID: "find:1", Name: "Restart photos", Say: "photos"}}},
		{Title: "Go to", Rows: []design.Row{{ID: "find:2", Name: "photos", Say: "not answering", Level: design.Bad}, {ID: "find:3", Name: "photos.example.org", Say: "Network"}}}}}
	return s
}

// screens are all of them.
var screens = []struct {
	name string
	make func() *design.Screen
}{
	{"overview", sample},
	{"menu", func() *design.Screen { s := sample(); s.Menu, s.MenuPage = true, "Network"; return s }},
	{"sheet", sheet},
	{"tiles", tiles},
	{"limits", limits},
	{"sections", sections},
	{"section", section},
	{"past", func() *design.Screen { s := sheet(); s.Sheet.Moment, s.Detail.Moment = then, then; return s }},
	{"open", func() *design.Screen { return sheet() }},
	{"card", card},
	{"warned", warned},
	{"ask", func() *design.Screen { return asked(sheet()) }},
	{"going", going},
	{"worked", worked},
	{"failed", failed},
	{"typed", typed},
	{"bar", func() *design.Screen { return barred(tiles(), going(), "updating") }},
	{"bar-worked", func() *design.Screen { return barred(tiles(), worked(), "updated") }},
	{"bar-failed", func() *design.Screen { return barred(tiles(), failed(), "failed") }},
	{"logs", logs},
	{"find", found},
}

func TestFrames(t *testing.T) {
	dir := os.Getenv("FRAMES")
	if dir == "" {
		t.Skip("FRAMES isn't set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range Designs {
		for _, size := range [][2]int{{120, 40}, {80, 24}, {46, 44}, {30, 20}, {104, 28}, {180, 50}} {
			for _, s := range screens {
				name := fmt.Sprintf("%s-%d-%s.txt", d.Name(), size[0], s.name)
				out := design.Draw(d, size[0], size[1], s.make(), design.View{Follow: true})
				if err := os.WriteFile(filepath.Join(dir, name), []byte(out.Text+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
