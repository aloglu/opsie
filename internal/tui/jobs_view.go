package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// How a job looks, the same wherever it shows: in the detail view of what
// it's done to, in a run kept under What happened, and in the header.

// recent is how long a finished job stays in its detail view in full.
const recent = 15 * time.Minute

// jobLines draws a job: its steps, what it's printing, how it went.
func (m *Model) jobLines(j *job, inner int) []string {
	t := m.th
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []string
	n := len(j.steps)
	at, _ := j.current()
	badge, titleStyle := "", t.bold
	switch j.state {
	case runQueued:
		badge = t.subtle.Render("waiting its turn")
	case runHeld:
		badge = t.warnText.Render("held")
	case runRunning:
		badge = t.subtle.Render(fmt.Sprintf("%d of %d", max(at+1, 1), n))
	case runDone:
		badge = t.okText.Render("done in " + took(j.ended.Sub(j.started)))
	case runFailed:
		fail := n
		for i, s := range j.steps {
			if s.state == stepFailed {
				fail = i + 1
			}
		}
		badge = t.dangerText.Render(fmt.Sprintf("failed at %d of %d", fail, n))
		titleStyle = t.dangerText.Bold(true)
	case runStopped:
		badge = t.warnText.Render("stopped, as asked")
	}
	out = append(out, headingStyled(t, titleStyle, j.title, badge, inner))
	for _, s := range j.steps {
		out = append(out, m.stepLines(s, j, inner)...)
	}
	switch j.state {
	case runDone:
		line := t.okText.Render("✓ ") + j.done
		if j.partly {
			line = t.warnText.Render("▲ ") + j.done
		}
		if j.result != "" {
			line += ", and it works: " + j.result
		}
		out = append(out, "")
		out = append(out, wrap(line+".", inner)...)
		if j.meant != "" {
			for _, l := range wrap(j.meant, inner) {
				out = append(out, t.subtle.Render(l))
			}
		}
	case runFailed:
		out = append(out, "")
		for _, l := range wrap("✗ "+j.err, inner) {
			out = append(out, t.dangerText.Render(l))
		}
		if len(j.lastWords) > 0 {
			out = append(out, "", t.subtle.Render("Its last words:"))
			for _, l := range j.lastWords {
				out = append(out, t.solid(t.surface, " "+fit(l, inner-2)+" "))
			}
		}
	case runStopped:
		out = append(out, "", t.warnText.Render(fit("Stopped before the next step, as asked.", inner)))
	}
	if !j.state.over() && j.meaning != "" {
		out = append(out, "", t.heading("What it means", "", inner, false))
		for _, l := range wrap(j.meaning, inner) {
			out = append(out, t.subtle.Render(l))
		}
	}
	return out
}

