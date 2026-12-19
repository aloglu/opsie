package design

import (
	"fmt"
	"slices"
	"testing"
)

func circle(n int) (out []RGB) {
	for i := range n {
		out = append(out, LCH([]float64{.43, .71, .54}[i%3], .12, float64(i)*360/float64(n)))
	}
	return out
}

// Every name has a color of its own, the same one whatever order they come
// in, and with a screenful of them they're easily told apart.
func TestDistinctColors(t *testing.T) {
	from := circle(108)
	for _, n := range []int{1, 2, 13, 30, 100} {
		var names []string
		for i := range n {
			names = append(names, fmt.Sprintf("app-%d", i*i))
		}
		got := Distinct(names, from)
		slices.Reverse(names)
		again := Distinct(names, from)
		for i, a := range names {
			if got[a] != again[a] {
				t.Errorf("%s of %d is %v and then %v", a, n, got[a], again[a])
			}
			for _, b := range names[:i] {
				if d := Apart(got[a], got[b]); d == 0 || n <= 13 && d < .05 {
					t.Errorf("%s and %s of %d are only %.3f apart", a, b, n, d)
				}
			}
		}
	}
	// More names than colors is no reason to fail.
	if got := Distinct([]string{"a", "b", "c"}, from[:2]); len(got) != 3 {
		t.Errorf("got %v", got)
	}
}

func TestContrast(t *testing.T) {
	black, white := Hex("#000000"), Hex("#ffffff")
	if c := Contrast(black, white); c < 20.9 || c > 21.1 {
		t.Errorf("black on white is %.2f", c)
	}
	if InkOn(Hex("#f6e7c8"), white, black) != black || InkOn(Hex("#1c3f94"), white, black) != white {
		t.Error("the wrong ink")
	}
	if a := Apart(black, white); a < .99 || a > 1.01 {
		t.Errorf("black and white are %.2f apart", a)
	}
}
