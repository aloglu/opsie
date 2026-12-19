package design

import (
	"fmt"
	"testing"
)

// least is a design that only says how wide a tile has to be.
type least struct {
	Design
	w int
}

func (l least) TileWidth(int, []Tile) int { return l.w }

// However many tiles there are and however wide the screen, every row has
// as many as the next and goes from edge to edge, and none is too narrow
// to read. With two to spare, it's never one to a row where two fit.
func TestTileRows(t *testing.T) {
	for n := 1; n <= 40; n++ {
		for w := 30; w <= 300; w += 7 {
			d := least{w: 28}
			list := make([]Tile, n)
			for spare := TileSpares(d, w, list, 2); spare > 0; spare-- {
				list = append(list, Tile{Sum: true})
			}
			for i := range list {
				list[i].ID = fmt.Sprint(i)
			}
			at := fmt.Sprintf("%d tiles at %d", n, w)
			rows := TileRows(d, w, list)
			fit := max(w/28, 1)
			cols := len(rows[0])
			if cols > fit || cols < min(fit, 2, n) {
				t.Errorf("%s: %d beside each other, of at most %d", at, cols, fit)
			}
			next := 0
			for r, row := range rows {
				if len(row) != cols {
					t.Errorf("%s: row %d has %d, and the first %d", at, r, len(row), cols)
				}
				end := 0
				for i, tile := range row {
					if tile.ID != fmt.Sprint(next) {
						t.Fatalf("%s: %s is where %d goes", at, tile.ID, next)
					}
					next++
					x, width := TileSpan(w, len(row), i)
					if x != end || width < w/cols || width > w/cols+1 {
						t.Errorf("%s: %s is %d wide at %d", at, tile.ID, width, x)
					}
					end = x + width
				}
				if end != w {
					t.Errorf("%s: row %d ends at %d", at, r, end)
				}
			}
			if next != len(list) {
				t.Errorf("%s: %d of them are drawn", at, next)
			}
		}
	}
	// None is added where the number does already.
	for _, c := range []struct{ n, w, want int }{{12, 120, 0}, {13, 200, 1}, {13, 90, 2}, {13, 60, 1}, {13, 40, 0}, {3, 300, 0}, {6, 120, 0}} {
		if got := TileSpares(least{w: 28}, c.w, make([]Tile, c.n), 2); got != c.want {
			t.Errorf("%d tiles at %d take %d more, not %d", c.n, c.w, got, c.want)
		}
	}
}

// Sections fill every row: as many columns as fit, and the last section
// takes what the others leave of the last one.
func TestSections(t *testing.T) {
	for n := 1; n <= 8; n++ {
		for fit := 0; fit <= 10; fit++ {
			cols, rest := Sections(n, fit, true)
			if cols < 1 || cols > max(fit, 1) || rest < 1 || rest > cols || (n+rest)%cols != 0 {
				t.Errorf("%d where %d fit: %d columns, %d for the last", n, fit, cols, rest)
			}
			if cols < min(fit, n+1) {
				t.Errorf("%d where %d fit: only %d columns", n, fit, cols)
			}
			if cols, rest = Sections(n, fit, false); n%cols != 0 || rest != 0 {
				t.Errorf("%d where %d fit, alone: %d columns, %d left", n, fit, cols, rest)
			}
		}
	}
}
