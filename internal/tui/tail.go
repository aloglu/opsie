package tui

import (
	"context"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
)

// The last lines that something wrote, in its details.

const (
	// tailShown is how many lines of it there are, and tailAsked how many
	// are read for them: some are empty.
	tailShown = 8
	tailAsked = "30"
	tailFresh = 10 * time.Second
)

type tailEntry struct {
	at      time.Time
	loading bool
	lines   []logLine
}

type tailMsg struct {
	source string
	lines  []logLine
}

// sourceOf is the log an item writes, as "ctr:<container>" or
// "unit:<service>", or "" if it has none.
func (m *Model) sourceOf(id string) string {
	kind, name, _ := strings.Cut(id, ":")
	switch kind {
	case "ctr", "unit":
		return id
	case "timer":
		for _, tm := range m.svc.timers {
			if tm.Name == name {
				return "unit:" + tm.Activates
			}
		}
	case "tunnel":
		if tn, ok := m.tunnel(name); ok {
			if tn.Kind == "service" {
				return "unit:" + tn.Name
			}
			return "ctr:" + tn.Name
		}
	case "proj":
		// An app with several containers has several logs: the first that
		// isn't well, or the first.
		first := ""
		for _, p := range m.projects() {
			if p.name != name {
				continue
			}
			for _, c := range p.containers {
				if levelOf(must(m.containerLook(c))) != design.Calm {
					return "ctr:" + c.Name
				}
				if first == "" || c.Service == name {
					first = "ctr:" + c.Name
				}
			}
		}
		return first
	case "pid":
		pid, _ := strconv.Atoi(name)
		if p, ok := m.proc(pid); ok {
			if c := m.containerFor(p); c != "" {
				return "ctr:" + c
			}
			if p.Unit != "" {
				return "unit:" + p.Unit
			}
		}
	}
	return ""
}

func must[A, B any](a A, _ B) A { return a }

// readLog is the helper's operation that reads a source's last lines.
func readLog(source, lines string) (op string, args map[string]string) {
	kind, name, _ := strings.Cut(source, ":")
	if kind == "unit" {
		return "unit.logs", map[string]string{"unit": name, "tail": lines}
	}
	return "docker.logs", map[string]string{"container": name, "tail": lines}
}

// loadTail reads the last lines an item wrote, unless that was done just
// now.
func (m *Model) loadTail(id string) tea.Cmd {
	source := m.sourceOf(id)
	if e := m.tails[source]; source == "" || e.loading || time.Since(e.at) < tailFresh || m.admin == nil || !m.admin.Alive() {
		return nil
	}
	if m.tails == nil {
		m.tails = map[string]tailEntry{}
	}
	e := m.tails[source]
	e.loading = true
	m.tails[source] = e
	admin := m.admin
	op, args := readLog(source, tailAsked)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var text string
		if admin.Call(ctx, op, args, &text) != nil {
			return tailMsg{source: source}
		}
		return tailMsg{source: source, lines: parseLogs(text)}
	}
}

func (m *Model) tailRead(msg tailMsg) {
	if m.tails == nil {
		m.tails = map[string]tailEntry{}
	}
	m.tails[msg.source] = tailEntry{at: time.Now(), lines: msg.lines}
}

// tail adds the last lines an item wrote to its details, newest first as
// on Logs.
func (m *Model) tail(id string, b *detailBuilder) {
	lines := drawnLog(m.tails[m.sourceOf(id)].lines)
	if len(lines) == 0 {
		return
	}
	lines = lines[max(len(lines)-tailShown, 0):]
	b.body.logTitle, b.body.log = "It last wrote", newestFirst(lines, func(l design.LogLine) bool { return goesOn(l.Say) })
}
