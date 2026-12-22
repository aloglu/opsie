package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// An action has one screen: the question before it, its steps while it runs,
// and how it went. It takes the place of the details it was asked from, and
// closing it never stops the action: then the bar has it, on every page, and
// the tile of the app it's done to.

// asking reports whether what's open is a question.
func (d *modal) asking() bool { return d.stage != stageView && d.stage != stageJob }

// calmAfter is how long there have to be no keys and no clicks before a
// letter or a click may choose something that acts. Holding a key, or
// pressing it twice, mustn't both ask and answer.
const calmAfter = 500 * time.Millisecond

// pressed notes that something was, and whether nothing had been right before.
func (m *Model) pressed() {
	now := time.Now()
	m.calm = now.Sub(m.pressedAt) >= calmAfter
	m.pressedAt = now
}

// choice is one of the choices of an action, and what it does.
type choice struct {
	design.Choice
	press func(m *Model) tea.Cmd
}

// firstPick is the choice that's lit when an action's screen opens: the
// first, which is harmless, and on a phone none.
func (m *Model) firstPick() int {
	if m.phone() {
		return -1
	}
	return 0
}

// homeOf is the detail view that shows how an action goes itself, for one that
// has no steps to go through, or "": a speed test is watched on its card.
func homeOf(keys []string) string {
	if slices.Contains(keys, speedKey) {
		return speedKey
	}
	return ""
}

// showJob opens the screen of a job in what's open.
func (m *Model) showJob(j *job) {
	d := m.modal
	if home := homeOf(j.keys); home != "" {
		d.key, d.stage, d.job, d.direct = home, stageView, nil, false
		j.mu.Lock()
		if j.state == runDone && !j.seen {
			m.net.ended = d
		}
		j.seen = j.seen || j.state.over()
		j.mu.Unlock()
		return
	}
	d.stage, d.job, d.err = stageJob, j, ""
	d.pick, d.actScroll, d.follow = m.firstPick(), 0, true
	j.mu.Lock()
	d.jobState = j.state
	if j.state.over() {
		j.seen = true
	}
	j.mu.Unlock()
}

// watched reports whether how a job goes is what's open.
func (m *Model) watched(j *job) bool {
	home := homeOf(j.keys)
	return j == m.shownJob() || home != "" && m.modal != nil && m.modal.key == home && m.modal.stage == stageView
}

// shownJob is the job whose screen is open, or nil.
func (m *Model) shownJob() *job {
	if m.modal == nil || m.modal.stage != stageJob {
		return nil
	}
	return m.modal.job
}

// choices are what can be done on the open action's screen, the harmless one
// first.
func (m *Model) choices() []choice {
	d := m.modal
	switch d.stage {
	case stageJob:
		return m.jobChoices(d)
	case stageCountdown:
		return []choice{m.cancel("it isn't done")}
	case stageInput:
		return []choice{m.cancel("nothing is changed"),
			{design.Choice{Key: "⏎", Label: yesLabel(d.fix), Tone: toneOfDoing(d.fix)}, func(m *Model) tea.Cmd { return m.submitInput() }}}
	}
	if d.fix.Special == quitSpecial {
		return lettered([]choice{m.cancel("opsie stays open"),
			{design.Choice{Label: "Quit", Tone: toneOfDoing(d.fix)}, func(m *Model) tea.Cmd { return m.confirmFix() }}})
	}
	out := []choice{m.cancel("nothing is changed"),
		{design.Choice{Label: yesLabel(d.fix), Tone: toneOfDoing(d.fix)}, func(m *Model) tea.Cmd { return m.confirmFix() }}}
	if n := len(m.stepsAsked(d.fix)); n > 1 {
		out[1].Say = "all " + inWords(n) + " steps"
		if n == 2 {
			out[1].Say = "both steps"
		}
	}
	if alt, ok := m.otherWay(d.fix); ok {
		out = append(out, choice{design.Choice{Label: "Without a backup", Say: "no copy of its data to go back to", Tone: design.Drastic}, func(m *Model) tea.Cmd { return m.runFix(alt) }})
	}
	return lettered(out)
}

