package health

import (
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/human"
)

// How a scheduled update of an app went.
const (
	UpdateNone    = "none"    // there was nothing new
	UpdateDone    = "updated" // it runs the new images, and works
	UpdateBack    = "back"    // it didn't work, so it runs what it ran before
	UpdateSkipped = "skipped" // it wasn't tried
	UpdateBroken  = "broken"  // it doesn't work, and going back didn't help
)

// UpdateRun is what the last scheduled update of one app did.
type UpdateRun struct {
	Project string    `json:"project"`
	At      time.Time `json:"at"`
	How     string    `json:"how"`
	// Why is what was wrong, unless nothing was.
	Why string `json:"why,omitempty"`
	// From and To are its versions, when its images say.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Backup is the file from right before it.
	Backup string `json:"backup,omitempty"`
}

// Say is how it went, after the app's name.
func (r UpdateRun) Say() string {
	switch r.How {
	case UpdateNone:
		return "nothing new"
	case UpdateDone:
		if r.From != "" && r.To != "" && r.From != r.To {
			return "updated from " + r.From + " to " + r.To
		}
		return "updated"
	case UpdateBack:
		to := "what it ran before"
		if r.From != "" {
			to = r.From
		}
		return "didn't work after its update, so it's back on " + to + ": " + r.Why
	case UpdateSkipped:
		return "wasn't updated: " + r.Why
	case UpdateBroken:
		return "doesn't work after its update, and going back didn't help: " + r.Why
	}
	return ""
}

// News reports whether it's worth telling, after what the run before did. What
// keeps an app from being updated is told once, not every night.
func (r UpdateRun) News(before UpdateRun) bool {
	return r.How != UpdateNone && (r.How != UpdateSkipped || before.How != UpdateSkipped || before.Why != r.Why)
}

// Updates are the apps that are updated on schedule, and how that went.
type Updates struct {
	Apps []string
	At   string
	Runs []UpdateRun
	// Running is whether the background service is there to do it.
	Running bool
}

// Last is how an app's last one went.
func (u Updates) Last(project string) (UpdateRun, bool) {
	i := slices.IndexFunc(u.Runs, func(r UpdateRun) bool { return r.Project == project })
	if i < 0 {
		return UpdateRun{}, false
	}
	return u.Runs[i], true
}

// appUpdates is one result for all of them. An app that doesn't work now has
// its own, so this one only tells.
func appUpdates(u Updates, now time.Time) []Result {
	if len(u.Apps) == 0 {
		return nil
	}
	r := Result{ID: "appupdates", Title: "Scheduled updates", Status: OK, Over: "Scheduled updates work again"}
	if !u.Running {
		r.Status, r.Summary, r.Says = Warn, "not running", "Scheduled updates aren't being made"
		r.Detail = []string{"Scheduled updates of " + strings.Join(u.Apps, ", ") + " are made by the background checks, which aren't running, so none are."}
		r.Fixes = []Fix{{Label: "Background checks", Say: "what makes the updates", Special: "open:settings:result:watcher"}}
		return []Result{r}
	}
	var lines []string
	wrong, what := 0, ""
	for _, app := range u.Apps {
		run, ok := u.Last(app)
		if !ok {
			continue
		}
		lines = append(lines, app+": "+run.Say()+", "+human.Duration(now.Sub(run.At))+" ago.")
		if run.How != UpdateNone && run.How != UpdateDone {
			wrong++
			what = app + map[string]string{UpdateBack: " went back", UpdateSkipped: " was skipped", UpdateBroken: " doesn't work"}[run.How]
			r.Fixes = append(r.Fixes, Fix{Label: "Open " + app, Special: "open:services:proj:" + app})
		}
	}
	switch {
	case len(lines) == 0:
		r.Status, r.Summary = Info, "first at "+u.At
	case wrong > 1:
		r.Status, r.Summary = Info, human.Plural(wrong, "app", "apps")+" not updated"
	case wrong == 1:
		r.Status, r.Summary = Info, what
	default:
		r.Summary = human.Plural(len(u.Apps), "app", "apps") + " up to date"
	}
	r.Detail = append(lines, human.Plural(len(u.Apps), "app is", "apps are")+" updated every night at "+u.At+" if there's something new: "+strings.Join(u.Apps, ", ")+".")
	return []Result{r}
}
