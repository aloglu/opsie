package tui

import (
	"fmt"
	"strings"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// Warnings that say the same of several things, such as three containers
// open to the internet, are one row wherever what needs you is listed. It
// opens to each of them. Problems are always a row each: every one has to be
// looked at by itself. Alerts are too.

// alikeID is what the row of warnings like this one is called, or "" for one
// that's always by itself. It starts as their own IDs do, so that it's on
// their page: see resultTab.
func alikeID(r health.Result) string {
	if r.Alike == "" || r.Status != health.Warn {
		return ""
	}
	kind, _, _ := strings.Cut(r.ID, ":")
	return kind + ":*" + r.Alike
}

// alikeTo are the warnings in such a row, also the ones that were put off.
func (m *Model) alikeTo(id string) []health.Result {
	if !strings.Contains(id, ":*") {
		return nil
	}
	var out []health.Result
	for _, r := range m.results {
		if alikeID(r) == id {
			out = append(out, r)
		}
	}
	return out
}

// asRow is one row of a list of results: one of them, or several that are
// alike.
type asRow []health.Result

// inRows puts the ones that are alike together, where the first of them is.
func inRows(list []health.Result) []asRow {
	var out []asRow
	at := map[string]int{}
	for _, r := range list {
		id := alikeID(r)
		if i, ok := at[id]; ok && id != "" {
			out[i] = append(out[i], r)
			continue
		}
		at[id] = len(out)
		out = append(out, asRow{r})
	}
	return out
}

func (a asRow) id() string {
	if len(a) > 1 {
		return alikeID(a[0])
	}
	return a[0].ID
}

func (a asRow) name() string {
	if len(a) > 1 {
		return fmt.Sprintf("%d %s", len(a), a[0].Alike)
	}
	return a[0].Title
}

// say is what's wrong with it, or which ones it's about.
func (a asRow) say() string {
	if len(a) == 1 {
		return a[0].Summary
	}
	names := make([]string, len(a))
	for i, r := range a {
		names[i] = r.Of
	}
	return strings.Join(names, ", ")
}

// need is the row as the pages have it.
func (a asRow) need(prefix string) design.Need {
	n := design.Need{ID: prefix + a.id(), Name: a.name(), Say: a.say(), Level: levelOf(a[0].Status)}
	if len(a) == 1 {
		n.More = firstLine(a[0].Detail)
	}
	return n
}

// rowWith is the item of a page that has what a detail view is about: the
// row it's in, when it hasn't one of its own.
func (m *Model) rowWith(tab tabID, key string) string {
	id, _ := m.rowAmong(m.items(tab), key)
	return id
}

// rowAmong is rowWith in any list. ok is false if it isn't there.
func (m *Model) rowAmong(list []string, key string) (id string, ok bool) {
	ids := map[string]bool{}
	for _, id := range list {
		ids[id] = true
	}
	if ids[key] {
		return key, true
	}
	if ids["result:"+key] {
		return "result:" + key, true // a failed service: see unitsTables
	}
	for _, r := range m.results {
		if id := "result:" + alikeID(r); "result:"+r.ID == key && ids[id] {
			return id, true
		}
	}
	return key, false
}

// alikeDetail is what a row of several opens: which ones, each opening its
// own details, and putting them all off at once.
func (m *Model) alikeDetail(id string, list []health.Result, b *detailBuilder) detail {
	kind, _, _ := strings.Cut(list[0].Alike, " ")
	d := detail{list: true, title: asRow(list).name(), headline: headline(m.th, health.Warn, statusWord(health.Warn), ""), linksTitle: human.Capitalize(kind)}
	off := 0
	for _, r := range list {
		l := link{key: "result:" + r.ID, name: r.Of, say: r.Summary, status: r.Status}
		if m.snoozed(r) {
			off++
			l.say = m.offUntil(r)
		}
		d.links = append(d.links, l)
	}
	if off < len(list) {
		d.fixes = append(d.fixes, health.Fix{Label: "Snooze", Say: "all, until tomorrow or one is worse", Special: "snooze:" + id})
	}
	if off > 0 {
		d.fixes = append(d.fixes, health.Fix{Label: "Unsnooze", Say: "shows them again now", Special: "unsnooze:" + id})
	}
	d.body = b.body
	return d
}

// offUntil says when a warning that was put off is back.
func (m *Model) offUntil(r health.Result) string {
	return "until " + m.snooze.until(r.ID).Local().Format("Mon 15:04")
}
