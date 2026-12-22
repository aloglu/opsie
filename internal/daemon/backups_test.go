package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/watch"
)

func TestNightlyIsDue(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 11, 10, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		now  time.Time
		last string
		want bool
	}{
		{at(3, 29), "2026-11-09", false},
		{at(3, 30), "2026-11-09", true},
		{at(5, 0), "", true},
		{at(5, 30), "2026-11-09", false}, // too late: don't stop apps midday
		{at(3, 45), "2026-11-10", false}, // already ran today
	} {
		if _, got := dueDay(c.now, "03:30", c.last, 1); got != c.want {
			t.Errorf("%v last %q: got %v", c.now, c.last, got)
		}
	}
	// Once a week: not until seven days have gone by, then at its time.
	for last, want := range map[string]bool{"2026-11-09": false, "2026-11-04": false, "2026-11-03": true, "2026-10-20": true, "": true} {
		if _, got := dueDay(at(3, 30), "03:30", last, 7); got != want {
			t.Errorf("weekly, last %q: got %v", last, got)
		}
	}
}

func TestWeekly(t *testing.T) {
	sun := time.Date(2026, 11, 15, 18, 5, 0, 0, time.UTC)
	if !weeklyDue(sun, "sun 18:00", time.Time{}) || weeklyDue(sun, "sun 18:00", sun.Add(-time.Hour)) || weeklyDue(sun.Add(24*time.Hour), "sun 18:00", time.Time{}) {
		t.Error("due at the wrong time")
	}
	if _, _, _, ok := ParseWeekly("someday 18:00"); ok {
		t.Error("bad day accepted")
	}
	now := sun
	snap := metrics.Snapshot{Host: metrics.Host{Uptime: 3 * 24 * time.Hour, Boot: now.Add(-3 * 24 * time.Hour)},
		Disks: []metrics.Disk{{Mount: "/", Percent: 52, Free: 18 << 30}}}
	events := []watch.Event{{At: now.Add(-time.Hour), Title: "Disk /", Kind: "problem"}, {At: now.Add(-2 * time.Hour), Title: "Disk /", Kind: "problem"},
		{At: now.Add(-3 * time.Hour), Title: "web", Kind: "problem"}, {At: now.Add(-30 * 24 * time.Hour), Title: "old", Kind: "problem"}}
	samples := []history.Sample{{At: now.Add(-6 * 24 * time.Hour), CPU: 10, Mem: 50, Disks: map[string]float64{"/": 49}}, {At: now, CPU: 30, Mem: 70}}
	results := []health.Result{{Title: "web", Status: health.Warn, Says: "web keeps restarting"}}
	m := Weekly("harbor.example", now, snap, results, events, samples, []string{"app", "db"}, []health.BackupRun{{Project: "app", OK: true}})
	text := m.Text()
	if m.Title != "Your week: 2 problems, 1 open now" {
		t.Errorf("title %q", m.Title)
	}
	if m := Weekly("harbor.example", now, snap, nil, nil, nil, nil, nil); m.Title != "A quiet week" || m.Lines[0] != "🟢 Nothing needs attention" {
		t.Errorf("with nothing to tell: %+v", m)
	}
	for _, want := range []string{"restarted", "Disk / (2×), web", "🟡 web keeps restarting", "CPU: 20% on average, 30% at most", "(+3% this week)", "app ✓, db not yet"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "old") {
		t.Error("an old problem was counted")
	}
}

func TestMidnightCrossingCatchUpWindows(t *testing.T) {
	// Nightly backup scheduled at 23:30 should still catch up at 00:15 the next day.
	now := time.Date(2026, 12, 10, 0, 15, 0, 0, time.UTC)
	slot, ok := dueDay(now, "23:30", "2026-12-08", 1)
	if !ok || slot != "2026-12-09" {
		t.Fatalf("dueDay midnight catch-up: slot=%q ok=%v, want 2026-12-09 true", slot, ok)
	}
	// Already ran for 2026-12-09 -> must not run again.
	if _, ok := dueDay(now, "23:30", "2026-12-09", 1); ok {
		t.Error("dueDay should not re-run for same slot day")
	}

	// Weekly summary scheduled sun 22:00 should still catch up mon 01:00.
	mon := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC) // Monday
	if !weeklyDue(mon, "sun 22:00", time.Time{}) {
		t.Error("weeklyDue should catch up across midnight into Monday")
	}
}
