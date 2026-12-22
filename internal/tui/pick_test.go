package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/priv"
)

// boxes are the rows of the list that's open, by name, and which are ticked.
func boxes(m *Model) (names, ticked []string) {
	for _, t := range m.opened(m.modal).tables {
		for _, r := range t.Rows {
			names = append(names, r.Name)
			if r.Box == design.Ticked {
				ticked = append(ticked, r.Name)
			}
		}
	}
	return names, ticked
}

// withApps is the test server with a few more apps.
func withApps(t *testing.T) *Model {
	m := testModel(t)
	for _, name := range []string{"notes", "photos"} {
		m.facts.Containers = append(m.facts.Containers, priv.Container{Name: name + "-web", Project: name, Image: name + ":latest", State: "running", Started: m.now.Add(-time.Hour)})
	}
	m.width, m.height = 130, 50
	return m
}

// Apps to back up are chosen from all there are, as many as you like, with
// nothing to type: each is saved as it's ticked, and stays lit.
func TestAppsArePicked(t *testing.T) {
	for _, key := range []string{"backup.nightly", "backup.skip", "updates.apps"} {
		for _, size := range [][2]int{{130, 50}, {45, 44}} {
			m := withApps(t)
			m.width, m.height = size[0], size[1]
			m.switchTab(tabSettings)
			m.openItem(tabSettings, "set:"+key)
			saved := func() []string {
				cfg, err := config.Load(m.env.Paths.ConfigFile())
				if err != nil {
					t.Fatal(err)
				}
				return map[string][]string{"backup.nightly": cfg.Backup.Nightly, "backup.skip": cfg.Backup.Skip, "updates.apps": cfg.Updates.Apps}[key]
			}
			names, ticked := boxes(m)
			if !slices.Contains(names, "site") || len(names) < 2 || len(ticked) > 0 {
				t.Fatalf("%s has %v, and %v ticked", key, names, ticked)
			}
			for _, f := range m.opened(m.modal).fixes {
				if f.Input != nil {
					t.Errorf("%s: %s has to be typed", key, f.Label)
				}
			}
			frame := shown(m)
			hasAll(t, frame, "[ ] "+names[0], "[ ] "+names[1])

			// Two of them, by keys and by a tap.
			if m.phone() {
				arrow(m, "down")
			}
			arrow(m, "enter")
			if got := saved(); !slices.Equal(got, names[:1]) || m.modal == nil || m.modal.link != pickRow+key+":"+names[0] {
				t.Fatalf("%s: ⏎ saved %v", key, got)
			}
			m.render()
			i := slices.IndexFunc(m.targets, func(g design.Target) bool { return g.Do == design.FollowLink && strings.HasSuffix(g.ID, ":"+names[1]) })
			if i < 0 {
				t.Fatalf("%s: %s can't be tapped", key, names[1])
			}
			m.tapped(m.targets[i])
			if got := saved(); !slices.Equal(got, names[:2]) {
				t.Errorf("%s: a tap saved %v", key, got)
			}
			hasAll(t, shown(m), "[✓] "+names[0], "[✓] "+names[1], "2 chosen")
			// And back.
			arrow(m, "enter")
			if got := saved(); !slices.Equal(got, names[:1]) {
				t.Errorf("%s: choosing it again leaves %v", key, got)
			}
			m.stepBack()
			if m.modal != nil {
				t.Errorf("%s: esc goes to %s", key, m.modal.key)
			}
			if row, _ := settingRow(m, "set:"+key); row.Text != names[0] || row.Tone != design.Own {
				t.Errorf("%s: its row says %q, tone %d", key, row.Text, row.Tone)
			}
		}
	}
}

// All can be chosen at once, and none; what isn't on the server any more can
// still be taken out.
func TestPickAllOrNone(t *testing.T) {
	m := withApps(t)
	config.Set(m.env.Paths.ConfigFile(), "backup.nightly", []string{"old-app"})
	m.env.Config, _ = config.Load(m.env.Paths.ConfigFile())
	m.switchTab(tabSettings)
	m.openItem(tabSettings, "set:backup.nightly")
	names, ticked := boxes(m)
	if !slices.Equal(ticked, []string{"old-app"}) || names[len(names)-1] != "old-app" {
		t.Fatalf("%v, ticked %v", names, ticked)
	}
	openButton(t, m, "Choose all").press(m)
	if names, ticked = boxes(m); !slices.Equal(names, ticked) || len(names) < 3 {
		t.Errorf("all are %v, and %v ticked", names, ticked)
	}
	if slices.ContainsFunc(openButtons(m), func(b button) bool { return b.label == "Choose all" }) {
		t.Error("all can be chosen again")
	}
	openButton(t, m, "Clear").press(m)
	if names, ticked = boxes(m); len(ticked) > 0 || slices.Contains(names, "old-app") {
		t.Errorf("cleared, %v are ticked of %v", ticked, names)
	}
}

