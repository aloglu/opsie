package tui

import (
	"os"
	"time"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// auditShown is how many actions the history lists.
const auditShown = 60

// describeAction says what a logged action did, in words.
func describeAction(e audit.Entry) string { return audit.Describe(e) }

// auditCache is the parsed log, read again only when the file changes.
type auditCache struct {
	mod  time.Time
	size int64
	list []audit.Done
}

func (m *Model) auditList() []audit.Done {
	path := m.env.Paths.AuditLog()
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if c := m.audit; c.mod.Equal(info.ModTime()) && c.size == info.Size() {
		return c.list
	}
	m.audit = auditCache{mod: info.ModTime(), size: info.Size(), list: audit.Read(path, auditShown)}
	return m.audit.list
}

func (m *Model) auditDetail(b *detailBuilder) detail {
	t := m.th
	list := m.auditList()
	if len(list) == 0 {
		b.text("Nothing yet. Every change opsie makes to the server is listed here once it's made.", t.subtle)
		return detail{title: "Actions taken", body: b.body}
	}
	b.text("Every change opsie made to the server from this dashboard, newest first. It's all in "+tildePath(m.env.Paths.AuditLog())+".", t.subtle)
	b.para = true
	failed := 0
	for _, e := range list {
		icon, rest := t.okText.Render("✓"), ""
		switch {
		case e.Unfinished:
			icon, rest = t.warnText.Render("?"), t.dim.Render(" · no result: opsie closed while it ran")
		case e.Result == "failed":
			failed++
			icon, rest = t.dangerText.Render("✗"), t.dangerText.Render(" · "+e.Error)
		}
		when := t.dim.Render(e.Time.Local().Format("2 Jan 15:04"))
		b.row(when + " " + icon + " " + describeAction(e.Entry) + rest)
	}
	summary := ""
	if failed > 0 {
		summary = human.Plural(failed, "failed", "failed")
	}
	return detail{title: "Actions taken", headline: headline(t, health.Info, "history", summary), body: b.body}
}
