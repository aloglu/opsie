package health

import (
	"strings"
	"testing"
	"time"
)

// Scheduled updates never alert by themselves: an app that doesn't work has a
// result of its own. Only that nobody makes them does.
func TestScheduledUpdatesResult(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	at := now.Add(-4 * time.Hour)
	u := Updates{Apps: []string{"photos", "wiki"}, At: "04:30", Running: true}
	for _, c := range []struct {
		runs    []UpdateRun
		status  Status
		summary string
		says    string
	}{
		{nil, Info, "first at 04:30", "2 apps are updated every night at 04:30 if there's something new: photos, wiki."},
		{[]UpdateRun{{Project: "photos", At: at, How: UpdateDone, From: "2.3", To: "2.4"}, {Project: "wiki", At: at, How: UpdateNone}}, OK, "2 apps up to date", "photos: updated from 2.3 to 2.4, 4h 0m ago."},
		{[]UpdateRun{{Project: "photos", At: at, How: UpdateBack, Why: "photos-web is unhealthy"}}, Info, "photos went back", "photos: didn't work after its update, so it's back on what it ran before: photos-web is unhealthy"},
		{[]UpdateRun{{Project: "photos", At: at, How: UpdateBroken}, {Project: "wiki", At: at, How: UpdateSkipped, Why: "it isn't running"}}, Info, "2 apps not updated", "wiki: wasn't updated: it isn't running"},
	} {
		u.Runs = c.runs
		r := appUpdates(u, now)[0]
		if r.Status != c.status || r.Summary != c.summary || !strings.Contains(strings.Join(r.Detail, " "), c.says) {
			t.Errorf("%+v", r)
		}
	}
	u.Running = false
	if r := appUpdates(u, now)[0]; r.Status != Warn || r.Summary != "not running" {
		t.Errorf("without the checks: %+v", r)
	}
	if appUpdates(Updates{}, now) != nil {
		t.Error("a result without any")
	}
}
