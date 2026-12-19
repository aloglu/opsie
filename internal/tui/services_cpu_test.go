package tui

import (
	"slices"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/systemd"
)

// What a service uses now comes from two readings close to each other, and
// the busiest come first.
func TestServicesCPU(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.svc = svcState{}
	since := m.now.Add(-time.Hour)
	read := func(at time.Time, quiet, busy time.Duration, started time.Time) {
		unit := func(name string, cpu time.Duration, mem uint64, since time.Time) systemd.Unit {
			return systemd.Unit{Name: name + ".service", Active: "active", Sub: "running", HaveMemory: true, Memory: mem, CPU: cpu, Since: since}
		}
		m.servicesUpdated(servicesMsg{at: at, units: []systemd.Unit{
			unit("big", 0, 9<<20, since), unit("busy", busy, 1<<20, since), unit("quiet", quiet, 2<<20, since), unit("again", time.Second, 1<<20, started),
			{Name: "broken.service", Active: "failed"}}})
	}
	row := func(name string) (int, string) {
		rows := m.unitsTables()[0].Rows
		for i, r := range rows {
			if r.Name == name {
				return i, r.Main.Value
			}
		}
		t.Fatalf("no %s", name)
		return 0, ""
	}
	read(m.now, time.Minute, time.Hour, since)
	if _, v := row("busy"); v != "…" || m.svc.cpu != nil {
		t.Errorf("one reading says %q", v)
	}
	read(m.now.Add(2*time.Second), time.Minute+20*time.Millisecond, time.Hour+3*time.Second, m.now)
	for i, want := range []struct{ name, cpu string }{{"busy", "150.0%"}, {"quiet", "1.0%"}, {"big", "0.0%"}, {"again", "…"}} {
		if at, v := row(want.name); at != i+1 || v != want.cpu {
			t.Errorf("%s is at %d with %s, not %d with %s", want.name, at, v, i+1, want.cpu)
		}
	}
	if rows := m.unitsTables()[0].Rows; rows[0].Name != "broken" {
		t.Errorf("%s is first, not what failed", rows[0].Name)
	}
	// Back on the page much later, the last reading is too old to go by.
	read(m.now.Add(time.Hour), time.Hour, 2*time.Hour, m.now)
	if m.svc.cpu != nil || !slices.Equal(m.unitsTables()[0].Cols, []string{"CPU", "Memory"}) {
		t.Errorf("an hour apart says %v", m.svc.cpu)
	}
}
