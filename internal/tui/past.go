package tui

import (
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/past"
)

// pastState is what the server itself keeps of what happened to it: when it
// started, and what apt installed. See package past.
type pastState struct {
	boots    []past.Boot
	installs []past.Install
}

// aboutARestart is how soon after a restart was asked for the server is back.
const aboutARestart = 10 * time.Minute

// goingDown is how long stopping can take: what stopped then did so with the
// server.
const goingDown = 2 * time.Minute

// aptDone is how soon after apt ended the action that ran it is over.
const aptDone = 2 * time.Minute

// boots are the server's starts, oldest first. Where its log doesn't have
// them there's the last one, and what was recorded says how long it was off.
func (m *Model) boots() []past.Boot {
	if len(m.past.boots) > 0 || m.snap.Host.Boot.IsZero() {
		return m.past.boots
	}
	boot := past.Boot{At: m.snap.Host.Boot}
	for _, s := range m.hist.samples {
		if s.At.After(boot.At) {
			break
		}
		boot.Off = boot.At.Sub(s.At)
	}
	return []past.Boot{boot}
}

// bootEvents are the server's restarts, at the time it was back. How long it
// was off is told from a minute on: under that it only restarted.
func (m *Model) bootEvents() []event {
	var out []event
	for _, b := range m.boots() {
		e := event{at: b.At, from: b.At.Add(-b.Off - goingDown), to: b.At, text: "The server restarted"}
		if b.Off >= time.Minute {
			e.text = "The server was off for " + human.Duration(b.Off)
		}
		out = append(out, e)
	}
	return out
}

// restarted reports whether the server was back soon after a time, so that a
// restart asked for from here isn't told twice.
func (m *Model) restarted(at time.Time) bool {
	for _, b := range m.boots() {
		if d := b.At.Sub(at); d >= 0 && d < aboutARestart {
			return true
		}
	}
	return false
}

// installEvents are what apt did that wasn't done from here: that's told as
// what was done.
func (m *Model) installEvents() []event {
	var out []event
	for _, in := range m.past.installs {
		if !slices.ContainsFunc(m.auditList(), func(a audit.Done) bool {
			return strings.HasPrefix(a.Action, "apt.") && !a.Time.Before(in.At) && a.Time.Before(in.End.Add(aptDone))
		}) {
			var keys []string
			for _, name := range slices.Concat(in.Installed, in.Updated, in.Removed) {
				keys = append(keys, "unit:"+name+".service") // most are called that
			}
			out = append(out, event{at: in.At, from: in.At, to: in.End, text: installed(in), keys: keys})
		}
	}
	return out
}

// installed is what a run of apt did, as "Installed nginx and updated 3
// packages".
func installed(in past.Install) string {
	var parts []string
	for _, p := range []struct {
		verb  string
		names []string
	}{{"installed", in.Installed}, {"updated", in.Updated}, {"removed", in.Removed}} {
		switch len(p.names) {
		case 0:
		case 1:
			parts = append(parts, p.verb+" "+p.names[0])
		default:
			parts = append(parts, p.verb+" "+human.Plural(len(p.names), "package", "packages"))
		}
	}
	return human.Capitalize(strings.Join(parts, " and "))
}

// isReboot is whether a run restarted the server.
func (r runRecord) isReboot() bool { return r.Title == health.RebootFix().Name() }
