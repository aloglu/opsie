package health

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/human"
)

// Saved is what there is of backups that opsie made, scheduled or not.
type Saved struct {
	// Last is when each app was last backed up.
	Last map[string]time.Time
	// Skip are the apps that need no backup.
	Skip []string
	// Keep is how many of each are kept.
	Keep int
}

// UnsavedID is the result about apps that aren't backed up.
const UnsavedID = "nobackup"

// savedFor is how long a backup that was made by hand counts.
const savedFor = 30 * 24 * time.Hour

// Unsaved is an app that isn't backed up. Last is its last backup, which is
// too old, or zero.
type Unsaved struct {
	App  string
	Last time.Time
}

// UnsavedApps are the apps that aren't backed up on schedule, haven't been
// lately, and aren't said to need none, by name. It's about those opsie can
// back up: the ones made with Compose.
func UnsavedApps(f facts.Facts, n Nightly, s Saved, now time.Time) []Unsaved {
	var out []Unsaved
	for _, c := range f.Containers {
		app := c.Project
		if app == "" || c.WorkingDir == "" || slices.Contains(n.Apps, app) || slices.Contains(s.Skip, app) ||
			slices.ContainsFunc(out, func(u Unsaved) bool { return u.App == app }) {
			continue
		}
		if last := s.Last[app]; now.Sub(last) > savedFor {
			out = append(out, Unsaved{App: app, Last: last})
		}
	}
	slices.SortFunc(out, func(a, b Unsaved) int { return strings.Compare(a.App, b.App) })
	return out
}

// Say is when it was last backed up.
func (u Unsaved) Say(now time.Time) string {
	if u.Last.IsZero() {
		return "never"
	}
	return "last " + human.Plural(int(now.Sub(u.Last).Hours()/24), "day", "days") + " ago"
}

// unsaved is one result for all of them: it's one thing to decide on.
func unsaved(f facts.Facts, n Nightly, s Saved, now time.Time) []Result {
	apps := UnsavedApps(f, n, s, now)
	if len(apps) == 0 {
		return nil
	}
	names := make([]string, len(apps))
	for i, a := range apps {
		names[i] = a.App
	}
	add := func(key string, f Fix) Fix {
		f.Special, f.Args = "config:add", map[string]string{"key": key, "value": strings.Join(names, "\n")}
		return f
	}
	r := Result{ID: UnsavedID, Status: Warn, Title: names[0] + " isn't backed up", Summary: apps[0].Say(now),
		Detail: []string{"If this server or its disk is lost, so is what the app keeps."}}
	often := "every night"
	if n.Every > 1 {
		often = "every " + human.Plural(n.Every, "day", "days")
	}
	when := often + " at " + n.At
	if len(apps) == 1 {
		r.Fixes = []Fix{
			{Label: "Backups", Say: "schedule them, or make one now", Special: "backup:" + names[0], Wanted: true},
			add("backup.skip", Fix{Label: NoWarning, Say: "it doesn't need a backup", Done: "opsie won't warn about it"}),
		}
		return []Result{r}
	}
	r.Title, r.Summary = fmt.Sprintf("%d apps aren't backed up", len(apps)), strings.Join(names, ", ")
	r.Detail = []string{"If this server or its disk is lost, so is what these apps keep."}
	r.Fixes = []Fix{
		add("backup.nightly", Fix{Label: "Schedule all", Say: when, Danger: true, Wanted: true, Done: "They're backed up " + when,
			Confirm: fmt.Sprintf("Back up these %d apps %s? Each one stops while it's copied, usually for under a minute. The last %d of each are kept.", len(apps), when, s.Keep)}),
		add("backup.skip", Fix{Label: NoWarning, Say: "none of them needs a backup", Done: "opsie won't warn about them"}),
	}
	return []Result{r}
}

// NoWarning is the button for an app that needs no backup, and WarnAgain the
// one that takes that back.
const (
	NoWarning = "Don't warn"
	WarnAgain = "Warn again"
)
