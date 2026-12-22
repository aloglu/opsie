package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/past"
)

func eventTexts(m *Model) (out []string) {
	for _, e := range m.listEvents() {
		out = append(out, e.text)
	}
	return out
}

// Overview's list of what happened has the server's restarts, and how long it
// was off. One that was asked for here is told once.
func TestRestartsAreEvents(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		at := m.now.Add(-2 * time.Hour)
		m.past.boots = []past.Boot{{At: m.now.Add(-3 * 24 * time.Hour), Off: time.Hour}, {At: at, Off: 4 * time.Minute}, {At: at.Add(time.Hour), Off: 20 * time.Second}}
		m.runs = append(m.runs, runRecord{ID: 8, Title: health.RebootFix().Name(), Done: "Restarting…", State: "done", Started: at.Add(-5 * time.Minute), Ended: at.Add(-5 * time.Minute)})
		if err := audit.Log(m.env.Paths.AuditLog(), audit.Entry{Time: at.Add(time.Hour - time.Minute), Action: "system.reboot", Result: "ok"}); err != nil {
			t.Fatal(err)
		}
		hasAll(t, shown(m), "The server was off for 4m")
		got := eventTexts(m)
		for text, n := range map[string]int{"The server was off for 4m": 1, "The server restarted": 1, "Restarting…": 0, "Restarted the server": 0, "The server was off for 1h 0m": 0} {
			if is := len(got) - len(slices.DeleteFunc(slices.Clone(got), func(s string) bool { return s == text })); is != n {
				t.Errorf("%q is there %d times, not %d: %q", text, is, n, got)
			}
		}
		m.env.Config.Graphs = "7d"
		if got := eventTexts(m); !slices.Contains(got, "The server was off for 1h 0m") {
			t.Errorf("the week doesn't have its restart: %q", got)
		}
	})
}

// Without the log of its starts there's the last one, and what's recorded
// says how long the server was off.
func TestTheLastRestart(t *testing.T) {
	m := testModel(t)
	m.snap.Host.Boot = m.now.Add(-time.Hour)
	m.hist.samples = slices.DeleteFunc(m.hist.samples, func(s history.Sample) bool {
		d := m.snap.Host.Boot.Sub(s.At)
		return d >= 0 && d < 30*time.Minute
	})
	if b := m.boots(); len(b) != 1 || b[0].Off < 30*time.Minute || b[0].Off > 36*time.Minute {
		t.Errorf("%+v", b)
	}
}

// What apt did is there too, unless it was done from here, which is told as
// that.
func TestInstallsAreEvents(t *testing.T) {
	m := testModel(t)
	at := m.now.Add(-3 * time.Hour)
	m.past.installs = []past.Install{
		{At: at, End: at.Add(time.Minute), Updated: []string{"sudo"}},
		{At: at.Add(time.Hour), End: at.Add(time.Hour), Installed: []string{"nginx"}, Updated: []string{"libssl3t64", "openssl"}},
		{At: at.Add(2 * time.Hour), End: at.Add(121 * time.Minute), Updated: []string{"curl", "git"}},
	}
	if err := audit.Log(m.env.Paths.AuditLog(), audit.Entry{Time: at.Add(121*time.Minute + 5*time.Second), Action: "apt.upgrade", Result: "ok"}); err != nil {
		t.Fatal(err)
	}
	got := eventTexts(m)
	for _, want := range []string{"Updated sudo", "Installed nginx and updated 2 packages", "Installed updates"} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	if slices.Contains(got, "Updated 2 packages") {
		t.Errorf("done from here, and told twice: %q", got)
	}
}
