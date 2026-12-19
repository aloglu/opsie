package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/systemd"
)

// ranOutOften is a server where worker reached its limit three times, twice
// within an hour, a container that's gone did once, and the server ran out
// once, for which a service paid.
func ranOutOften(m *Model) {
	id := strings.Repeat("0123456789abcdef", 4)
	for i := range m.facts.Containers {
		if m.facts.Containers[i].Name == "worker" {
			m.facts.Containers[i].ID = id[:12]
		}
	}
	own := priv.Kill{Process: "node", PID: 4242, Container: id, Held: 509 << 20, Own: true, Limit: 512 << 20}
	at := func(k priv.Kill, ago time.Duration) priv.Kill { k.At = m.now.Add(-ago); return k }
	m.facts.Kills = []priv.Kill{
		at(priv.Kill{Process: "postgres", Unit: "postgresql.service", Held: 2 << 30}, 80*time.Hour),
		at(own, 30*time.Hour),
		at(priv.Kill{Process: "convert", Container: strings.Repeat("f", 64), Own: true}, 20*time.Hour),
		at(own, 3*time.Hour),
		at(own, 150*time.Minute),
	}
}

func TestKilledForRunningOut(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		newTabs(m)
		m.tab = tabMemory
		has := func() bool { return strings.Contains(rowsText(m.memoryTables()), "killed:") }
		if has() || strings.Contains(m.render(), "Killed") {
			t.Error("it lists kills there weren't")
		}
		if n := len(m.killEvents()); n != 0 {
			t.Errorf("%d kills happened that didn't", n)
		}

		ranOutOften(m)
		m.svc.units = append(m.svc.units, systemd.Unit{Name: "postgresql.service"})
		rows := m.killsTable().Rows
		ago := func(d time.Duration) string { return m.now.Add(-d).Local().Format("Mon 15:04") }
		want := [][3]string{
			{"killed:worker", "3 times, 512M limit", ago(150 * time.Minute)},
			{"killed:convert", "its own limit", ago(20 * time.Hour)},
			{"killed:postgresql", "the server ran out", ago(80 * time.Hour)},
		}
		if len(rows) != len(want) {
			t.Fatalf("%d rows: %+v", len(rows), rows)
		}
		for i, w := range want {
			if r := rows[i]; r.ID != w[0] || r.Text != w[1] || r.Side != w[2] || r.Level != design.Warn {
				t.Errorf("row %d is %+v, want %v", i, r, w)
			}
		}

		d := m.detailFor("killed:worker")
		if len(d.body.facts) != 4 || d.body.facts[0].ID != "ctr:worker" || d.body.facts[1].Value != "node with 509M, at its limit of 512M" {
			t.Errorf("worker's details say %+v", d.body.facts)
		}
		if d := m.detailFor("killed:postgresql"); d.body.facts[0].ID != "unit:postgresql.service" {
			t.Errorf("the service doesn't open: %+v", d.body.facts)
		}
		if d := m.detailFor("killed:convert"); d.body.facts[0].ID != "" || d.body.facts[0].Value != "not there anymore" {
			t.Errorf("a container that's gone says %+v", d.body.facts)
		}

		// What's killed again and again doesn't fill its details.
		often := *m
		for range 30 {
			often.facts.Kills = append(often.facts.Kills, m.facts.Kills[4])
		}
		facts := often.detailFor("killed:worker").body.facts
		if last := facts[len(facts)-1]; len(facts) != killsShown+2 || last.Value != "13 times more" {
			t.Errorf("33 kills are %d facts, the last %+v", len(facts), last)
		}

		// Twice within an hour is one thing that happened, and Overview's
		// day has no more than a day.
		var told []string
		for _, e := range m.events() {
			if strings.Contains(e.text, "killed") {
				told = append(told, e.text)
			}
		}
		if got := strings.Join(told, "; "); got != "convert was killed for running out of memory; worker was killed for running out of memory, 2 times" {
			t.Errorf("it says %q", got)
		}
	})
}
