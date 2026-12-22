package design

import (
	"math/rand"
	"slices"
	"testing"
	"time"
)

// Whatever the width: a tap on a column of a chart has the needle on that
// column, or on another one of the same step where it has more than one, and
// goes to the value it shows. Each step's needle is on a column that shows it.
func TestTapsNeedleAndColumnsAgree(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for _, steps := range []int{60, 144, 160, 288, 336} {
		values := make([]float64, steps)
		for i := range values {
			values[i] = .1 + .9*r.Float64()
		}
		for _, live := range []bool{false, true} {
			c := &Chart{Values: values, Live: live, Now: .05}
			for w := 2; w <= 400; w++ {
				cols, taps := c.Columns(w), c.taps(w)
				if len(cols) != w || len(taps) != w {
					t.Fatalf("%d steps in %d: %d columns, %d taps", steps, w, len(cols), len(taps))
				}
				n := w
				if live {
					if n--; cols[n] != .05 || taps[n] != 1 {
						t.Fatalf("%d steps in %d: the last column is %v, and a tap goes to %v", steps, w, cols[n], taps[n])
					}
				}
				for i := range n {
					k := int(taps[i] * float64(steps))
					if got := c.Col(taps[i], w); got != i && (n < steps || taps[got] != taps[i]) {
						t.Fatalf("%d steps in %d, live %v: after a tap on column %d the needle is on %d", steps, w, live, i, got)
					}
					if values[k] != cols[i] {
						t.Fatalf("%d steps in %d, live %v: column %d is %v, and a tap goes to %v", steps, w, live, i, cols[i], values[k])
					}
					if i > 0 && taps[i] < taps[i-1] {
						t.Fatalf("%d steps in %d: column %d is before the one before it", steps, w, i)
					}
				}
				for k, v := range values {
					if got := cols[c.Col(Middle(k, steps), w)]; got < v || n >= steps && got != v {
						t.Fatalf("%d steps in %d, live %v: step %d is %v, and its column %v", steps, w, live, k, v, got)
					}
				}
			}
		}
	}
}

// A tap goes to the trouble in a column, if there is any, and in a column where
// all is alike to its middle.
func TestTapsFindTrouble(t *testing.T) {
	c := &Chart{Values: slices.Repeat([]float64{.5}, 50)}
	step := func(i, w int) int { return int(c.taps(w)[i] * 50) }
	if got := step(1, 10); got != 7 {
		t.Errorf("a tap on an even column goes to step %d", got)
	}
	c.Errors = make([]float64, 50)
	c.Errors[5], c.Values[9] = 1, .9
	if got := step(1, 10); got != 5 {
		t.Errorf("a tap on one with trouble goes to step %d", got)
	}
	if got := c.Trouble(10); got[1] != 1 || got[0] != 0 || got[2] != 0 {
		t.Errorf("the trouble is in %v", got)
	}
	// Before there's anything recorded a tap goes along the stretch.
	live := &Chart{Rolling: true, Values: []float64{.1, .2}}
	if got := live.taps(5); !slices.Equal(got, []float64{.125, .375, .625, .875, 1}) {
		t.Errorf("taps on a live chart go to %v", got)
	}
}

// When a chart moves over for a new step, what was there stays as it was, a
// place further on, and so does the needle. Nothing changes its height.
func TestRecordedChartsMoveOver(t *testing.T) {
	var g Glide
	now := time.Unix(1000, 0)
	chart := func(first int64, at float64, v ...float64) *Screen {
		return &Screen{Sheet: &Sheet{Charts: []Chart{{Values: v, First: first}}, Moment: Moment{At: at}}}
	}
	g.Aim(chart(7, Middle(2, 4), .1, .5, .9, .3), now, time.Second)
	s := chart(9, Middle(0, 4), .9, .3, .7, .2)
	g.Aim(s, now, time.Second)
	if g.Moving(now) || !slices.Equal(s.Sheet.Charts[0].Values, []float64{.9, .3, .7, .2}) {
		t.Errorf("it's on its way from %v", s.Sheet.Charts[0].Values)
	}
	if got := s.Sheet.Moment.At; got < .124 || got > .126 {
		t.Errorf("the needle is at %v", got)
	}
	// One that changed as well goes there from what it was itself.
	s = chart(10, Middle(0, 4), .3, .1, .2, .6)
	g.Aim(s, now, time.Second)
	if got := s.Sheet.Charts[0].Values; !g.Moving(now) || !slices.Equal(got, []float64{.3, .7, .2, .6}) {
		t.Errorf("it starts at %v", got)
	}
	// A chart of quite another time is there at once.
	g.Move(now.Add(time.Second))
	s = chart(400, Middle(0, 4), .8, .8, .8, .8)
	if g.Aim(s, now.Add(time.Second), time.Second); !slices.Equal(s.Sheet.Charts[0].Values, []float64{.8, .8, .8, .8}) {
		t.Errorf("another time starts at %v", s.Sheet.Charts[0].Values)
	}
}
