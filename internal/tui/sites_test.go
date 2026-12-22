package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
)

const (
	siteA = "https://site.example.com"
	siteB = "https://a-very-long-subdomain-name.example.com/api"
)

// visited is a server whose sites were visited every two minutes for a day:
// the first was slow for a while eight hours ago and down for ten minutes
// five hours ago, and wasn't visited at all before the last twelve hours.
func visited(m *Model) {
	for i := 24*30 - 1; i >= 0; i-- {
		ago := time.Duration(i) * 2 * time.Minute
		s := history.SiteSample{At: m.now.Add(-ago), Took: map[string]float64{siteB: 180}, Down: map[string]string{}}
		switch {
		case ago > 12*time.Hour:
		case ago >= 5*time.Hour && ago <= 5*time.Hour+10*time.Minute:
			s.Down[siteA] = "timed out"
		case ago >= 8*time.Hour && ago <= 8*time.Hour+10*time.Minute:
			s.Took[siteA] = 6000
		default:
			s.Took[siteA] = 100
		}
		m.hist.sites = append(m.hist.sites, s)
	}
}

func TestSiteChart(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		visited(m)
		m.env.Config.Graphs = "24h"
		chart := func(url string) design.Chart {
			t.Helper()
			site, _ := m.site(url)
			b := &detailBuilder{t: m.th}
			m.siteChart(site, b)
			if len(b.body.charts) != 1 {
				t.Fatalf("%d charts of %s", len(b.body.charts), url)
			}
			return b.body.charts[0]
		}
		if c := chart(siteB); c.Figure+c.Unit != "180ms" || c.Errors != nil || !strings.HasPrefix(c.Note, "avg 180 ms · high 180 ms") {
			t.Errorf("a site that's fine: %s%s, %q, %v", c.Figure, c.Unit, c.Note, c.Errors != nil)
		}
		// The last visit found it down, which is what it is now.
		c := chart(siteA)
		if c.Unit != "down" || c.Level != design.Bad || !strings.Contains(c.Note, "down once") {
			t.Errorf("a site that's down: %q %q %q", c.Figure, c.Unit, c.Note)
		}
		down := 0
		for _, v := range c.Errors {
			if v > 0 {
				down++
			}
		}
		if down < 2 || down > 4 {
			t.Errorf("ten minutes down are %d steps", down)
		}
		if c.Warn == 0 || slices.Max(c.Values) < c.Warn {
			t.Error("the slow stretch isn't past the line")
		}
		m.switchTab(tabNetwork)
		m.travelTo(m.now.Add(-8 * time.Hour))
		if c := chart(siteA); c.Figure+c.Unit != "6.0s" || c.Level != design.Warn {
			t.Errorf("eight hours ago it was %s%s", c.Figure, c.Unit)
		}
		m.travelTo(m.now.Add(-5 * time.Hour))
		if c := chart(siteA); c.Unit != "down" || c.Level != design.Bad {
			t.Errorf("five hours ago it was %s%s", c.Figure, c.Unit)
		}
		m.toNow()
		m.openItem(tabNetwork, "route:site.example.com")
		shown(m)

		// With no visits it says why.
		m.hist.sites = nil
		site, _ := m.site(siteA)
		b := &detailBuilder{t: m.th}
		if m.siteChart(site, b); len(b.body.charts) > 0 || len(b.body.about)+len(b.body.more) == 0 {
			t.Errorf("without visits: %+v", b.body)
		}
	})
}

// Network's tables are of the moment shown: how the sites answered and who
// used the network then, not how they are now.
func TestNetworkThen(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		visited(m)
		m.switchTab(tabNetwork)
		at := func(ago time.Duration) string {
			m.travelTo(m.now.Add(-ago))
			return rowsText(m.networkTables())
		}
		hasAll(t, at(5*time.Hour), "no answer", "180 ms", "1 of 2 answered")
		if got := at(5 * time.Hour); strings.Contains(got, "can't reach its app") {
			t.Errorf("that's how it is now, not then:\n%s", got)
		}
		hasAll(t, at(8*time.Hour), "6.0 s", "slow", "all 2 answered")
		hasAll(t, at(15*time.Hour), "not visited", "it answered")
		got := at(6 * time.Hour)
		hasAll(t, got, "# Apps", "391K/s")
		if strings.Contains(got, "as it is now") {
			t.Errorf("it's recorded:\n%s", got)
		}
		m.hist.sites = nil
		hasAll(t, at(5*time.Hour), "as it is now")
	})
}

// The site of an app that you stopped says so and is fine; that of one that
// crashed isn't.
func TestSiteOfAStoppedApp(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.switchTab(tabNetwork)
		m.env.Config.Sites.Check = true
		const site = "site.example.com"
		at := -1
		for i, c := range m.facts.Containers {
			if c.Name == "web" {
				at = i
			}
		}
		set := func(stopped bool) (design.Line, design.Table, *design.Detail) {
			c := &m.facts.Containers[at]
			c.State, c.Exit, c.Stopped = "exited", 1, stopped
			m.evaluate()
			m.modal = &modal{key: "route:" + site}
			table := m.sitesTable()
			for _, r := range table.Rows {
				if r.Name == site {
					return r, table, m.drawnDetail(m.modal)
				}
			}
			t.Fatal("it isn't there")
			return design.Line{}, table, nil
		}
		wrong := func() bool {
			for _, r := range m.results {
				if r.Status >= health.Warn && strings.Contains(r.ID+r.Summary, site) {
					return true
				}
			}
			return false
		}
		if row, table, d := set(false); row.Level != design.Bad || row.Main.Value != "app crashed" || table.Level != design.Bad || d.State != "down" || !wrong() {
			t.Errorf("crashed: %+v %+v, %q, %q", row, row.Main, table.Note, d.State)
		}
		if row, table, d := set(true); row.Level != design.Calm || row.Main.Value != "app stopped" || !table.Fine || !strings.HasSuffix(table.Note, " · 1 stopped") || d.State != "app stopped" || d.Level != design.Calm || wrong() {
			t.Errorf("stopped: %+v %+v, %q, %q", row, row.Main, table.Note, d.State)
		}
	})
}
