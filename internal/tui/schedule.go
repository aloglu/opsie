package tui

import (
	"regexp"
	"slices"
	"strings"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
)

// Apps can be updated on schedule: the background service does it, each night,
// for the ones that were chosen. See updates in internal/daemon.

// appUpdates are the scheduled updates of apps, and how the last ones went.
func (m *Model) appUpdates() health.Updates {
	cfg := m.env.Config.Updates
	return health.Updates{Apps: cfg.Apps, At: cfg.At, Runs: m.watcher.Updates, Running: m.watcher.Running(m.now)}
}

// exactVersion is a tag that names one release, like "v2.4.1" or
// "15.3.0-alpine". It hardly ever moves.
var exactVersion = regexp.MustCompile(`^v?\d+\.\d+\.\d+`)

// registryImages reports whether any image of an app comes from a registry, and
// whether any of those has a tag that moves on to newer versions.
func registryImages(list []priv.Container) (from, moves bool) {
	for _, c := range list {
		if ref, err := registry.Parse(c.Image); err == nil {
			from = true
			moves = moves || !exactVersion.MatchString(ref.Tag)
		}
	}
	return from, moves
}

// runWord is how a scheduled update went.
func runWord(run health.UpdateRun) string {
	return map[string]string{health.UpdateNone: "nothing new", health.UpdateDone: "updated", health.UpdateBack: "went back", health.UpdateSkipped: "skipped", health.UpdateBroken: "didn't work"}[run.How]
}

// scheduleUpdates is what has an app updated on schedule, or not any more. It's
// for the ones with images from a registry.
func (m *Model) scheduleUpdates(name string, list []priv.Container) []health.Fix {
	from, moves := registryImages(list)
	u := m.appUpdates()
	args := map[string]string{"key": "updates.apps", "value": name}
	if slices.Contains(u.Apps, name) {
		return []health.Fix{{Label: "Unschedule updates", Say: "only when you update it", Special: "config:remove", Args: args,
			Done: name + " isn't updated on a schedule anymore"}}
	}
	if !from {
		return nil
	}
	ask := "Update " + name + " every night at " + u.At + " if something new is out? opsie backs it up, updates it and checks that it works. If it doesn't, it goes back to what it runs now. You get one message about it."
	if !moves {
		ask += " Its Compose file names exact versions, so nothing new comes out until you change them there."
	}
	return []health.Fix{{Label: "Schedule updates", Say: "every night at " + u.At, Special: "config:add", Args: args, Danger: true, Confirm: ask,
		Done: name + " is updated every night at " + u.At}}
}

// scheduleSays is how an app's scheduled updates go.
func (m *Model) scheduleSays(name string, b *detailBuilder) {
	t, u := m.th, m.appUpdates()
	if !slices.Contains(u.Apps, name) {
		return
	}
	say := "every night · " + u.At
	run, ok := u.Last(name)
	if ok {
		say += t.dim.Render(" · " + runWord(run) + " " + human.Duration(m.now.Sub(run.At)) + " ago")
	}
	b.kv("Updates", say)
	switch {
	case !u.Running:
		b.text("The background checks aren't running, so scheduled updates don't either.", t.warnText)
	case run.Why != "":
		b.text("It "+strings.TrimSuffix(run.Say(), ".")+".", t.warnText)
	}
}
