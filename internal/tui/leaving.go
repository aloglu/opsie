package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// Quitting while something is being done asks first. The helper sees the step
// it's on through either way, as it does when the connection breaks, and the
// next opsie shows it as the job it was, and how it went.

const quitSpecial = "quit"

// quit leaves, after asking when something is being done. Asked for again
// with the question open, it goes ahead.
func (m *Model) quit() tea.Cmd {
	if m.running() == nil || m.modal != nil && m.modal.fix.Special == quitSpecial {
		return m.leave()
	}
	m.find = nil
	m.modal = &modal{key: "do:quit", direct: true, stage: stageConfirm, answer: m.firstReply(), prev: m.modal,
		fix: health.Fix{Label: "Quit", Special: quitSpecial, Danger: true}}
	return nil
}

func (m *Model) leave() tea.Cmd {
	if m.admin != nil {
		m.admin.Close()
	}
	return tea.Sequence(m.saveLastSeen(), tea.Quit)
}

// quitMeans is what becomes of the running job, and of what waits behind it.
func (m *Model) quitMeans() string {
	j := m.running()
	if j == nil {
		return "What was being done is done."
	}
	j.mu.Lock()
	at, s := j.current()
	var rest []string
	for _, r := range j.steps[at+1:] {
		if r.op != "" {
			rest = append(rest, r.name)
		}
	}
	text := j.title + " isn't done yet. "
	switch {
	case s != nil && s.op == "" && s.check:
		text = j.title + " is done, and opsie is seeing whether it works. If you quit, it won't say."
	case s != nil && s.op == "":
		text += "If you quit, it stops where it is."
	case len(rest) > 0:
		step := "The step it's on"
		if s != nil {
			step = "“" + s.name + "”"
		}
		text += step + " finishes by itself, but what comes after doesn't run: " + strings.Join(rest, ", ") + "."
	default:
		text += "It finishes by itself, and opsie says how it went when you open it again."
	}
	j.mu.Unlock()
	waiting := 0
	for _, h := range m.jobs {
		h.mu.Lock()
		if h.state == runQueued {
			waiting++
		}
		h.mu.Unlock()
	}
	switch {
	case waiting == 1:
		text += " The action waiting behind it doesn't run."
	case waiting > 1:
		text += fmt.Sprintf(" The %d actions waiting behind it don't run.", waiting)
	}
	return text
}

// partOf is what the helper is told a step is part of, for showing it as that
// again. The checks at the end are left out: nothing is undone without them.
// It's called with the job locked.
func (j *job) partOf(at int) priv.Job {
	last := at
	for i, s := range j.steps {
		if s.op != "" {
			last = max(last, i)
		}
	}
	p := priv.Job{Title: j.title, Done: j.done, Label: j.fix.Name(), Op: j.fix.Op, Args: j.fix.Args, Keys: j.keys, At: at, Back: j.back, BackTo: j.backTo}
	for _, s := range j.steps[:last+1] {
		p.Steps = append(p.Steps, s.name)
	}
	return p
}

type leftMsg []priv.Left

// loadLeft asks once what the last opsie left to finish by itself.
func (m *Model) loadLeft() tea.Cmd {
	if m.leftAsked {
		return nil
	}
	m.leftAsked = true
	admin := m.caller()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var list []priv.Left
		if admin.Call(ctx, "actions.left", nil, &list) != nil || len(list) == 0 {
			return nil
		}
		return leftMsg(list)
	}
}

func (m *Model) takeLeft(list []priv.Left) tea.Cmd {
	var cmds []tea.Cmd
	for _, l := range list {
		cmds = append(cmds, m.startJob(m.leftJob(l)))
	}
	return tea.Batch(cmds...)
}

// leftJob is something that was left to finish, as the job it was: the step
// it was on waits for it, and what would have come after doesn't run.
func (m *Model) leftJob(l priv.Left) *job {
	p := priv.Job{Title: audit.Describe(audit.Entry{Action: l.Op, Args: l.Args}), Op: l.Op, Args: l.Args}
	p.Done, p.Label, p.Steps = p.Title, p.Title, []string{p.Title}
	known := l.Job != nil && l.Job.At >= 0 && l.Job.At < len(l.Job.Steps)
	if known {
		p = *l.Job
	}
	f := health.Fix{Label: p.Label, Op: p.Op, Args: p.Args, Done: p.Done}
	_, own := subjectOf(f)
	j := &job{fix: f, title: p.Title, done: p.Done, keys: p.Keys, back: p.Back, backTo: p.BackTo,
		left: true, answer: true, started: l.Started, stopAfter: p.At < len(p.Steps)-1, after: afterFix(f)}
	if len(j.keys) == 0 {
		j.keys = own
	}
	// What was typed in, like a key, isn't kept, so it can't be done again
	// from here.
	j.once = !known || p.Args["identity"] != ""
	for i, name := range p.Steps {
		s := &jobStep{name: name}
		switch {
		case i < p.At:
			s.state = stepDone
		case i == p.At:
			s.op, s.started = l.Op, l.Started
			s.do = m.awaitLeft(l.ID, s)
		}
		j.steps = append(j.steps, s)
	}
	return j
}

// awaitLeft waits until something left to finish has, and writes down how it
// went where the action was.
func (m *Model) awaitLeft(id string, s *jobStep) func(context.Context, *job) error {
	admin, log := m.caller(), m.env.Paths.AuditLog()
	return func(ctx context.Context, j *job) error {
		for {
			var list []priv.Left
			if err := admin.Call(ctx, "actions.left", map[string]string{"id": id}, &list); err != nil {
				return err
			}
			if len(list) == 0 {
				return errors.New("how it went isn't known")
			}
			if l := list[0]; !l.Running {
				if l.Told.IsZero() {
					e := audit.Entry{Time: l.Ended, Action: l.Op, Args: l.Args, Result: "ok"}
					if l.Err != "" {
						e.Result, e.Error = "failed", l.Err
					}
					_ = audit.Log(log, e)
				}
				j.mu.Lock()
				j.raw, j.told, s.ended = l.Data, !l.Told.IsZero(), l.Ended
				j.mu.Unlock()
				if l.Err != "" {
					return errors.New(l.Err)
				}
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
		}
	}
}