// lettered gives each choice but the first its letter.
func lettered(list []choice) []choice {
	fixes := make([]health.Fix, 0, len(list))
	for _, c := range list[1:] {
		fixes = append(fixes, health.Fix{Label: c.Label})
	}
	for i, k := range letters(fixes) {
		list[i+1].Key = k
	}
	return list
}

func (m *Model) cancel(say string) choice {
	c := choice{design.Choice{Key: "esc", Label: "Cancel", Say: say}, func(m *Model) tea.Cmd { m.leaveStage(); return nil }}
	if strings.HasPrefix(m.modal.fix.Label, "Cancel ") {
		c.Label = "Leave it" // or it would say the same as going ahead
	}
	return c
}

// yesLabel is what going ahead is called.
func yesLabel(f health.Fix) string {
	if f.Special == "config:set" && f.Label == "on" {
		return "Turn on" // as an answer "on" says nothing
	}
	return f.Label
}

// jobChoices are what can be done about a job.
func (m *Model) jobChoices(d *modal) []choice {
	j := d.job
	j.mu.Lock()
	state, id, once := j.state, fmt.Sprint(j.id), j.once
	at, _ := j.current()
	last, stopAsked := at >= len(j.steps)-1, j.stopAfter
	back := j.changed() && j.back != ""
	backTo, again := j.backTo, j.againFrom()
	steps := len(j.steps)
	j.mu.Unlock()

	shut := choice{design.Choice{Key: "esc", Label: "Close"}, func(m *Model) tea.Cmd { return m.closeJob() }}
	out := make([]choice, 1, 6)
	add := func(label, say, special string) *choice {
		f := health.Fix{Label: label, Special: special}
		out = append(out, choice{design.Choice{Label: label, Say: say, Tone: toneOfDoing(f)}, func(m *Model) tea.Cmd { return m.runFix(f) }})
		return &out[len(out)-1]
	}

	held := m.waiting(runHeld)
	switch {
	case state == runRunning:
		shut.Say = "it goes on, and a bar shows how far"
		if m.phone() {
			shut.Say = "it goes on"
		}
		if !last && !stopAsked {
			add("Stop after this step", "nothing more is started", "job:stop:"+id)
		}
	case state == runQueued:
		shut.Say = "it starts when its turn comes"
		add("Discard", "it isn't done", "job:drop:"+id)
	case state == runHeld:
		shut.Say = "it stays where it is"
		add("Continue", "with "+these(len(held)), "job:resume")
		add("Discard", "it isn't done", "job:drop:"+id)
	default:
		name, off := m.stands(j)
		switch {
		case state == runFailed && off:
			shut.Say = name + " stays off"
		case !d.direct && !m.goneFrom(d):
			shut.Say = "back to " + design.Clean(m.detailOf(d.key).title)
		}
		if open := m.logOfJob(j); open != nil {
			say := "what it writes now"
			if state == runFailed {
				say = "all of what it wrote"
			}
			add("Logs", say, "logs").press = open
		}
		if m.goneFrom(d) && len(j.keys) > 0 && (d.prev == nil || !j.belongs(d.prev.key)) {
			if key := j.keys[0]; !m.isGone(key) {
				add("Open", design.Clean(m.detailOf(key).title), "link:"+key)
			}
		}
		if d.record {
			break
		}
		if state == runFailed {
			if back {
				say := "to the images it ran before"
				if backTo != "" {
					say = "to " + backTo + ", which ran before"
				}
				add("Roll back", say, "job:back:"+id).Tag = "suggested"
			}
			if !once {
				say := ""
				switch {
				case again > 0:
					say = fmt.Sprintf("from step %d", again+1)
				case steps > 1:
					say = "from the start"
				}
				add("Retry", say, "job:retry:"+id).Tone = toneOfDoing(j.fix)
			}
		}
		if state == runDone && isUpdate(j.fix) {
			if back := m.rollBackFix(j.fix.Args["project"]); back != nil {
				add(back.Label, back.Say, "").press = func(m *Model) tea.Cmd { return m.askRollBack(j.fix.Args["project"]) }
			}
		}
		if len(held) > 0 {
			add("Continue", "with "+these(len(held)), "job:resume")
			say := "it isn't done"
			if len(held) > 1 {
				say = "they aren't done"
			}
			add("Discard rest", say, "job:dropheld")
		}
	}
	out[0] = shut
	return lettered(out)
}

