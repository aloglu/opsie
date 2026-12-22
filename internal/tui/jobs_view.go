package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// What a job says where its own screen isn't open: in the details of what
// it's done to. Its screen is in act.go.

// recent is how long a finished job stays in the details of what it was done
// to.
const recent = 15 * time.Minute

// stoppedWhy is why a job didn't go on to its next step.
func stoppedWhy(left bool) string {
	if left {
		return "Stopped before the next step, as opsie was closed."
	}
	return "Stopped before the next step, as asked."
}

// outcome is what came of an action that worked, or partly did.
func (m *Model) outcome(text string, partly bool) string {
	if partly {
		return m.th.warnText.Render("▲ ") + text + "."
	}
	return m.th.okText.Render("✓ ") + text + "."
}

// drawnStep is one step: what it does, found, or failed on, and how long it
// took.
func drawnStep(s *jobStep, j *job) design.Step {
	out := design.Step{Name: s.name, About: cmp.Or(s.note, s.about)}
	switch s.state {
	case stepDone:
		out.State = design.Done
	case stepNow:
		out.State, out.Took = design.Running, clock(time.Since(s.started))
	case stepFailed:
		out.State, out.About = design.Failed, human.Capitalize(j.err)
	case stepSkipped:
		out.State = design.Skipped
	}
	if s.state != stepNow && !s.started.IsZero() && !s.ended.IsZero() {
		out.Took = clock(s.ended.Sub(s.started))
	}
	return out
}

// took is a step's or job's time, in whole seconds.
func took(d time.Duration) string {
	if d < time.Second {
		return "0s"
	}
	return human.Duration(d.Round(time.Second))
}

// jobsFor are the jobs that show in a detail view: the one that matters
// most first. That's the one running; else the failure that holds the
// rest, which wants an answer; else one waiting; else the last to end.
func (m *Model) jobsFor(key string) (lead *job, earlier []*job) {
	var mine []*job
	for i := len(m.jobs) - 1; i >= 0; i-- {
		if m.jobs[i].belongs(key) {
			mine = append(mine, m.jobs[i])
		}
	}
	pick := func(ok func(j *job) bool) {
		for _, j := range mine {
			j.mu.Lock()
			yes := ok(j)
			j.mu.Unlock()
			if lead == nil && yes {
				lead = j
			}
		}
	}
	pick(func(j *job) bool { return j.state == runRunning })
	if lead == nil && m.anyHeld() {
		// The last failure, if it's the one that holds them.
		for i := len(m.jobs) - 1; i >= 0; i-- {
			h := m.jobs[i]
			h.mu.Lock()
			failed := h.state == runFailed
			h.mu.Unlock()
			if failed {
				if h.belongs(key) {
					lead = h
				}
				break
			}
		}
	}
	pick(func(j *job) bool { return !j.state.over() })
	if lead == nil && len(mine) > 0 {
		// The last to end, while it's new or recent.
		j := mine[0]
		j.mu.Lock()
		show := !j.seen || time.Since(j.ended) < recent
		j.mu.Unlock()
		if show {
			lead = j
		}
	}
	for _, j := range mine {
		if j == lead {
			continue
		}
		j.mu.Lock()
		show := j.state.over() && time.Since(j.ended) < 2*recent
		j.mu.Unlock()
		if show {
			earlier = append(earlier, j)
		}
	}
	return lead, earlier
}