// stepLines is one step: its mark, name, what it's about or found, and
// how long it took. On a narrow view what it's about goes under the name.
func (m *Model) stepLines(s *jobStep, j *job, inner int) []string {
	t := m.th
	var mark, name string
	switch s.state {
	case stepDone:
		mark, name = t.okText.Render("✓"), s.name
	case stepNow:
		mark, name = t.accentText.Bold(true).Render("◷"), t.bold.Render(s.name)
	case stepFailed:
		mark, name = t.dangerText.Bold(true).Render("✗"), t.dangerText.Bold(true).Render(s.name)
	default:
		mark, name = t.dim.Render("○"), t.subtle.Render(s.name)
	}
	about := s.about
	if s.note != "" {
		about = s.note
	}
	aboutStyle := t.subtle
	if s.state == stepWaiting || s.state == stepSkipped {
		aboutStyle = t.dim
	}
	right := ""
	switch {
	case s.state == stepNow:
		right = t.accentText.Render(took(time.Since(s.started)))
	case !s.started.IsZero() && !s.ended.IsZero():
		right = t.subtle.Render(took(s.ended.Sub(s.started)))
	}
	var out []string
	const nameW = 20
	if inner >= 64 {
		left := "  " + mark + " " + fit(name, nameW) + " " + aboutStyle.Render(fit(about, inner-nameW-14))
		line, _ := spread(left, right, inner)
		out = append(out, line)
	} else {
		line, _ := spread("  "+mark+" "+fit(name, inner-12), right, inner)
		out = append(out, line)
		if about != "" {
			out = append(out, "    "+aboutStyle.Render(fit(about, inner-4)))
		}
	}
	// What the step's commands print, as they print it.
	if s.state == stepNow {
		live := j.last
		if j.live != nil {
			if l := j.live(); l != "" {
				live = l
			}
		}
		if live != "" {
			out = append(out, "    "+t.dim.Render(fit(live, inner-4)))
		}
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

func headingStyled(t theme, style lipgloss.Style, title, badge string, inner int) string {
	h := t.heading(title, badge, inner, false)
	if style.GetBold() {
		// The heading's own title, in the job's colour.
		h = strings.Replace(h, t.bold.Render(title), style.Render(title), 1)
	}
	return h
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
// before its own actions.
func (m *Model) withJobs(key string, d detail, inner int) detail {
	if len(m.jobs) == 0 || strings.HasPrefix(key, "run:") {
		return d
	}
	lead, earlier := m.jobsFor(key)
	if lead == nil {
		return d
	}
	t := m.th
	lines := m.jobLines(lead, inner)
	lead.mu.Lock()
	state, id := lead.state, lead.id
	if state.over() {
		lead.seen = true
	}
	stopAsked, back, backTo, steps := lead.stopAfter, lead.back, lead.backTo, len(lead.steps)
	lead.mu.Unlock()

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
			next = append(next, "  "+t.dim.Render("○")+" "+t.subtle.Render(fit(title, 24))+" "+t.dim.Render(when))
		case runHeld:
			next = append(next, "  "+t.dim.Render("○")+" "+t.subtle.Render(fit(title, 24))+" "+t.dim.Render("held: the job before it failed"))
		}
	}
	if len(next) > 0 {
		lines = append(lines, "", t.heading("Next", t.dim.Render(fmt.Sprint(len(next))), inner, false))
		for _, l := range next {
			lines = append(lines, fit(l, inner))
		}
	}
	for _, e := range earlier {
		r := recordOf(e)
		mark, word := t.okText.Render("✓"), r.Done
		if r.failed() {
			mark, word = t.dangerText.Render("✗"), r.Title+": failed"
		} else if r.Partly {
			mark = t.warnText.Render("▲")
		}
		if len(lines) > 0 && !strings.HasPrefix(lines[len(lines)-1], "  ") {
			lines = append(lines, "")
		}
		lines = append(lines, fit(mark+" "+t.subtle.Render(word+" · "+r.Ended.Local().Format("15:04")), inner))
	}

	var fixes []health.Fix
	sid := fmt.Sprint(id)
	switch state {
	case runRunning:
		if steps > 1 && !stopAsked {
			fixes = append(fixes, health.Fix{Label: "Stop after this step", Special: "job:stop:" + sid})
		}
	case runQueued, runHeld:
		fixes = append(fixes, health.Fix{Label: "Don't run it", Special: "job:drop:" + sid})
	case runFailed:
		if back != "" {
			label := "Go back"
			if backTo != "" {
				label = "Go back to " + backTo
			}
			fixes = append(fixes, health.Fix{Label: label, Special: "job:back:" + sid})
		}
		fixes = append(fixes, health.Fix{Label: "Try again", Special: "job:retry:" + sid})
	}
	if m.anyHeld() {
		fixes = append(fixes, health.Fix{Label: "Go on with the rest", Special: "job:resume"},
			health.Fix{Label: "Drop the rest", Special: "job:dropheld"})
	}
	d.fixes = append(fixes, d.fixes...)
	if len(d.body) > 0 {
		lines = append(lines, "")
	}
	d.body = append(lines, d.body...)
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

// jobBadge is what the header says about the jobs: the one running, or
// how the last one went until it's been seen. open goes to it.
func (m *Model) jobBadge() (text string, open func(m *Model) tea.Cmd) {
	t := m.th
	if j := m.running(); j != nil {
		j.mu.Lock()
		_, s := j.current()
		step := ""
		if s != nil {
			step = " · " + strings.ToLower(s.name)
		}
		text = t.accentText.Render("◷ " + j.title + step + " · " + took(time.Since(j.started)))
		j.mu.Unlock()
		return text, m.openJob(j)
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
			return "", nil
		}
		switch state {
		case runFailed:
			text = t.dangerText.Bold(true).Render("✗ " + title + ": failed")
		case runStopped:
			text = t.warnText.Render("▲ " + title + ": stopped · " + ago)
		case runDone:
			if partly {
				text = t.warnText.Render("▲ " + done + " · " + ago)
			} else {
				text = t.okText.Render("✓ " + done + " · " + ago)
			}
		}
		return text, m.openJob(j)
	}
	return "", nil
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
		m.modal = &modal{key: key}
		return m.modalOpened()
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
				// Still going: it's drawn as it goes.
				b.body = append(b.body, m.jobLines(j, b.inner)...)
				return detail{title: j.title, headline: headline(t, health.Info, "running", "")}
			}
		}
	}
	r, ok := m.runNamed(id)
	if !ok {
		return detail{title: "Run", body: []string{t.subtle.Render("This run isn't kept any more.")}}
	}
	status, word := health.OK, "worked"
	switch r.State {
	case "failed":
		status, word = health.Crit, "failed"
	case "stopped":
		status, word = health.Warn, "stopped"
	}
	summary := took(r.Ended.Sub(r.Started)) + " · " + r.Started.Local().Format("Mon 2 Jan 15:04")
	b.body = append(b.body, t.heading("Steps", "", b.inner, false))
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
		b.body = append(b.body, m.stepLines(js, &job{}, b.inner)...)
	}
	b.body = append(b.body, "")
	switch {
	case r.failed():
		for _, l := range wrap("✗ "+r.Err, b.inner) {
			b.body = append(b.body, t.dangerText.Render(l))
		}
		if len(r.Last) > 0 {
			b.body = append(b.body, "", t.subtle.Render("Its last words:"))
			for _, l := range r.Last {
				b.body = append(b.body, t.solid(t.surface, " "+fit(l, b.inner-2)+" "))
			}
		}
	case r.State == "stopped":
		b.body = append(b.body, t.warnText.Render("Stopped before the next step, as asked."))
	default:
		line := t.okText.Render("✓ ") + r.Done
		if r.Partly {
			line = t.warnText.Render("▲ ") + r.Done
		}
		if r.Result != "" {
			line += ", and it worked: " + r.Result
		}
		b.body = append(b.body, wrap(line+".", b.inner)...)
	}
	if r.Meant != "" {
		b.body = append(b.body, "", t.heading("What it meant", "", b.inner, false))
		for _, l := range wrap(r.Meant, b.inner) {
			b.body = append(b.body, t.subtle.Render(l))
		}
	}
	if len(r.Out) > 0 {
		b.body = append(b.body, "", t.heading("What it printed", t.dim.Render(human.Plural(len(r.Out), "line", "lines")), b.inner, false))
		for _, l := range r.Out {
			b.body = append(b.body, t.solid(t.surface, " "+fit(l, b.inner-2)+" "))
		}
	}
	var links []link
	if len(r.Keys) > 0 {
		links = append(links, link{key: r.Keys[0], line: "What it was done to"})
	}
	return detail{title: r.Title, headline: headline(t, status, word, summary), body: b.body, links: links, linksTitle: "More"}
}