// these are the actions that wait, in words.
func these(n int) string {
	if n == 1 {
		return "the one that waits"
	}
	return "the " + inWords(n) + " that wait"
}

// closeJob closes a job's screen. While it's under way that's all there is to
// see, so it closes the details too; when it's over they're under it.
func (m *Model) closeJob() tea.Cmd {
	d := m.modal
	d.job.mu.Lock()
	over := d.job.state.over()
	d.job.mu.Unlock()
	if !over || d.direct {
		m.closeModal()
		return nil
	}
	return m.leaveJob()
}

// leaveJob goes from a job's screen to the details under it, if there are any.
func (m *Model) leaveJob() tea.Cmd {
	d := m.modal
	if d.direct || m.goneFrom(d) {
		m.closeModal()
		return nil
	}
	d.stage, d.job, d.arrived, d.link, d.scroll = stageView, nil, false, "", 0
	return m.modalOpened()
}

// goneFrom reports whether there's nothing under a job's screen to go back
// to: a kept run is only that, and so is what did away with its subject.
func (m *Model) goneFrom(d *modal) bool { return strings.HasPrefix(d.key, "run:") || m.isGone(d.key) }

// isGone reports whether what a key names isn't there any more.
func (m *Model) isGone(key string) bool { return m.detailOf(key).title == goneTitle }

// logOfJob opens the log of what a job was done to, or is nil if that has
// none.
func (m *Model) logOfJob(j *job) func(m *Model) tea.Cmd {
	for _, k := range j.keys {
		if open := m.logOf(k); open != nil {
			return open
		}
	}
	return nil
}

// pressChoice does what a choice stands for. What acts needs a moment of calm
// before it, unless it was lit.
func (m *Model) pressChoice(i int, lit bool) tea.Cmd {
	list := m.choices()
	if i < 0 || i >= len(list) {
		return nil
	}
	if i > 0 && !lit && !m.calm {
		return nil
	}
	m.modal.pick = i
	return list[i].press(m)
}

// actKey handles the keys of an action's screen.
func (m *Model) actKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.modal
	key, typing := msg.String(), d.stage == stageInput
	list := m.choices()
	last := len(list) - 1
	d.pick = min(d.pick, last)
	if !typing && len(key) == 1 {
		if i := slices.IndexFunc(list, func(c choice) bool { return c.Key == key }); i >= 0 {
			return m.pressChoice(i, false)
		}
	}
	switch {
	case key == "esc", !typing && (key == "q" || key == "backspace"):
		return m.pressChoice(0, true)
	case key == "enter" && typing && d.pick < 0:
		return m.pressChoice(last, true) // it ends what's typed, as it does in any field
	case key == "enter", !typing && key == "space":
		return m.pressChoice(d.pick, true)
	case key == "tab":
		d.pick = (d.pick + 1) % len(list)
	case key == "shift+tab":
		d.pick = (max(d.pick, 0) + last) % len(list)
	case !typing && slices.Contains([]string{"down", "j", "right", "l"}, key), typing && key == "down":
		d.pick = min(d.pick+1, last)
	case !typing && slices.Contains([]string{"up", "k", "left", "h"}, key), typing && key == "up":
		d.pick = max(d.pick-1, 0)
	case key == "pgup":
		m.scrollAct(-5)
	case key == "pgdown":
		m.scrollAct(5)
	case typing:
		var cmd tea.Cmd
		d.input, cmd = d.input.Update(msg)
		d.err = ""
		return cmd
	case key == "home":
		m.scrollAct(-d.actMost)
	case key == "end":
		m.scrollAct(d.actMost)
	case d.stage != stageJob:
	case key == "[" || key == "]":
		return m.jump(key == "]")
	default:
		return m.anywhere(key)
	}
	return nil
}

// anywhere handles the keys that work in all that's open but a question.
func (m *Model) anywhere(key string) tea.Cmd {
	switch key {
	case barKey:
		return m.openBar()
	case "f5":
		return m.refresh()
	case "/":
		return m.openFind()
	case "?":
		return m.openKeys()
	}
	for _, tb := range tabs {
		if key == tb.key {
			return m.switchTab(tb.id)
		}
	}
	return nil
}