// withJobs puts what a job says in the details of what it's done to: how it
// went, with what can be done about that, or how far it is. Its steps are on
// its own screen, which a fact at the top opens.
func (m *Model) withJobs(key string, d detail) detail {
	if len(m.jobs) == 0 || strings.HasPrefix(key, "run:") {
		return d
	}
	lead, earlier := m.jobsFor(key)
	if lead == nil || homeOf(lead.keys) == key {
		return d // or it says how it goes itself
	}
	t := m.th
	now := m.barOf(lead)
	lead.mu.Lock()
	state, id := lead.state, lead.id
	if state.over() {
		lead.seen = true
	}
	back, once := "", lead.once
	if lead.changed() {
		back = lead.back
	}
	var about []string
	fact := design.Fact{ID: runKey(id)}
	switch state {
	case runQueued:
		fact.Name, fact.Value = "Waiting", lead.title+" · starts when its turn comes"
	case runHeld:
		fact.Name, fact.Value = "Held back", lead.title+" · the action before it failed"
	case runRunning:
		fact.Name, fact.Value = "Now", now.Title
		if now.Say != "" {
			fact.Value += " · " + now.Say
		}
	default:
		// What was done is said once: here, and under it only what there's
		// to add to that.
		title := lead.title
		if state == runDone {
			title = lead.didIt()
		}
		fact.Name, fact.Value = "Last action", title+" · took "+took(lead.ended.Sub(lead.started))
		if s := m.howItWent(lead); s != "" {
			about = []string{s}
		}
		if lead.meant != "" {
			if len(about) > 0 {
				about = append(about, "")
			}
			about = append(about, t.subtle.Render(lead.meant))
		}
	}
	if back != "" && lead.backTo != "" && state == runFailed {
		about = append(about, "", "Rolling back returns to "+lead.backTo+", which ran before.")
	}
	lead.mu.Unlock()

	b := &detailBuilder{t: t}
	// What waits behind it.
	var next []string
	for _, h := range m.jobs {
		if h == lead {
			continue
		}
		h.mu.Lock()
		s, title := h.state, h.title
		h.mu.Unlock()
		switch s {
		case runQueued:
			when := "starts when this is done"
			if state.over() {
				when = "waiting its turn"
			}
			next = append(next, title+t.subtle.Render(" · "+when))
		case runHeld:
			next = append(next, title+t.subtle.Render(" · held back: the action before it failed"))
		}
	}
	if len(next) > 0 {
		b.heading("Next")
		for _, l := range next {
			b.row(l)
		}
	}
	if len(earlier) > 0 {
		b.heading("Earlier")
		for _, e := range earlier {
			r := recordOf(e)
			mark, word := t.okText.Render("✓"), r.Done
			if r.failed() {
				mark, word = t.dangerText.Render("✗"), couldNot(r.Title)
			} else if r.Partly {
				mark = t.warnText.Render("▲")
			}
			b.row(mark + " " + word + t.subtle.Render(" · "+r.Ended.Local().Format("15:04")))
		}
	}

	var fixes []health.Fix
	sid := fmt.Sprint(id)
	switch state {
	case runQueued, runHeld:
		fixes = append(fixes, health.Fix{Label: "Cancel", Special: "job:drop:" + sid})
	case runFailed:
		if back != "" {
			fixes = append(fixes, health.Fix{Label: "Roll back", Special: "job:back:" + sid})
			d.fixes = slices.DeleteFunc(slices.Clone(d.fixes), func(f health.Fix) bool { return f.Op == "compose.rollback" }) // it's the same
		}
		if !once {
			fixes = append(fixes, health.Fix{Label: "Retry", Special: "job:retry:" + sid})
		}
	}
	if m.anyHeld() {
		fixes = append(fixes, health.Fix{Label: "Continue", Special: "job:resume"},
			health.Fix{Label: "Discard rest", Special: "job:dropheld"})
	}
	d.fixes = append(fixes, d.fixes...)
	if len(about) > 0 && len(d.body.about) > 0 {
		about = append(about, "")
	}
	d.body.news = append(about, d.body.news...)
	d.body.facts = append([]design.Fact{fact}, d.body.facts...)
	if len(b.body.more) > 0 && len(d.body.more) > 0 {
		b.body.more = append(b.body.more, "")
	}
	d.body.more = append(b.body.more, d.body.more...)
	return d
}

// didIt is what a job that worked did, as its title.
func (j *job) didIt() string {
	if short(j.done) {
		return j.done
	}
	return did(j.title)
}

// alsoDid is what there's to say of what it did that isn't in that title.
func (j *job) alsoDid() string {
	rest, ok := strings.CutPrefix(j.done, j.didIt())
	if ok {
		rest = strings.TrimLeft(rest, ";:,. ")
	}
	return strings.TrimSuffix(human.Capitalize(rest), ".")
}

// howItWent is what there's to say of a finished job besides its title, or "".
// It's called with it locked.
func (m *Model) howItWent(j *job) string {
	switch j.state {
	case runFailed:
		return m.th.dangerText.Render("✗ " + j.err)
	case runStopped:
		return m.th.warnText.Render("▲ " + stoppedWhy(j.left))
	}
	say := j.alsoDid()
	if j.result != "" {
		found := j.result
		if first, _, _ := strings.Cut(found, " "); !strings.Contains(first, ".") { // or it's a site
			found = human.Capitalize(found)
		}
		say = strings.TrimPrefix(say+". "+found, ". ")
	}
	if say == "" {
		return ""
	}
	return m.outcome(say, j.partly)
}

func (m *Model) anyHeld() bool { return len(m.waiting(runHeld)) > 0 }

// jobNamed is a job of this session with an id, as text, or nil.
func (m *Model) jobNamed(id string) *job {
	for _, j := range m.jobs {
		if fmt.Sprint(j.id) == id {
			return j
		}
	}
	return nil
}

// jobOf is a kept run as the job it was, for showing it as one.
func jobOf(r runRecord) *job {
	j := &job{id: r.ID, title: r.Title, done: r.Done, keys: r.Keys, started: r.Started, ended: r.Ended, seen: true,
		err: r.Err, result: r.Result, meant: r.Meant, out: append(r.Out[:len(r.Out):len(r.Out)], r.Last...), partly: r.Partly, left: r.Left, once: true}
	j.state = map[string]runState{"failed": runFailed, "stopped": runStopped}[r.State]
	if j.state == runQueued {
		j.state = runDone
	}
	for _, s := range r.Steps {
		js := &jobStep{name: s.Name, about: s.About, state: stepSkipped}
		switch s.State {
		case "done":
			js.state = stepDone
		case "failed":
			js.state = stepFailed
		}
		if s.Took > 0 {
			js.started, js.ended = r.Started, r.Started.Add(s.Took)
		}
		j.steps = append(j.steps, js)
	}
	return j
}

// runDetail is what a kept run opens to when it isn't there any more. One
// that is has a screen: see act.go.
func (m *Model) runDetail(id string, b *detailBuilder) detail {
	if r, ok := m.runNamed(id); ok {
		return detail{title: r.Title}
	}
	b.text("This run isn't kept any more.", m.th.subtle)
	return detail{title: "Run", body: b.body}
}
