package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// How a job looks, the same wherever it shows: in the detail view of what
// it's done to, in a run kept under What happened, and in the header.

// recent is how long a finished job stays in its detail view in full.
const recent = 15 * time.Minute

// jobContent is a job as a detail view shows it: what it's doing or how it
// went, its steps, and its last words if it failed.
func (m *Model) jobContent(j *job) content {
	t := m.th
	j.mu.Lock()
	defer j.mu.Unlock()
	var c content
	n := len(j.steps)
	at, _ := j.current()
	say := func(s string) {
		if len(c.about) > 0 {
			c.about = append(c.about, "")
		}
		c.about = append(c.about, s)
	}
	word := ""
	switch j.state {
	case runQueued:
		word = "waiting its turn"
	case runHeld:
		word = "held"
	case runRunning:
		word = fmt.Sprintf("%d of %d", max(at+1, 1), n)
	case runDone:
		word = "done in " + took(j.ended.Sub(j.started))
		result := ""
		if j.result != "" {
			result = ", and it works: " + j.result
		}
		say(m.outcome(j.done+result, j.partly))
		if j.meant != "" {
			say(t.subtle.Render(j.meant))
		}
	case runFailed:
		fail := n
		for i, s := range j.steps {
			if s.state == stepFailed {
				fail = i + 1
			}
		}
		word = fmt.Sprintf("failed at %d of %d", fail, n)
		say(t.dangerText.Render("✗ " + j.err))
		c.logTitle, c.log = lastWords(j.lastWords)
	case runStopped:
		word = "stopped"
		say(t.warnText.Render(stoppedWhy(j.left)))
	}
	if !j.state.over() && j.meaning != "" {
		say(j.meaning)
	}
	c.stepsTitle = j.title + " · " + word
	for _, s := range j.steps {
		c.steps = append(c.steps, m.drawnStep(s, j))
	}
	return c
}

// stoppedWhy is why a job didn't go on to its next step.
func stoppedWhy(left bool) string {
	if left {
		return "▲ Stopped before the next step, as opsie was closed."
	}
	return "▲ Stopped before the next step, as asked."
}

// outcome is what came of an action that worked, or partly did.
func (m *Model) outcome(text string, partly bool) string {
	if partly {
		return m.th.warnText.Render("▲ ") + text + "."
	}
	return m.th.okText.Render("✓ ") + text + "."
}

func lastWords(lines []string) (title string, out []design.LogLine) {
	for _, l := range lines {
		out = append(out, design.LogLine{Say: l})
	}
	if len(out) == 0 {
		return "", nil
	}
	return "Its last words", out
}

// drawnStep is one step: its name with what it's about or found, how long
// it took, and what its commands print, as they print it.
func (m *Model) drawnStep(s *jobStep, j *job) design.Step {
	out := design.Step{Say: s.name, State: design.Waiting}
	about := s.about
	if s.note != "" {
		about = s.note
	}
	if about != "" {
		out.Say += m.th.subtle.Render(" · " + about)
	}
	switch s.state {
	case stepDone:
		out.State = design.Done
	case stepNow:
		out.State, out.Took, out.Last = design.Running, took(time.Since(s.started)), j.last
		if j.live != nil {
			if l := j.live(); l != "" {
				out.Last = l
			}
		}
	case stepFailed:
		out.State = design.Failed
	case stepSkipped:
		out.State = design.Skipped
	}
	if s.state != stepNow && !s.started.IsZero() && !s.ended.IsZero() {
		out.Took = took(s.ended.Sub(s.started))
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

// withJobs puts the jobs of a detail view at its top, with their controls
// before its own actions. While one runs, its steps are in the place of
// the facts.
func (m *Model) withJobs(key string, d detail) detail {
	if len(m.jobs) == 0 || strings.HasPrefix(key, "run:") {
		return d
	}
	lead, earlier := m.jobsFor(key)
	if lead == nil {
		return d
	}
	t := m.th
	c := m.jobContent(lead)
	lead.mu.Lock()
	state, id := lead.state, lead.id
	if state.over() {
		lead.seen = true
	}
	stopAsked, back, backTo, steps, once := lead.stopAfter, lead.back, lead.backTo, len(lead.steps), lead.once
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
			next = append(next, title+t.subtle.Render(" · held: the job before it failed"))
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
				mark, word = t.dangerText.Render("✗"), r.Title+": failed"
			} else if r.Partly {
				mark = t.warnText.Render("▲")
			}
			b.row(mark + " " + word + t.subtle.Render(" · "+r.Ended.Local().Format("15:04")))
		}
	}

	var fixes []health.Fix
	sid := fmt.Sprint(id)
	switch state {
	case runRunning:
		if steps > 1 && !stopAsked {
			fixes = append(fixes, health.Fix{Label: "Stop after step", Special: "job:stop:" + sid})
		}
	case runQueued, runHeld:
		fixes = append(fixes, health.Fix{Label: "Cancel", Special: "job:drop:" + sid})
	case runFailed:
		if back != "" {
			if backTo != "" {
				c.about = append(c.about, "", "Rolling back returns to "+backTo+", which ran before.")
			}
			fixes = append(fixes, health.Fix{Label: "Roll back", Special: "job:back:" + sid})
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
	own := d.body
	d.body = c
	if state.over() {
		d.body.charts, d.body.moment, d.body.facts = own.charts, own.moment, own.facts
		if len(c.about) > 0 && len(own.about) > 0 {
			d.body.about = append(d.body.about, "")
		}
		d.body.about = append(d.body.about, own.about...)
		if len(b.body.more) > 0 && len(own.more) > 0 {
			b.body.more = append(b.body.more, "")
		}
		b.body.more = append(b.body.more, own.more...)
		if len(d.body.log) == 0 {
			d.body.logTitle, d.body.log = own.logTitle, own.log
		}
	}
	d.body.more = b.body.more
	return d
}

func (m *Model) anyHeld() bool {
	for _, h := range m.jobs {
		h.mu.Lock()
		held := h.state == runHeld
		h.mu.Unlock()
		if held {
			return true
		}
	}
	return false
}

// jobBadge is what every page says about the jobs: the one running, or
// how the last one went until it's been seen. open goes to it.
func (m *Model) jobBadge() (say design.Note, open func(m *Model) tea.Cmd) {
	if j := m.running(); j != nil {
		j.mu.Lock()
		_, s := j.current()
		step := ""
		if s != nil {
			step = " · " + strings.ToLower(s.name)
		}
		say.Text = "◷ " + j.title + step + " · " + took(time.Since(j.started))
		j.mu.Unlock()
		return say, m.openJob(j)
	}
	for i := len(m.jobs) - 1; i >= 0; i-- {
		j := m.jobs[i]
		j.mu.Lock()
		over, seen, state := j.state.over(), j.seen, j.state
		ago := agoText(m.now, j.ended)
		title, done, partly := j.title, j.done, j.partly
		j.mu.Unlock()
		if !over {
			continue
		}
		if seen {
			return design.Note{}, nil
		}
		switch state {
		case runFailed:
			say = design.Note{Text: "✗ " + title + ": failed", Level: design.Bad}
		case runStopped:
			say = design.Note{Text: "▲ " + title + ": stopped · " + ago, Level: design.Warn}
		case runDone:
			if partly {
				say = design.Note{Text: "▲ " + done + " · " + ago, Level: design.Warn}
			} else {
				say = design.Note{Text: "✓ " + done + " · " + ago}
			}
		}
		return say, m.openJob(j)
	}
	return design.Note{}, nil
}

// openJob opens the detail view a job shows in, or its run.
func (m *Model) openJob(j *job) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		j.mu.Lock()
		key := runKey(j.id)
		if len(j.keys) > 0 {
			key = j.keys[0]
		}
		if j.state.over() {
			j.seen = true
		}
		j.mu.Unlock()
		// Over whatever is open, which closing it goes back to.
		if m.modal != nil && m.modal.key == key {
			return nil
		}
		m.find = nil
		return m.openLink(key)
	}
}

