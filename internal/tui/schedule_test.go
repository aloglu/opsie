package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/registry"
)

func fixNamed(m *Model, key, label string) (health.Fix, bool) {
	fixes := m.detailFor(key).fixes
	i := slices.IndexFunc(fixes, func(f health.Fix) bool { return f.Label == label })
	if i < 0 {
		return health.Fix{}, false
	}
	return fixes[i], true
}

// An app's updates are scheduled from its card, after a question that says
// what comes of it, and its details say how they go.
func TestScheduleUpdates(t *testing.T) {
	m := testModel(t)
	m.watcher = health.Watcher{HaveStatus: true, Checked: m.now, Every: 30}
	f, ok := fixNamed(m, "proj:site", "Schedule updates")
	if !ok || !f.Danger || f.Say != "every night at 04:30" || f.Args["key"] != "updates.apps" || f.Args["value"] != "site" {
		t.Fatalf("%v %+v", ok, f)
	}
	// Whatever else the card has, it has the same letter.
	for _, others := range [][]string{{"Logs", "Restart all"}, {"Shell", "Update", "Rebuild"}, {"Shell", "Roll back", "Backups"}} {
		fixes := []health.Fix{{Label: "Schedule updates"}}
		for _, l := range others {
			fixes = append([]health.Fix{{Label: l}}, fixes...)
		}
		if got := letters(fixes); got[len(got)-1] != "t" {
			t.Errorf("beside %v its letter is %s", others, got[len(got)-1])
		}
	}
	for _, want := range []string{"backs it up", "goes back", "one message"} {
		if !strings.Contains(f.Confirm, want) {
			t.Errorf("the question doesn't say %q: %s", want, f.Confirm)
		}
	}
	if strings.Contains(f.Confirm, "exact versions") {
		t.Error("nginx:1.27 moves")
	}
	for i, c := range m.facts.Containers {
		if c.Project == "site" {
			m.facts.Containers[i].Image = "nginx:1.27.3-alpine"
		}
	}
	if f, _ = fixNamed(m, "proj:site", "Schedule updates"); !strings.Contains(f.Confirm, "exact versions") {
		t.Errorf("it doesn't say that there's nothing new to come: %s", f.Confirm)
	}

	m.env.Config.Updates.Apps = []string{"site"}
	if _, ok := fixNamed(m, "proj:site", "Schedule updates"); ok {
		t.Error("it can be scheduled twice")
	}
	if f, ok := fixNamed(m, "proj:site", "Unschedule updates"); !ok || f.Special != "config:remove" {
		t.Errorf("%+v", f)
	}
	at := m.now.Add(-5 * time.Hour)
	m.watcher.Updates = []health.UpdateRun{{Project: "site", At: at, How: health.UpdateBack, From: "1.27.1", Why: "web is unhealthy"}}
	if text := bodyOf(m, "proj:site"); !strings.Contains(text, "went back 5h 0m ago") || !strings.Contains(text, "It didn't work after its update, so it's back on 1.27.1: web is unhealthy.") {
		t.Errorf("how it went isn't there:\n%s", text)
	}
	m.watcher.HaveStatus = false
	if text := bodyOf(m, "proj:site"); !strings.Contains(text, "aren't running") {
		t.Errorf("nobody updates it, and that isn't said:\n%s", text)
	}
}

// What opsie did at night is in what happened, and the card of an app that
// went back says who did that.
func TestScheduledUpdatesAreEvents(t *testing.T) {
	m := testModel(t)
	at := m.now.Add(-3 * time.Hour)
	args := map[string]string{"project": "site", "mode": "pull"}
	logged(t, m, audit.Entry{Time: at, Action: "compose.update", Args: args, By: audit.Schedule, Was: []audit.Image{{Ref: "nginx:1.27", ID: imageID("a")}}})
	logged(t, m, audit.Entry{Time: at.Add(time.Minute), Action: "compose.rollback", By: audit.Schedule,
		Args: map[string]string{"project": "site", "images": "nginx:1.27=" + imageID("a"), "left": "nginx:1.27=sha256:bad"}})
	var said []string
	for _, e := range m.events() {
		said = append(said, e.text)
	}
	for _, want := range []string{"Updated site on schedule", "Rolled back site, as its update didn't work"} {
		if !slices.Contains(said, want) {
			t.Errorf("%q isn't in %q", want, said)
		}
	}
	m.facts.ImageChecks = []registry.Check{{Container: "web", Ref: "nginx:1.27", Newer: true, Remote: "sha256:bad"}}
	m.skipLeft()
	if text := bodyOf(m, "proj:site"); !strings.Contains(text, "didn't work, so opsie rolled it back. opsie suggests the next new image") {
		t.Errorf("its card doesn't say who went back:\n%s", text)
	}
}
