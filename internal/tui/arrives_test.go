package tui

import (
	"errors"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/backup"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/speedtest"
	"github.com/aloglu/opsie/internal/systemd"
	tea "github.com/aloglu/opsie/internal/term"
)

// What's typed is checked while it's typed: what's wrong is said, and how to
// write it.
func TestWhatIsTypedIsChecked(t *testing.T) {
	_, public, err := backup.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	for kind, c := range map[string]struct{ good, bad []string }{
		"sshdest":        {[]string{"backup@nas.example:/srv/backups"}, []string{"nas", "-oProxyCommand=x:/a", "a b@c:/d"}},
		"weekly":         {[]string{"sun 18:00", "mon 09:30"}, []string{"18:00", "someday 18:00", "sun 25:00"}},
		"agepub":         {[]string{public}, []string{"age1", "AGE-SECRET-KEY-1"}},
		"agekey":         {nil, []string{public, "hunter2"}},
		"key":            {nil, []string{"-----BEGIN OPENSSH PRIVATE KEY-----", "ssh-ed25519", "hello"}},
		"ip":             {[]string{"203.0.113.9", "203.0.113.0/24", "2001:db8::1"}, []string{"203.0.113", "203.0.113.0/40", "example.com"}},
		"port":           {[]string{"443", "443/tcp", "6000:6010/udp", "53 udp", "443/TCP"}, []string{"http", "443/icmp", "1234567", "-1"}},
		"url":            {[]string{"https://example.com", "http://example.com/x"}, []string{"example.com", "ftp://example.com", "https://"}},
		"urls":           {[]string{"https://a.example, https://b.example"}, []string{"https://a.example b.example"}},
		"clock":          {[]string{"04:00", "23:59"}, []string{"24:00", "4", "4pm"}},
		"hours":          {[]string{"23:00-08:00"}, []string{"23:00", "23-8"}},
		"chat":           {[]string{"123456789", "-1001234567890", "@mychannel"}, []string{"mychannel", "@x", "12a"}},
		"number:0.5:60":  {[]string{"0.5", "60", "2.5"}, []string{"0.4", "61", "two", "nan", "inf"}},
		"whole:1:100":    {[]string{"1", "100"}, []string{"0", "101", "3.5", "1e1", "nan"}},
		"timezone":       {nil, []string{"Atlantis"}},
		"text":           {[]string{"anything"}, []string{""}},
		"passphrase":     {[]string{"long enough to be one"}, []string{"short"}},
		"something else": {[]string{"anything"}, nil},
	} {
		for _, v := range c.good {
			if _, problem := checkInput(kind, v); problem != "" {
				t.Errorf("%s: %q isn't let through: %s", kind, v, problem)
			}
		}
		for _, v := range c.bad {
			if _, problem := checkInput(kind, v); problem == "" {
				t.Errorf("%s: %q is let through", kind, v)
			}
		}
	}
	if note, _ := checkInput("url", "http://example.com"); !strings.Contains(note, "Not encrypted") {
		t.Errorf("http is said as %q", note)
	}
	if note, _ := checkInput("list", "a, b c"); note != "3 items" {
		t.Errorf("a list is %q", note)
	}
}

// Every setting that's a number takes both ends of its range as typed, and
// writes whole ones without a point.
func TestNumbersAreSavedAsTyped(t *testing.T) {
	for _, g := range settingGroups {
		for _, s := range g.settings {
			lo, hi, ok := numberRange(s.kind)
			if !ok {
				continue
			}
			for _, n := range []float64{lo, hi} {
				text := trimFloat(n)
				if _, problem := checkInput(s.kind, text); problem != "" {
					t.Errorf("%s: %s", s.key, problem)
				}
				v, err := s.value(text)
				_, whole := v.(int64)
				if got, _ := number(v); err != nil || got != n || whole != strings.HasPrefix(s.kind, "whole:") {
					t.Errorf("%s: %s is saved as %#v, %v", s.key, text, v, err)
				}
				m := testModel(t)
				if err := config.Set(m.env.Paths.ConfigFile(), s.key, v); err != nil {
					t.Fatal(err)
				}
				cfg, err := config.Load(m.env.Paths.ConfigFile())
				if got, _ := number(cfg.Values()[s.key]); err != nil || math.Abs(got-n) > 1e-9 && !strings.HasPrefix(s.key, "thresholds.") {
					t.Errorf("%s: %s is read back as %v, %v", s.key, text, got, err)
				}
			}
		}
	}
}

