package design

// Where things stand along a chart. Its columns, the needle, the times under
// it, the marks over it and a tap all go by what's here, so they agree: the
// needle is on the column that was tapped, and that has the value the figure
// says.
//
// A chart's values are steps of its time. Where there are more columns than
// steps, a column has the step its middle is in; where there are fewer, a step
// is in the column its own middle is in, and the column has the highest of
// its steps. Both say the same of a step's middle, which is what every part of
// the time given here is, from 0 to 1.

// timed is how many of w columns are of the chart's time: the last one of a
// chart that goes up to now is the reading now.
func (c *Chart) timed(w int) int {
	if (c.Live || c.Rolling) && w > 1 {
		return w - 1
	}
	return w
}

// Col is the column of a chart w wide that a part of its time is in.
func (c *Chart) Col(at float64, w int) int {
	n := c.timed(w)
	return min(max(int(at*float64(n)+1e-9), 0), max(n-1, 0))
}

// Middle is a step of n as a part of the time.
func Middle(step, n int) float64 { return (float64(step) + .5) / float64(max(n, 1)) }

// stepOf is the step column i of n is of, and colOf the column step k is in:
// the first for when there are at least as many columns as steps, and the
// second for when there are fewer.
func stepOf(i, n, steps int) int { return (2*i + 1) * steps / (2 * n) }
func colOf(k, n, steps int) int  { return (2*k + 1) * n / (2 * steps) }

// Columns brings values to n columns, each the highest of its stretch, so
// a short spike isn't lost on a narrow screen.
func Columns(values []float64, n int) []float64 {
	return ColumnsInto(nil, values, n)
}

// ColumnsInto is Columns writing into dst when it has capacity >= n, avoiding
// per-frame slice allocations on hot chart paths.
func ColumnsInto(dst, values []float64, n int) []float64 {
	if n <= 0 {
		return nil
	}
	var out []float64
	if cap(dst) >= n {
		out = dst[:n]
		clear(out)
	} else {
		out = make([]float64, n)
	}
	steps := len(values)
	switch {
	case steps == 0:
	case n >= steps:
		for i := range out {
			out[i] = max(values[stepOf(i, n, steps)], 0)
		}
	default:
		for k, v := range values {
			i := colOf(k, n, steps)
			out[i] = max(out[i], v)
		}
	}
	return out
}

// Columns brings the chart to n columns, each the highest of its stretch.
// The last one of a live chart is the reading now, which goes up and down
// with the figure. The day is in the ones before it, whole.
func (c *Chart) Columns(n int) []float64 {
	return c.ColumnsInto(nil, n)
}

// ColumnsInto is Columns reusing dst when it has capacity >= n.
func (c *Chart) ColumnsInto(dst []float64, n int) []float64 {
	if n <= 0 {
		return nil
	}
	if c.Rolling {
		var out []float64
		if cap(dst) >= n {
			out = dst[:n]
			clear(out)
		} else {
			out = make([]float64, n)
		}
		k := min(len(out), len(c.Values))
		copy(out[len(out)-k:], c.Values[len(c.Values)-k:])
		return out
	}
	timed := c.timed(n)
	out := ColumnsInto(dst, c.Values, timed)
	if timed < n {
		out = append(out, c.Now)
	}
	return out
}

// Trouble is Columns of the part that's trouble.
func (c *Chart) Trouble(n int) []float64 {
	if n <= 0 || len(c.Errors) == 0 {
		return nil
	}
	timed := c.timed(n)
	out := ColumnsInto(nil, c.Errors, timed)
	if timed < n {
		out = append(out, c.Errors[len(c.Errors)-1])
	}
	return out
}

// taps are the parts of the time a tap on each of w columns goes to. In a
// column with more than one step that's the highest, as that's what it shows,
// or the one with trouble; of steps alike it's the one in the middle. The
// column of the reading now is 1, which is now.
func (c *Chart) taps(w int) []float64 {
	if w < 1 {
		return nil
	}
	out := make([]float64, w)
	n, steps := c.timed(w), len(c.Values)
	if n < w {
		out[n] = 1
	}
	if c.Rolling || steps == 0 {
		for i := range n {
			out[i] = Middle(i, n)
		}
		return out
	}
	if n >= steps {
		for i := range n {
			out[i] = Middle(stepOf(i, n, steps), steps)
		}
		return out
	}
	bad := func(k int) float64 {
		if k < len(c.Errors) {
			return c.Errors[k]
		}
		return 0
	}
	for i, k := 0, 0; i < n; i++ {
		from := k
		for k < steps && colOf(k, n, steps) == i {
			k++
		}
		best, middle := from, 2*from+(k-from-1)
		off := func(j int) int { return max(2*j-middle, middle-2*j) }
		for j := from + 1; j < k; j++ {
			a, b := bad(j), bad(best)
			v, u := c.Values[j], c.Values[best]
			if a > b || a == b && (v > u || v == u && off(j) < off(best)) {
				best = j
			}
		}
		out[i] = Middle(best, steps)
	}
	return out
}

// Timeline marks a chart's rectangle: a tap on a column goes to its time, and
// dragging along it moves through time. A live chart has one too: there it's
// along the stretch the page moves through.
func (p *Pen) Timeline(x, y, w, h int, c *Chart) {
	if w < 1 {
		return
	}
	if cap(p.targets)-len(p.targets) < w {
		grown := make([]Target, len(p.targets), max(len(p.targets)+w, cap(p.targets)*2))
		copy(grown, p.targets)
		p.targets = grown
	}
	for i, at := range c.taps(w) {
		p.targets = append(p.targets, Target{X: x + i, Y: y, W: 1, H: h, Do: Travel, At: at})
	}
}
