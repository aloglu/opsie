package blocks

import (
	"testing"

	"github.com/aloglu/opsie/internal/design"
)

// Whatever color an app gets, what's written on it reads: on its own, on the
// darker part of its tile, and what's quiet too.
func TestTilesRead(t *testing.T) {
	if len(own) < 60 {
		t.Errorf("only %d colors to choose from", len(own))
	}
	for _, c := range own {
		label, ink, quiet := shades(c)
		for name, pair := range map[string][2]design.RGB{"text": {ink, c}, "the figure": {ink, label}, "quiet text": {quiet, c}} {
			if got := design.Contrast(pair[0], pair[1]); got < 4.5 {
				t.Errorf("%s on %v has a contrast of %.1f", name, c, got)
			}
		}
	}
}

// How wide a tile has to be follows from the names, but not from what's
// read, and one long name doesn't decide for all.
func TestTileWidth(t *testing.T) {
	list := make([]design.Tile, 10)
	for i := range list {
		list[i] = design.Tile{Name: "app", State: "up 9h", Figure: "0.1"}
	}
	short := Design{}.TileWidth(120, list)
	list[3].Figure, list[3].State, list[3].Facts = "100", "up 19h 47m", []design.Fact{{Value: "↓ 1023K/s"}}
	list[4].Name = "an-app-with-a-very-long-name-indeed"
	if got := (Design{}).TileWidth(120, list); got != short {
		t.Errorf("%d became %d", short, got)
	}
	for i := range list {
		list[i].Name = "a-name-that-takes-some-room"
	}
	if got := (Design{}).TileWidth(120, list); got <= short || got > short*3/2 {
		t.Errorf("long names make it %d, from %d", got, short)
	}
	for state, want := range map[string]string{"up 19h 47m": "up 19h", "1 of 2 up": "1 of 2", "new version": "new version", "down": "down"} {
		if got := shorter(state); got != want {
			t.Errorf("%q became %q", state, got)
		}
	}
}