// scrollAct scrolls what an action says or prints. At its end it follows what
// comes in.
func (m *Model) scrollAct(by int) {
	d := m.modal
	d.actScroll = min(max(d.actScroll+by, 0), d.actMost)
	d.follow = d.stage == stageJob && d.actScroll == d.actMost
}

// --- what's on it ---

// act is the open action as a design draws it.
func (m *Model) act() *design.Act {
	d := m.modal
	a := &design.Act{ID: "ask"}
	if d.stage == stageJob {
		// What it was going to be asked may not be there any more.
		d.job.mu.Lock()
		if d.job.state != d.jobState {
			d.jobState, d.pick = d.job.state, m.firstPick()
		}
		d.job.mu.Unlock()
		m.jobAct(d.job, a)
	} else {
		m.question(d, a)
	}
	list := m.choices()
	a.Picked = min(d.pick, len(list)-1)
	for _, c := range list {
		a.Choices = append(a.Choices, c.Choice)
	}
	return a
}

// question is what's about to happen and what it means, something to type, or
// the last seconds before it's done.
func (m *Model) question(d *modal, a *design.Act) {
	a.Title = m.askedFor(d) + "?"
	switch d.stage {
	case stageInput:
		in := d.fix.Input
		a.Title = strings.TrimSuffix(a.Title, "?")
		a.About = []string{in.Prompt}
		value := d.input.Value()
		if in.Secret {
			value = strings.Repeat("•", len([]rune(value)))
		}
		a.Input = &design.Input{Value: value, Hint: in.Placeholder, Error: d.err, At: d.input.Position()}
		if note, _ := checkInput(in.Kind, strings.TrimSpace(d.input.Value())); note != "" {
			a.Input.Note = note
		}
		return
	case stageCountdown:
		a.Title, a.Say = doing(m.askedFor(d)), "Cancel stops it"
		a.Clock = clock(time.Duration(d.count) * time.Second)
		return
	}
	a.About = m.confirmText(d.fix, a.Title)
	if d.err != "" {
		a.About = append(a.About, "", m.th.dangerText.Render(d.err))
	}
	steps := m.stepsAsked(d.fix)
	for _, s := range steps {
		a.Steps = append(a.Steps, design.Step{Name: s.name, About: s.about})
	}
	if len(steps) > 0 {
		a.Say = human.Plural(len(steps), "step", "steps")
	}
	a.Prints = len(steps) > 0 || printing[d.fix.Op]
}

// askedFor is what a question is about: the action, and what it's done to.
func (m *Model) askedFor(d *modal) string {
	name, _ := subjectOf(d.fix)
	title := titled(d.fix, name)
	if strings.Contains(title, "{") {
		return design.Clean(m.detailOf(d.key).title) // what it's done to is still to be typed
	}
	if name == "" && d.fix.Full == "" && !d.direct {
		// What can't be told from the action itself is what was open.
		name = design.Clean(m.detailFor(d.key).title)
		if name != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(name)) {
			title = name + ": " + lowerFirst(yesLabel(d.fix))
		}
	}
	return strings.TrimSuffix(title, "?")
}

// stepsAsked are the steps of an action, when that's more than one.
func (m *Model) stepsAsked(f health.Fix) []*jobStep {
	if f.Op == "" {
		return nil
	}
	if j := m.jobFor(f, nil); len(j.steps) > 1 {
		return j.steps
	}
	return nil
}

