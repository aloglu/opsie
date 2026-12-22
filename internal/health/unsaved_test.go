package health

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/priv"
)

// Apps that aren't backed up are one warning, however many there are: not
// those that are on the schedule, were backed up lately or need no backup,
// nor what opsie can't back up.
func TestAppsThatArentBackedUp(t *testing.T) {
	now := time.Now()
	f := baseFacts()
	f.At, f.Containers = now, nil
	for _, app := range []string{"wiki", "chat", "chat", "proxy", "sync", "game"} {
		f.Containers = append(f.Containers, priv.Container{Name: app + "-1", Project: app, WorkingDir: "/home/me/apps/" + app, State: "running"})
	}
	f.Containers = append(f.Containers, priv.Container{Name: "alone", State: "running"}, priv.Container{Name: "x", Project: "nofolder", State: "running"})
	in := Readings{Facts: f, HaveFacts: true, Thresholds: config.Default().Thresholds, HaveSaved: true, HaveNightly: true,
		Nightly: Nightly{Apps: []string{"sync"}, At: "03:30", Every: 1, Running: true},
		Saved:   Saved{Skip: []string{"proxy"}, Keep: 5, Last: map[string]time.Time{"game": now.Add(-10 * 24 * time.Hour), "wiki": now.Add(-45 * 24 * time.Hour)}}}

	r, ok := find(Evaluate(in), UnsavedID)
	if !ok || r.Status != Warn || r.Title != "2 apps aren't backed up" || r.Summary != "chat, wiki" {
		t.Fatalf("%v %+v", ok, r)
	}
	if got := UnsavedApps(f, in.Nightly, in.Saved, now); got[0].Say(now) != "never" || got[1].Say(now) != "last 45 days ago" {
		t.Errorf("%+v", got)
	}
	all, skip := r.Fixes[0], r.Fixes[1]
	if all.Args["key"] != "backup.nightly" || all.Args["value"] != "chat\nwiki" || !all.Danger || !strings.Contains(all.Confirm, "every night at 03:30") || !strings.Contains(all.Confirm, "last 5") {
		t.Errorf("%+v", all)
	}
	if skip.Args["key"] != "backup.skip" || skip.Args["value"] != "chat\nwiki" {
		t.Errorf("%+v", skip)
	}

	in.Saved.Skip = append(in.Saved.Skip, "chat")
	if r, _ := find(Evaluate(in), UnsavedID); r.Title != "wiki isn't backed up" || r.Summary != "last 45 days ago" || r.Fixes[0].Special != "backup:wiki" {
		t.Errorf("one: %+v", r)
	}
	in.Nightly.Apps = append(slices.Clone(in.Nightly.Apps), "wiki")
	if r, ok := find(Evaluate(in), UnsavedID); ok {
		t.Errorf("none: %+v", r)
	}
	// What can't be looked at isn't missing.
	in.Nightly.Apps, in.HaveSaved = nil, false
	if r, ok := find(Evaluate(in), UnsavedID); ok {
		t.Errorf("without a look: %+v", r)
	}
}