// agoText is how long ago something was, in words.
func agoText(now, at time.Time) string {
	if d := now.Sub(at); d >= 10*time.Second {
		return human.Duration(d.Round(time.Second)) + " ago"
	}
	return "just now"
}

// runDetail is a kept run: its steps, how it went, and all it printed.
func (m *Model) runDetail(id string, b *detailBuilder) detail {
	t := m.th
	for _, j := range m.jobs {
		if fmt.Sprint(j.id) == id {
			j.mu.Lock()
			over := j.state.over()
			j.mu.Unlock()
			if !over {
				// Still going: it's shown as it goes.
				return detail{title: j.title, headline: headline(t, health.Info, "running", ""), body: m.jobContent(j)}
			}
		}
	}
	r, ok := m.runNamed(id)
	if !ok {
		b.text("This run isn't kept any more.", t.subtle)
		return detail{title: "Run", body: b.body}
	}
	status, word := health.OK, "worked"
	switch r.State {
	case "failed":
		status, word = health.Crit, "failed"
		b.text("✗ "+r.Err, t.dangerText)
	case "stopped":
		status, word = health.Warn, "stopped"
		b.text(stoppedWhy(r.Left), t.warnText)
	default:
		result := ""
		if r.Result != "" {
			result = ", and it worked: " + r.Result
		}
		b.text(m.outcome(r.Done+result, r.Partly), tea.NewStyle())
	}
	if r.Meant != "" {
		b.text(r.Meant, t.subtle)
	}
	summary := took(r.Ended.Sub(r.Started)) + " · " + r.Started.Local().Format("Mon 2 Jan 15:04")
	b.body.stepsTitle = "Steps"
	for _, s := range r.Steps {
		js := &jobStep{name: s.Name, about: s.About}
		switch s.State {
		case "done":
			js.state = stepDone
		case "failed":
			js.state = stepFailed
		default:
			js.state = stepSkipped
		}
		if s.Took > 0 {
			js.started, js.ended = r.Started, r.Started.Add(s.Took)
		}
		b.body.steps = append(b.body.steps, m.drawnStep(js, &job{}))
	}
	b.body.logTitle, b.body.log = lastWords(r.Last)
	if len(r.Out) > 0 {
		b.heading("What it printed")
		for _, l := range r.Out {
			b.row(t.subtle.Render(design.Clean(l)))
		}
	}
	var links []link
	if len(r.Keys) > 0 {
		links = append(links, link{key: r.Keys[0], name: "What it was done to"})
	}
	return detail{title: r.Title, headline: headline(t, status, word, summary), body: b.body, links: links, linksTitle: "More"}
}