// jobAct is a job, at whatever stage it is.
func (m *Model) jobAct(j *job, a *design.Act) {
	b := m.barOf(j)
	name, off := m.stands(j)
	a.ID, a.Title, a.Say, a.Stage, a.Level, a.Part, a.Clock = b.ID, b.Title, b.Say, b.Stage, b.Level, b.Part, b.Clock
	j.mu.Lock()
	state, many := j.state, len(j.steps) > 1
	if at, _ := j.current(); at >= 0 && many {
		a.Say = fmt.Sprintf("step %d of %d", at+1, len(j.steps))
		if j.stopAfter && !j.left && at < len(j.steps)-1 {
			a.Say += ", and then it stops"
		}
	}
	if many {
		for _, s := range j.steps {
			a.Steps = append(a.Steps, drawnStep(s, j))
		}
	}
	switch {
	case state == runDone:
		if s := j.alsoDid(); s != "" {
			a.About = append(a.About, m.outcome(s, j.partly))
		}
		if !m.phone() && slices.ContainsFunc(j.steps, func(s *jobStep) bool { return many && s.note == a.Say }) {
			a.Say = "" // its step says it; on a phone those only have their names
		}
		if j.meant != "" {
			a.About = append(a.About, m.th.subtle.Render(j.meant))
		}
	case state == runStopped:
		a.About = append(a.About, stoppedWhy(j.left))
	case many:
	case state == runFailed:
		// It has no steps to say why.
		a.About = append(a.About, m.th.dangerText.Render("✗ "+j.err))
		if a.Say = ""; off {
			a.Say = name + " is off"
		}
	default:
		if s := statement(j.fix.Confirm); s != "" {
			a.About = append(a.About, m.th.subtle.Render(s))
		}
	}
	a.Prints = j.prints() || len(j.out) > 0
	for _, l := range j.out {
		a.Output = append(a.Output, design.LogLine{Say: design.Clean(l), Level: outLevel(l)})
	}
	if s := j.said(); s != "" && state == runRunning {
		a.Output = append(a.Output, design.LogLine{Say: s})
	}
	j.mu.Unlock()
	if m.modal.record {
		// It's long over, whatever waits now.
		a.Say = strings.TrimPrefix(a.Say+" · "+j.ended.Local().Format("Mon 2 Jan 15:04"), " · ")
		return
	}
	rest, say := m.waiting(runQueued), ""
	if state.over() || state == runHeld {
		rest, say = m.waiting(runHeld), "held back"
	}
	if now := m.running(); state == runQueued && now != nil {
		a.Say = "starts when this is done: " + lowerFirst(now.title)
	}
	for _, h := range rest {
		if h != j {
			a.Next = append(a.Next, design.Row{ID: fmt.Sprint(h.id), Name: h.title, Say: say})
		}
	}
}

// outLevel is how a line of what a job printed is.
func outLevel(l string) design.Level {
	switch {
	case strings.HasPrefix(l, "✗ "):
		return design.Bad
	case strings.HasPrefix(l, "▲ "):
		return design.Warn
	case strings.HasPrefix(l, "✓ "):
		return design.Calm
	}
	return logLevel(l)
}

// statement is what a question says besides asking.
func statement(confirm string) string {
	var out, now []string
	for _, w := range strings.Fields(confirm) {
		now = append(now, w)
		switch w[len(w)-1] {
		case '.':
			out, now = append(out, now...), nil
		case '?':
			now = nil
		}
	}
	return strings.Join(append(out, now...), " ")
}

// waiting are the jobs in a state that isn't over, in their order.
func (m *Model) waiting(s runState) (out []*job) {
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.state == s {
			out = append(out, j)
		}
		j.mu.Unlock()
	}
	return out
}

// barOf is a job in a line.
func (m *Model) barOf(j *job) *design.Bar {
	j.mu.Lock()
	defer j.mu.Unlock()
	b := &design.Bar{ID: fmt.Sprint(j.id), Title: j.title}
	n := len(j.steps)
	switch j.state {
	case runQueued:
		b.Stage, b.Say = design.Going, "waits its turn"
		return b
	case runHeld:
		b.Stage, b.Say = design.Going, "held back: the action before it failed"
		return b
	case runRunning:
		b.Stage, b.Title, b.Part = design.Going, doing(j.title), j.part()
		b.Clock = clock(time.Since(j.started))
		if at, s := j.current(); s != nil && n > 1 {
			b.Say = fmt.Sprintf("%d of %d · %s", at+1, n, s.name)
		}
		return b
	}
	b.Stage, b.Part, b.Clock = design.Over, 1, clock(j.ended.Sub(j.started))
	switch j.state {
	case runDone:
		b.Title, b.Say = j.didIt(), j.result
		if j.partly {
			b.Level = design.Warn
		}
	case runFailed:
		b.Title, b.Level = couldNot(j.title), design.Bad
		if at := slices.IndexFunc(j.steps, func(s *jobStep) bool { return s.state == stepFailed }); n > 1 && at >= 0 {
			b.Say = fmt.Sprintf("failed at step %d of %d", at+1, n)
		} else if n == 1 {
			b.Say, _, _ = strings.Cut(j.err, "\n")
		}
		if name, off := m.stands(j); off {
			b.Say = strings.TrimPrefix(b.Say+" · "+name+" is off", " · ")
		}
	case runStopped:
		b.Title, b.Level = "Stopped "+lowerFirst(doing(j.title)), design.Warn
		for i, s := range j.steps {
			if s.state == stepDone {
				b.Say = fmt.Sprintf("after step %d of %d", i+1, n)
			}
		}
	}
	return b
}

