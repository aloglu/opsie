package tui

import (
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// What changed before something went wrong is on its card: an update, an
// action, new packages or a restart in the hour before. It's what happened,
// not why: opsie doesn't know that.

// beforeThis is the fact's name. The first is on the card, and all of them
// are in the details.
const beforeThis = "Before this"

const (
	// beforeFor is how long before something went wrong a change counts.
	beforeFor = time.Hour
	// beforeMost is how many of them are told.
	beforeMost = 5
)

// breaks are the results of what can break by a change: what they start with.
// The others are findings, such as updates that wait or an app without a
// backup.
var breaks = []string{"load", "memory", "swap", "disk:", "units", "unit:", "docker:down", "ctr:", "paused:", "tunnel:", "site:", "clock", "firewall", "ssh", "ports:"}

// idleOps change nothing that runs.
var idleOps = []string{"apt.update", "apt.clean", "backup.delete", "backup.discard", "docker.log-truncate", "journal.vacuum", "system.reboot-cancel", "unit.reset-failed"}

// idle reports whether what was done changed nothing that runs, like reading
// the package lists, or a run that asked the helper for nothing at all.
func (m *Model) idle(e event) bool {
	i := slices.IndexFunc(m.runs, func(r runRecord) bool { return e.run != 0 && r.ID == e.run })
	if i < 0 {
		return slices.Contains(idleOps, e.op)
	}
	return !slices.ContainsFunc(m.auditList(), func(a audit.Done) bool {
		return m.runs[i].covers(a.Time) && !slices.Contains(idleOps, a.Action)
	})
}

// keysOf is what a logged action was done to.
func keysOf(args map[string]string) []string {
	var out []string
	for arg, kind := range map[string]string{"project": "proj:", "container": "ctr:", "unit": "unit:"} {
		if args[arg] != "" {
			out = append(out, kind+args[arg])
		}
	}
	return out
}

// troubles are the problems and warnings that something's details are about,
// and what they are of: an app has those of its containers, and a site is of
// the app and the tunnel behind it.
func (m *Model) troubles(key string) (list []health.Result, of []string) {
	id := strings.TrimPrefix(key, "result:")
	of = []string{id}
	mine := func(r string) bool { return r == id }
	switch name, app := strings.CutPrefix(id, "proj:"); {
	case app:
		for _, c := range m.facts.Containers {
			if c.Project == name {
				of = append(of, "ctr:"+c.Name)
			}
		}
		of = append(of, "paused:"+name)
		mine = func(r string) bool { return slices.Contains(of, r) }
	case strings.HasPrefix(id, "site:"):
		for _, c := range m.facts.Containers {
			if slices.Contains(m.facts.SitesBehind(c.Project, c.Name), strings.TrimSuffix(strings.TrimPrefix(id, "site:"), "/")) {
				of = append(of, "ctr:"+c.Name)
				if c.Project != "" {
					of = append(of, "proj:"+c.Project)
				}
			}
		}
	default:
		if name, ok := strings.CutPrefix(id, "ctr:"); ok {
			if c, ok := m.container(name); ok && c.Project != "" {
				of = append(of, "proj:"+c.Project)
			}
		}
	}
	for _, r := range m.results {
		if r.Status >= health.Warn && mine(r.ID) && slices.ContainsFunc(breaks, func(b string) bool { return strings.HasPrefix(r.ID, b) }) {
			list = append(list, r)
		}
	}
	return list, of
}

// began is when a problem started, as the background checks saw it or as
// what it's about says itself.
func (m *Model) began(id string) time.Time {
	var at time.Time
	for _, h := range m.history { // newest first
		if h.ID != id {
			continue
		}
		if h.Kind == "problem" {
			at = h.At
		}
		if h.Kind != "still" {
			break
		}
	}
	var own time.Time
	if name, ok := strings.CutPrefix(id, "ctr:"); ok {
		if c, ok := m.container(name); ok && c.State != "running" {
			own = c.Finished
		}
	} else if name, ok := strings.CutPrefix(id, "unit:"); ok {
		if u, ok := m.unit(name); ok {
			own = u.Since
		}
	}
	if at.IsZero() || !own.IsZero() && own.Before(at) {
		return own
	}
	return at
}

// changesBefore are what changed in the hour before something went wrong:
// what was done to the same thing first, and then the latest.
func (m *Model) changesBefore(key string) (list []event, began time.Time) {
	troubles, of := m.troubles(key)
	for _, r := range troubles {
		if at := m.began(r.ID); !at.IsZero() && (began.IsZero() || at.Before(began)) {
			began = at
		}
	}
	if began.IsZero() {
		return nil, began
	}
	// A run ends after what it broke, so they're looked for a while longer.
	near := func(at time.Time) bool { return !at.Before(began.Add(-beforeFor)) && at.Before(began.Add(beforeFor)) }
	for _, e := range m.doneIn(near) {
		if !e.from.After(began) && !m.idle(e) {
			list = append(list, e)
		}
	}
	same := func(e event) bool {
		return slices.ContainsFunc(e.keys, func(k string) bool { return slices.Contains(of, k) })
	}
	sort.SliceStable(list, func(i, j int) bool {
		if a, b := same(list[i]), same(list[j]); a != b {
			return a
		}
		return list[i].to.After(list[j].to)
	})
	return list[:min(len(list), beforeMost)], began
}

// withBefore puts what changed before it in the details of what's wrong.
func (m *Model) withBefore(key string, d detail) detail {
	list, began := m.changesBefore(key)
	facts := make([]design.Fact, 0, len(list)+len(d.body.facts))
	for i, e := range list {
		f := design.Fact{ID: "events", Value: e.text + m.th.subtle.Render(" · "+earlier(began.Sub(e.to)))}
		if i == 0 {
			f.Name = beforeThis
		}
		if e.run != 0 {
			f.ID = runKey(e.run)
		}
		facts = append(facts, f)
	}
	d.body.facts = append(facts, d.body.facts...)
	return d
}

// earlier is how long before something a change was over.
func earlier(d time.Duration) string {
	switch {
	case d <= 0:
		return "at the same time"
	case d < time.Minute:
		return "just before"
	}
	return human.Duration(d) + " earlier"
}
