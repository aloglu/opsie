package tui

import (
	"slices"
	"time"

	"github.com/aloglu/opsie/internal/history"
)

// The last 24 hours of each thing in a list, small: for designs that draw
// them in its row or on its tile.

// dayParts is how finely they're kept: a quarter of an hour each.
const dayParts = 96

// day is a list's days by name, each a column's highest, and the most any of
// them was. What wasn't recorded is less than 0.
type day struct {
	of   map[string][]float64
	most float64
}

// days works them out when the history was read again, which is once a
// minute, and keeps them in between.
func (m *Model) days(kind string, each func(add func(at time.Time, name string, v float64))) day {
	if d, ok := m.hist.days[kind]; ok {
		return d
	}
	d := day{of: map[string][]float64{}}
	to := m.now
	from := to.Add(-daySpan.d)
	each(func(at time.Time, name string, v float64) {
		i := int(at.Sub(from) * dayParts / daySpan.d)
		if at.Before(from) || i >= dayParts {
			return
		}
		list := d.of[name]
		if list == nil {
			list = slices.Repeat([]float64{-1}, dayParts)
			d.of[name] = list
		}
		list[i] = max(list[i], v)
		d.most = max(d.most, v)
	})
	if m.hist.days == nil {
		m.hist.days = map[string]day{}
	}
	m.hist.days[kind] = d
	return d
}

// cpuDays are the CPU of each app, or of each of the system's services.
func (m *Model) cpuDays(kind string, list []history.AppSample) day {
	return m.days(kind, func(add func(time.Time, string, float64)) {
		for i := range list {
			for name, v := range list[i].CPU {
				add(list[i].At, name, v)
			}
		}
	})
}

// siteDays are how long each site took to answer, by its address. What was
// down has nothing.
func (m *Model) siteDays() day {
	return m.days("sites", func(add func(time.Time, string, float64)) {
		for _, s := range m.hist.sites {
			for url, v := range s.Took {
				add(s.At, url, v)
			}
		}
	})
}

// in is a day as parts of most, or nil if there's no record of it.
func (d day) in(name string, most float64) []float64 {
	list := d.of[name]
	if list == nil || most <= 0 {
		return nil
	}
	out := make([]float64, len(list))
	for i, v := range list {
		out[i] = min(v/most, 1)
	}
	return out
}

// own is a day as parts of the most it was itself, or of least if it never
// got there: next to nothing doesn't look busy.
func (d day) own(name string, least float64) []float64 {
	for _, v := range d.of[name] {
		least = max(least, v)
	}
	return d.in(name, least)
}