// short reports whether what an action says when it's done fits in a title.
func short(s string) bool {
	return s != "" && utf8.RuneCountInString(s) <= 44 && !strings.ContainsAny(s, ";:") && !strings.Contains(s, ". ")
}

// stands is what a job was done to, and whether that's off now it's over. It
// goes by what was read after that.
func (m *Model) stands(j *job) (name string, off bool) {
	name, _ = subjectOf(j.fix)
	project, container := j.fix.Args["project"], j.fix.Args["container"]
	if project == "" && container == "" || !m.facts.At.After(j.ended) {
		return name, false
	}
	n, up := 0, 0
	for _, c := range m.facts.Containers {
		if project != "" && c.Project == project || container != "" && c.Name == container {
			if n++; c.State == "running" {
				up++
			}
		}
	}
	return name, n > 0 && up == 0
}

// barJob is the job the bar is about: the one that runs, or else the last to
// end, until it's been seen, or as long as it holds others back.
func (m *Model) barJob() *job {
	if j := m.running(); j != nil {
		return j
	}
	held := len(m.waiting(runHeld)) > 0
	for i := len(m.jobs) - 1; i >= 0; i-- {
		j := m.jobs[i]
		j.mu.Lock()
		over, seen := j.state.over(), j.seen
		j.mu.Unlock()
		if over {
			if seen && !held {
				return nil
			}
			return j
		}
	}
	return nil
}

// jobBar is the action every page has over its keys, or nil if there's none, or
// its own screen is open.
func (m *Model) jobBar() *design.Bar {
	j := m.barJob()
	if j == nil || m.watched(j) {
		return nil
	}
	b := m.barOf(j)
	b.Key = barKey
	if n := len(m.waiting(runQueued)); n > 0 {
		b.Wait = fmt.Sprint(n, " waiting")
	} else if n := len(m.waiting(runHeld)); n > 0 {
		b.Wait = fmt.Sprint(n, " held back")
	}
	return b
}

// barKey opens what's in the bar. It does nothing else on any page.
const barKey = "p"

// openBar opens the action in the bar, over whatever is open.
func (m *Model) openBar() tea.Cmd {
	j := m.barJob()
	if j == nil || m.watched(j) {
		return nil
	}
	m.find = nil
	key := runKey(j.id)
	if len(j.keys) > 0 {
		key = j.keys[0]
	}
	m.modal = &modal{key: key, direct: true, prev: m.modal}
	m.showJob(j)
	return nil
}

// tileNow is what's being done to an app, for its tile: in a word or two, and
// how far it is.
func (m *Model) tileNow(id string, own func(container string) bool) *design.Bar {
	for i := len(m.jobs) - 1; i >= 0; i-- {
		j := m.jobs[i]
		j.mu.Lock()
		mine := j.belongs(id) || own(j.fix.Args["container"])
		show := j.state == runRunning || j.state.over() && !j.seen
		state, partly := j.state, j.partly
		j.mu.Unlock()
		if !mine || !show {
			continue
		}
		b := m.barOf(j)
		at, _, _ := strings.Cut(b.Say, " · ")
		b.Say = ""
		label := strings.TrimSuffix(j.fix.Label, " all")
		switch state {
		case runRunning:
			b.Title, b.Say = lowerFirst(doing(label)), at
		case runDone:
			b.Title = lowerFirst(did(label))
			if partly {
				b.Title = "partly done"
			}
		case runFailed:
			b.Title = "failed"
		case runStopped:
			b.Title = "stopped"
		}
		return b
	}
	return nil
}