// The logs to hide and the ports to allow are picked too, and can be typed
// where opsie doesn't list them.
func TestPickLogsAndPorts(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 50
	m.facts.Containers[0].Ports = []string{"*:27015 → 27015/udp"}
	port := m.facts.Containers[0].Name + ":27015/udp"
	for key, want := range map[string]string{"logs.hide": m.facts.Containers[0].Name, "docker.public_ports": port} {
		m.modal = &modal{key: "set:" + key}
		if names, _ := boxes(m); !slices.Contains(names, want) {
			t.Errorf("%s has %v, not %s", key, names, want)
		}
		if f, ok := fixNamed(m, "set:"+key, "Add by name"); !ok || f.Input == nil {
			t.Errorf("%s can't be typed", key)
		}
	}
	m.modal = &modal{key: "set:docker.public_ports"}
	m.openLink(pickRow + "docker.public_ports:" + port)
	if got := m.env.Config.Docker.PublicPorts; !slices.Equal(got, []string{port}) {
		t.Errorf("allowed are %v", got)
	}
}

// A log that's hidden isn't read, so whether it's still written isn't known:
// it's left out, not gone. An app that isn't there is.
func TestWhatIsPickedButNotThere(t *testing.T) {
	m := withApps(t)
	m.env.Config.Logs.Hide = []string{"some-daemon", m.facts.Containers[0].Name}
	m.env.Config.Backup.Nightly = []string{"old-app", "site"}
	for key, want := range map[string]map[string]string{
		"logs.hide":      {"some-daemon": "left out", m.facts.Containers[0].Name: ""},
		"backup.nightly": {"old-app": "not on this server now", "site": ""},
	} {
		m.modal = &modal{key: "set:" + key}
		seen := 0
		for _, tb := range m.opened(m.modal).tables {
			for _, r := range tb.Rows {
				if say, ok := want[r.Name]; ok {
					seen++
					if r.Box != design.Ticked || say != "" && r.Text != say || say == "" && (r.Text == "left out" || r.Text == "not on this server now") {
						t.Errorf("%s: %+v", key, r)
					}
				}
			}
		}
		if seen != len(want) {
			t.Errorf("%s has %d of %d", key, seen, len(want))
		}
	}
}

// How a setting is has a color, the same on its row and in what opens: on,
// off, not set, or a value of your own. One that's as it comes has none.
func TestSettingsHaveATone(t *testing.T) {
	m := testModel(t)
	config.Set(m.env.Paths.ConfigFile(), "check_seconds", int64(45))
	config.Set(m.env.Paths.ConfigFile(), "sites.check", false)
	m.env.Config, _ = config.Load(m.env.Paths.ConfigFile())
	for id, want := range map[string]struct {
		tone design.Tone
		head string
	}{
		"set:sites.check":          {design.Off, "off"},
		"set:images.check":         {design.On, "on · default"},
		"set:check_seconds":        {design.Own, "45 seconds"},
		"set:refresh_seconds":      {design.Usual, "1 second · default"},
		"set:notify.ntfy_url":      {design.Unset, "not set"},
		"set:thresholds.disk_warn": {design.Usual, "85% · default"},
	} {
		row, ok := settingRow(m, id)
		if !ok || row.Tone != want.tone {
			t.Errorf("%s has tone %d, not %d", id, row.Tone, want.tone)
		}
		m.modal = &modal{key: id}
		if d := m.drawnDetail(m.modal); d.State != want.head || d.Tone != want.tone {
			t.Errorf("%s is %q in what opens, with tone %d", id, d.State, d.Tone)
		}
	}
	// What's over its limit now says so.
	if row, _ := settingRow(m, "set:thresholds.disk_warn"); row.Level != design.Warn || row.Tag.Text != "92%" {
		t.Errorf("the disk is over it, but its row is %+v", row)
	}
	if row, _ := settingRow(m, "set:thresholds.disk_crit"); row.Level != design.Calm {
		t.Errorf("it isn't over that: %+v", row)
	}
	// The options have the color of how it would be.
	for _, c := range []struct {
		key, label string
		tone       design.Tone
	}{{"sites.check", "on", design.On}, {"sites.check", "off", design.Off}, {"notify.level", "warn", design.Careful}, {"notify.level", "crit", design.Drastic}, {"graphs", "1h", design.Usual}} {
		f, ok := fixNamed(m, "set:"+c.key, c.label)
		if !ok || toneOf(f) != c.tone {
			t.Errorf("%s: %s has tone %d, not %d", c.key, c.label, toneOf(f), c.tone)
		}
	}
	// Letting agents do what can't be undone isn't green.
	if f, _ := fixNamed(m, "set:mcp.allow_destructive", "on"); toneOf(askFirst(f, "")) == design.On {
		t.Error("that's no harmless switch")
	}
}
