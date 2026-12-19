package tui

import (
	"sort"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// killed is a container, a service or a program of which processes were
// killed for running out of memory.
type killed struct {
	name string
	// opens is the container or the service, if it's still there.
	opens, kind string
	// gone is set for a container that isn't there anymore.
	gone bool
	// kills are the newest first.
	kills []priv.Kill
}

// killsShown is how many kills of one thing its details list.
const killsShown = 20

// victim is whose process it was.
func (m *Model) victim(k priv.Kill) killed {
	switch {
	case k.Container != "":
		for _, c := range m.facts.Containers {
			if c.ID != "" && strings.HasPrefix(k.Container, c.ID) {
				return killed{name: c.Name, opens: "ctr:" + c.Name, kind: "Container"}
			}
		}
		return killed{name: k.Process, gone: true}
	case k.Unit != "":
		v := killed{name: strings.TrimSuffix(k.Unit, ".service")}
		// They may not have been read yet; its details do that.
		if _, ok := m.unit(k.Unit); ok || len(m.svc.units) == 0 {
			v.opens, v.kind = "unit:"+k.Unit, "Service"
		}
		return v
	}
	return killed{name: k.Process}
}

// killedList is whose processes were killed in the last week, the last one
// first.
func (m *Model) killedList() []*killed {
	var out []*killed
	by := map[string]*killed{}
	kills := append([]priv.Kill(nil), m.facts.Kills...)
	sort.SliceStable(kills, func(i, j int) bool { return kills[i].At.After(kills[j].At) })
	for _, k := range kills {
		v := m.victim(k)
		if by[v.name] == nil {
			by[v.name] = &v
			out = append(out, &v)
		}
		by[v.name].kills = append(by[v.name].kills, k)
	}
	return out
}

// ranOut says what was full when it was killed.
func ranOut(k priv.Kill) string {
	switch {
	case k.Limit > 0:
		return "at its limit of " + human.Bytes(k.Limit)
	case k.Own:
		return "at its own limit"
	}
	return "the server ran out"
}

// full is ranOut in a row's few words.
func full(k priv.Kill) string {
	switch {
	case k.Limit > 0:
		return human.Bytes(k.Limit) + " limit"
	case k.Own:
		return "its own limit"
	}
	return "the server ran out"
}

// times is how often.
func times(n int) string {
	if n == 1 {
		return "once"
	}
	return human.Plural(n, "time", "times")
}

// killsTable is who was killed for running out of memory, if anyone was.
func (m *Model) killsTable() design.Table {
	t := design.Table{Title: "Killed for running out", Note: "in the last week"}
	for _, v := range m.killedList() {
		last := v.kills[0]
		row := design.Line{ID: "killed:" + v.name, Name: v.name, Level: design.Warn, Text: full(last), Side: last.At.Local().Format("Mon 15:04")}
		if n := len(v.kills); n > 1 {
			row.Text = times(n) + ", " + row.Text
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// killedDetail is each time something was killed, and what to do about it.
func (m *Model) killedDetail(name string, b *detailBuilder) detail {
	for _, v := range m.killedList() {
		if v.name != name {
			continue
		}
		own, server := false, false
		for _, k := range v.kills {
			own, server = own || k.Own, server || !k.Own
		}
		if own {
			b.text("It needed more memory than it may use, so Linux ended the process that held the most. If it happens again, raise its limit, or find out what it needs so much for.", m.th.subtle)
		}
		if server {
			b.text("There was no memory left on the server, so Linux ended a process to get some back. What it ends is often the biggest, not the one that filled it: Memory's chart and what used it then say more.", m.th.subtle)
		}
		if v.opens != "" {
			b.opens(v.kind, v.name, v.opens)
		} else if v.gone {
			b.kv("Container", "not there anymore")
		}
		for i, k := range v.kills {
			if i == killsShown {
				b.kv("Before that", times(len(v.kills)-i)+" more")
				break
			}
			say := k.Process
			if k.Held > 0 {
				say += " with " + human.Bytes(k.Held)
			}
			b.kv(k.At.Local().Format("Mon 15:04"), say+", "+ranOut(k))
		}
		last := v.kills[0]
		return detail{title: v.name, headline: headline(m.th, health.Warn, "killed", human.Duration(m.now.Sub(last.At))+" ago"), body: b.body}
	}
	b.text("Nothing of it was killed in the last week.", m.th.subtle)
	return detail{title: name, body: b.body}
}

// killEvents are the kills as things that happened: what's killed again and
// again within an hour is one.
func (m *Model) killEvents() []event {
	var out []event
	for _, v := range m.killedList() {
		for i := len(v.kills) - 1; i >= 0; {
			first, n := v.kills[i].At, 0
			for ; i >= 0 && v.kills[i].At.Sub(first) < time.Hour; i-- {
				n++
			}
			text := v.name + " was killed for running out of memory"
			if n > 1 {
				text += ", " + times(n)
			}
			out = append(out, event{at: first, text: text, status: health.Warn})
		}
	}
	return out
}
