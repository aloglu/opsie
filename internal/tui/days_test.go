package tui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/history"
)

// A thing's own day: a column's highest, where it was, and what wasn't
// recorded isn't the same as nothing.
func TestDays(t *testing.T) {
	m := testModel(t)
	m.hist = histState{at: m.now}
	list := []history.AppSample{
		{At: m.now.Add(-25 * time.Hour), CPU: map[string]float64{"site": 90}}, // before it
		{At: m.now.Add(-12 * time.Hour), CPU: map[string]float64{"site": 10, "worker": 40}},
		{At: m.now.Add(-12*time.Hour + time.Minute), CPU: map[string]float64{"site": 20, "worker": 0}},
		{At: m.now.Add(-time.Minute), CPU: map[string]float64{"site": 0}},
	}
	d := m.cpuDays("test", list)
	if d.most != 40 {
		t.Errorf("the most is %v", d.most)
	}
	site := d.in("site", d.most)
	if len(site) != dayParts {
		t.Fatalf("%d parts", len(site))
	}
	for i, v := range site {
		switch {
		case i == dayParts/2 && v != .5, i == dayParts-1 && v != 0:
			t.Errorf("part %d is %v", i, v)
		case i != dayParts/2 && i != dayParts-1 && v >= 0:
			t.Errorf("part %d wasn't recorded and is %v", i, v)
		}
	}
	if v := d.own("site", 0)[dayParts/2]; v != 1 {
		t.Errorf("at its own highest it's %v", v)
	}
	if v := d.own("site", 80)[dayParts/2]; v != .25 {
		t.Errorf("next to nothing is %v", v)
	}
	if d.in("other", d.most) != nil {
		t.Error("there's a day of what was never recorded")
	}
	// It's kept until the history is read again.
	if got := m.cpuDays("test", nil); got.most != 40 {
		t.Error("it's worked out again for each frame")
	}
	m.histUpdated(histMsg{})
	if got := m.cpuDays("test", nil); got.most != 0 {
		t.Error("it's kept after the history was read again")
	}
}

// Tiles and lists have the day of what they show, for designs that draw it.
func TestListsHaveTheirDays(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	visited(m)
	for i := range 60 {
		m.hist.services = append(m.hist.services, history.AppSample{At: m.now.Add(-time.Duration(i) * time.Minute), CPU: map[string]float64{"docker": 5}})
	}
	docker, sites := false, 0 // one of the two sites is down
	for _, r := range m.unitsTables()[0].Rows {
		docker = docker || r.Name == "docker" && r.Day != nil
	}
	for _, r := range m.sitesTable().Rows {
		if r.Day != nil {
			sites++
		}
	}
	if !docker || sites != 1 {
		t.Errorf("docker: %v, and %d sites", docker, sites)
	}
}

// A chart knows which time of day it starts at and how long it is, and what
// happened is marked where it was.
func TestChartsKnowTheirHours(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		for r, hours := range map[string]float64{"live": 0, "12h": 12, "24h": 24} {
			m.env.Config.Graphs = r
			o := m.overview()
			if c := o.Charts[0]; c.Hours != hours || math.Abs(c.Hour-hourOf(m.now.Add(-time.Duration(hours)*time.Hour))) > .1 {
				t.Errorf("%s starts at %.1f and is %v hours long", r, c.Hour, c.Hours)
			}
			marks := m.pageMoment().Marks
			if r == "live" {
				if len(marks) != 0 {
					t.Error("live has marks")
				}
				continue
			}
			want := 1 - 6/hours
			near := func(k design.Mark) bool { return math.Abs(k.At-want) < .02 }
			if !slices.ContainsFunc(marks, near) {
				t.Errorf("%s: marks at %+v, not %.2f", r, marks, want)
			}
		}
	})
}