// Encryption says what a backup needs to be opened, and where its key is.
func TestEncryptionInSettings(t *testing.T) {
	m := testModel(t)
	labels := func() []string { return fixLabels(m.detailFor("set:encryption")) }
	if text := bodyOf(m, "set:encryption"); !strings.Contains(text, "passwords included") || !slices.Equal(labels(), []string{"Generate key", "Use own key"}) || m.encryptionWord() != "off" {
		t.Errorf("off, it offers %q:\n%s", labels(), text)
	}
	secret, public, err := backup.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	m.env.Config.Backup.EncryptTo = public
	if text := bodyOf(m, "set:encryption"); !strings.Contains(text, "Secret key not on this server") || slices.Contains(labels(), "Show key") || m.encryptionWord() != "on" {
		t.Errorf("with the key elsewhere it offers %q:\n%s", labels(), text)
	}
	if err := os.WriteFile(m.env.Paths.BackupKey(), []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text := bodyOf(m, "set:encryption")
	if !strings.Contains(text, "on this server, in ") || !slices.Equal(labels(), []string{"Show key", "Replace key", "Turn off", "Remove key"}) || m.encryptionWord() != "on · key on this server" {
		t.Errorf("with the key here it offers %q:\n%s", labels(), text)
	}
	if strings.Contains(text, strings.TrimSpace(secret)) || strings.Contains(text, public) {
		t.Error("it shows the whole key without being asked")
	}
	for _, f := range m.detailFor("set:encryption").fixes[1:] {
		if !f.Danger || f.Confirm == "" {
			t.Errorf("%s doesn't ask first", f.Label)
		}
	}
	// Another key's file is no help.
	_, other, _ := backup.NewKey()
	m.env.Config.Backup.EncryptTo = other
	if text = bodyOf(m, "set:encryption"); !strings.Contains(text, "doesn't have this key") || slices.Contains(labels(), "Remove key") {
		t.Errorf("with another key's file it offers %q:\n%s", labels(), text)
	}
	m.modal = &modal{key: "set:encryption"}
	m.removeBackupKey()
	if _, err := os.Stat(m.env.Paths.BackupKey()); !os.IsNotExist(err) || m.modal != nil {
		t.Errorf("the key wasn't removed: %v", err)
	}
}

// The history of what was done says how each went.
func TestActionsTaken(t *testing.T) {
	m := testModel(t)
	if text := bodyOf(m, "audit"); !strings.Contains(text, "Nothing yet.") {
		t.Errorf("with none it says:\n%s", text)
	}
	at := time.Date(2026, 11, 9, 8, 0, 0, 0, time.Local)
	logged(t, m, audit.Entry{Time: at, Action: "docker.restart", Args: map[string]string{"container": "web"}})
	logged(t, m, audit.Entry{Time: at.Add(time.Hour), Action: "docker.stop", Args: map[string]string{"container": "db"}, Result: "failed", Error: "it's needed"})
	logged(t, m, audit.Entry{Time: at.Add(2 * time.Hour), Action: "apt.upgrade", Result: "started"})
	text := bodyOf(m, "audit")
	for _, want := range []string{"9 Nov 08:00 ✓ Restarted web", "9 Nov 09:00 ✗ Stopped db · it's needed"} {
		if !strings.Contains(text, want) {
			t.Errorf("it doesn't say %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "Stopped db") > strings.Index(text, "Restarted web") {
		t.Errorf("the newest isn't first:\n%s", text)
	}
}

// What's read about the server while opsie is open takes the place of what was
// there, and what couldn't be read says why.
func TestWhatComesIn(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 130, 45

	m.Update(cleanMsg{c: priv.Cleanable{Journal: 1 << 30}})
	if m.clean.c.Journal != 1<<30 || m.clean.err != "" || m.clean.at.IsZero() {
		t.Errorf("%+v", m.clean)
	}
	m.Update(cleanMsg{err: errors.New("no")})
	if m.clean.err != "no" {
		t.Errorf("%+v", m.clean)
	}

	m.Update(cronMsg(priv.CronTable{Installed: true}))
	if len(m.cron.tab.Jobs) > 0 || m.cron.at.IsZero() {
		t.Errorf("%+v", m.cron)
	}

	m.Update(tailMsg{source: "ctr:web", lines: parseLogs("2026-11-10T13:00:00Z one\n2026-11-10T13:00:01Z Traceback:\n2026-11-10T13:00:02Z   at line 2\n")})
	d := m.detailFor("ctr:web")
	var says []string
	for _, l := range d.body.log {
		says = append(says, strings.TrimSpace(l.Say))
	}
	if want := []string{"Traceback:", "at line 2", "one"}; !slices.Equal(says, want) {
		t.Errorf("its last lines are %q", says)
	}

	// What it said before says more than a failure to ask again.
	m.env.Config.Agents.ClaudeLimits = true
	limits := func() []agents.Window { a, _ := m.agent("claude"); return a.Limits }
	m.Update(limitsMsg{id: "claude", liveLimits: liveLimits{limits: []agents.Window{{Name: "Week", Used: 40}}, at: time.Now()}})
	m.Update(limitsMsg{id: "claude", liveLimits: liveLimits{err: "busy", at: time.Now()}})
	if l := limits(); len(l) != 1 || l[0].Used != 40 {
		t.Errorf("the limits are %+v", l)
	}
	m.Update(agentsMsg(nil))
	if len(m.agents.list) > 0 || m.agents.loading {
		t.Errorf("%+v", m.agents.list)
	}

	// A test that's running keeps its results to itself until it ends.
	m.net.test = &speedtest.Test{}
	had := len(m.net.results)
	m.Update(netMsg{ifaces: []metrics.Interface{{Name: "eth9"}}})
	if len(m.net.results) != had || len(m.net.ifaces) != 1 {
		t.Errorf("%+v", m.net)
	}
	m.Update(speedMsg{results: []speedtest.Result{{Down: 8e8, Up: 4e7, Ping: 12 * time.Millisecond}}})
	if m.net.test != nil || !strings.Contains(m.flash.text, "↓ 800 Mbps") || len(m.net.results) != 1 {
		t.Errorf("after a test: %q, %+v", m.flash.text, m.net.results)
	}
	m.net.test = &speedtest.Test{}
	m.Update(speedMsg{err: errors.New("no way out")})
	if m.net.err != "no way out" || m.flash.kind != flashError {
		t.Errorf("after one that failed: %+v", m.flash)
	}

	m.appSizes = map[string]appSize{"site": {loading: true}}
	m.Update(appSizeMsg{project: "site", bytes: 5 << 30})
	if s := m.appSizes["site"]; !s.ok || s.bytes != 5<<30 {
		t.Errorf("%+v", s)
	}
	m.env.Config.Backup.SSH = "backup@nas.example:/srv"
	m.Update(copyDoneMsg{name: "site.tar.gz"})
	if !strings.Contains(m.flash.text, "Copied site.tar.gz to ") {
		t.Errorf("%q", m.flash.text)
	}
	m.Update(copyDoneMsg{name: "site.tar.gz", err: errors.New("the disk there is full")})
	if m.flash.text != "the disk there is full" {
		t.Errorf("%q", m.flash.text)
	}

	// How much each service uses comes between the readings of what they are.
	m.svc.at = time.Now().Add(-10 * time.Second)
	m.Update(usesMsg{at: m.svc.at.Add(10 * time.Second), uses: map[string]systemd.Use{"ssh.service": {CPU: 8*time.Minute + time.Second, Memory: 11 << 20}}})
	if u, _ := m.unit("ssh.service"); u.Memory != 11<<20 {
		t.Errorf("%+v", u)
	}

	// The settings may have been changed by another opsie, or by hand.
	cfg := m.env.Config
	cfg.Backup.Keep = 9
	m.Update(watcherMsg{w: m.watcher, cfg: cfg})
	if m.env.Config.Backup.Keep != 9 {
		t.Error("changed settings aren't taken")
	}
	m.Update(watcherMsg{w: m.watcher, cfgErr: errors.New("line 3 isn't right")})
	if m.env.Config.Backup.Keep != 9 || m.env.ConfigErr == nil {
		t.Error("settings that can't be read took the place of those that could")
	}
	checkFrame(t, "after all that", m.render(), m.width, m.height)
}

// A state is said with a word, never with a letter or a code.
func TestWordsForStates(t *testing.T) {
	for in, want := range map[string]string{"R": "running", "S": "sleeping", "D": "waiting on disk", "Z": "zombie", "T": "stopped", "t": "stopped", "I": "idle", "?": "?"} {
		if got := stateWord(in); got != want {
			t.Errorf("%s is %q", in, got)
		}
	}
	for in, want := range map[string]string{"yes": "with password", "no": "off", "prohibit-password": "keys only", "without-password": "keys only", "forced-commands-only": "commands only", "": "—"} {
		if got := rootWord(in); got != want {
			t.Errorf("%s is %q", in, got)
		}
	}
	for in, want := range map[float64]string{0.4: "about a day", 2.4: "about 2 days", 60: "about 60 days", 90: "about 3 months", 800: "years"} {
		if got := daysLeft(in); got != want {
			t.Errorf("%v is %q", in, got)
		}
	}
	// Folders that aren't cleaned by deleting files in them say how.
	for path, want := range map[string]string{"/var/lib/docker": "open:prune", "/var/lib/docker/overlay2": "open:prune", "/var/lib/containerd": "open:prune", "/var/log/journal/x": "clean", "/var/cache/apt": "clean", "/proc": "", "/home": ""} {
		say, f := duNote(path)
		if got := ""; f != nil && f.Special != want || f == nil && got != want || (say == "") != (path == "/home") {
			t.Errorf("%s: %q, %+v", path, say, f)
		}
	}
}

// Where the memory is adds up, and says which moment it is.
func TestWhereTheMemoryIs(t *testing.T) {
	m := testModel(t)
	if n := len(m.memoryCharts()); n != 1 {
		t.Errorf("%d charts, with nothing known of its parts", n)
	}
	m.snap.MemParts = metrics.MemParts{Total: 4 << 30, Programs: 2 << 30, Files: 1 << 30, Kernel: 256 << 20, Other: 256 << 20, Cache: 384 << 20, Free: 128 << 20,
		InMemory: []metrics.Folder{{Mount: "/tmp", Used: 1 << 30}}}
	c := m.memoryCharts()[1]
	total, names := 0.0, []string{}
	for _, p := range c.Parts {
		names = append(names, p.Name)
		if p.Name != "swap" {
			total += p.Part
		}
	}
	if math.Abs(total-1) > 1e-9 || !slices.Equal(names, []string{"processes", "files in memory", "kernel", "cache", "free", "swap"}) || c.Name != "Where it is" {
		t.Errorf("%s: %q, together %v", c.Name, names, total)
	}
	if swap := c.Parts[5]; (swap.Level == design.Warn) != (m.snap.Swap.Percent >= m.env.Config.Thresholds.SwapWarn) {
		t.Errorf("%+v", swap)
	}
	m.switchTab(tabMemory)
	m.travelTo(m.now.Add(-5 * time.Hour))
	if c = m.memoryCharts()[1]; c.Name != "Where it is now" {
		t.Errorf("away from now it's %q", c.Name)
	}
}

// What couldn't be started again leaves what waits behind it waiting.
func TestRetryThatCannotStart(t *testing.T) {
	for _, special := range []string{"move:pack", "move:restore"} {
		m := testModel(t)
		m.adminErr = priv.ErrNeedsPassword
		failed := &job{id: 1, title: "All of it", state: runFailed, fix: health.Fix{Label: "All of it", Special: special}}
		waits := &job{id: 2, title: "Restart web", state: runHeld, fix: restartWorker()}
		m.jobs = []*job{failed, waits}
		m.retry(failed)
		if len(m.jobs) != 2 || waits.state != runHeld || m.running() != nil {
			t.Errorf("%s: what waits is %d now, of %d", special, waits.state, len(m.jobs))
		}
		if !strings.Contains(m.flash.text, "locked") {
			t.Errorf("%s: it says %q", special, m.flash.text)
		}
	}
}

// The wheel at the top of a page has nowhere to go. On Logs it ended opsie when
// anything else came in before the page was drawn.
func TestWheelAtTheTop(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 45
	m.openLog("")
	m.Update(logsMsg{lines: logEntries(madeUpLog(m.now))})
	m.render()
	for range 3 {
		m.Update(tea.MouseWheelMsg{X: 9, Y: 20, Button: tea.MouseWheelUp})
		m.Update(clockMsg(m.now))
	}
	if at := m.lists[tabLogs].scroll; at != 0 {
		t.Errorf("it's at %d", at)
	}
	m.Update(tea.MouseWheelMsg{X: 9, Y: 20, Button: tea.MouseWheelDown})
	if at := m.lists[tabLogs].scroll; at <= 0 {
		t.Errorf("and one back is %d", at)
	}
	// A phone's menu is over the page, which stays where it is.
	m.width, m.height = 45, 32
	m.switchTab(tabServices)
	m.render()
	m.toggleMenu()
	was := m.lists[tabServices].scroll
	m.Update(tea.MouseWheelMsg{X: 9, Y: 9, Button: tea.MouseWheelDown})
	if at := m.lists[tabServices].scroll; at != was || !m.menu {
		t.Errorf("behind the menu it went to %d", at)
	}
}

// A second click can come in before the first is drawn.
func TestDoubleClickOnAResult(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 45
	press(m, "/")
	press(m, "web")
	m.render()
	i := slices.IndexFunc(m.targets, func(g design.Target) bool { return g.Do == design.PickFound })
	if i < 0 {
		t.Fatal("no result can be clicked")
	}
	at := m.targets[i]
	for range 2 {
		m.Update(tea.MouseClickMsg{X: at.X, Y: at.Y, Button: tea.MouseLeft})
	}
	if m.find != nil {
		t.Error("the search is still open")
	}
}

// The settings are only worked out when they changed, whoever changed them.
func TestSettingsAreReadWhenTheyChange(t *testing.T) {
	m := testModel(t)
	path := m.env.Paths.ConfigFile()
	all, file := m.settingValues()
	if all["backup.keep"] != int64(5) || len(file) > 0 {
		t.Fatalf("%v, %v", all["backup.keep"], file)
	}
	m.env.Config.Backup.Keep = 7
	if all, _ = m.settingValues(); all["backup.keep"] != int64(7) {
		t.Errorf("changed, it's %v", all["backup.keep"])
	}
	for _, v := range []string{"3", "4"} { // as long, and right after each other
		if err := os.WriteFile(path, []byte("[backup]\nkeep = "+v+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, file = m.settingValues(); trimFloat(float64(file["backup.keep"].(int64))) != v {
			t.Errorf("the file has %s, and it reads %v", v, file)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, file = m.settingValues(); len(file) > 0 {
		t.Errorf("without a file it reads %v", file)
	}
}
