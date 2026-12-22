package tui

import (
	"fmt"
	"slices"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/sites"
)

// How the sites answered over the last day, as the background checks' visits
// found them.

// visitHold is how long a visit says how a site is: until the next is due,
// and some.
func (m *Model) visitHold() time.Duration {
	return m.env.Config.Sites.Visit() + 2*daySpan.step
}

// sitesThen is how each site was at the moment shown: the worst of its step's
// visits, or the last one before it.
func (m *Model) sitesThen() map[string]sites.Result {
	start, end := m.notchAt(m.span())
	out := map[string]sites.Result{}
	for _, s := range m.hist.sites {
		if s.At.Before(start.Add(-m.visitHold())) || !s.At.Before(end) {
			continue
		}
		see := func(r sites.Result) {
			if was, ok := out[r.URL]; ok && !was.At.Before(start) && (!was.Up() || r.Up() && was.Took > r.Took) {
				return // worse, and in this step too
			}
			out[r.URL] = r
		}
		for url, v := range s.Took {
			see(sites.Result{URL: url, At: s.At, Status: 200, Took: time.Duration(v * float64(time.Millisecond))})
		}
		for url, why := range s.Down {
			see(sites.Result{URL: url, At: s.At, Err: why})
		}
	}
	return out
}

// answerTime writes how long an answer took, in milliseconds.
func answerTime(v float64) string {
	if v >= 999.5 {
		return fmt.Sprintf("%.1f s", v/1000)
	}
	return ms(time.Duration(v * float64(time.Millisecond)))
}

// siteChart charts how fast a site answered, and when it didn't. It's scaled
// by what the chart shows.
func (m *Model) siteChart(site sites.Result, b *detailBuilder) []health.Fix {
	if m.hist.at.IsZero() || !m.haveDay() {
		return nil
	}
	in := m.rangeIn(daySpans)
	r := reading{name: "Answers in", kind: design.Network, show: answerTime, hold: int(m.visitHold() / in.step),
		pick: func(s history.Sample) (float64, bool) { return s.CPU, true }}
	from, to := m.spanAt(in)
	errs := make([]float64, in.steps())
	times, visits := 0, 0
	var downAt time.Time
	// It was down from a visit that found it so until the next one.
	until := func(at time.Time) {
		if downAt.IsZero() {
			return
		}
		if last := downAt.Add(m.visitHold()); at.After(last) {
			at = last
		}
		first, last := int(downAt.Sub(from)/in.step), int(at.Sub(from)/in.step)
		for i := first; i <= min(last, len(errs)-1); i++ {
			errs[i] = 1
		}
	}
	for _, s := range m.hist.sites {
		if s.At.Before(from) || !s.At.Before(to) {
			continue
		}
		if v, ok := s.Took[site.URL]; ok {
			visits++
			until(s.At.Add(-1))
			downAt = time.Time{}
			r.samples = append(r.samples, history.Sample{At: s.At, CPU: v})
		} else if _, ok := s.Down[site.URL]; ok {
			visits++
			if downAt.IsZero() {
				times++
			}
			until(s.At)
			downAt = s.At
		}
	}
	until(m.now)
	if visits == 0 {
		b.text("How fast it answers is recorded while the background checks are on.", m.th.dim)
		return nil
	}
	if r.samples == nil {
		r.samples = []history.Sample{} // its own, though there are none
	}
	avg, high, _, _ := peak(r.samples, from, to, r.pick)
	if site.Up() {
		r.last = float64(site.Took) / float64(time.Millisecond)
	}
	r.top = niceTop(max(high, r.last))
	if slow := float64(m.env.Config.Sites.Slow()) / float64(time.Millisecond); slow <= r.top {
		r.warn = slow
	}
	switch {
	case times == 0:
		r.note = m.averages(r, in)
	case len(r.samples) == 0:
		r.note = "never answered"
	case times == 1:
		r.note = "avg " + answerTime(avg) + " · down once"
	default:
		r.note = fmt.Sprintf("avg %s · down %d times", answerTime(avg), times)
	}
	c := m.chart(r, in)
	down := !site.Up()
	if !m.live() {
		first, last := m.thenSteps(in)
		down = slices.Max(errs[first:last+1]) > 0
	}
	if down {
		c.Figure, c.Unit, c.Level = "", "down", design.Bad
	}
	if times > 0 {
		// Where it was down there's no time to draw, only that it was.
		c.Errors = errs
	}
	m.ofSpan(in, daySpans, b)
	b.chart(c)
	return []health.Fix{spanFix(in, daySpans)}
}
