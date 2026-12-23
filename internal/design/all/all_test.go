package all

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
)

// No design is named in these tests: they hold for whichever there are.

const module = "github.com/aloglu/opsie/"

func itemIDs(o *design.Overview) (ids, names []string) {
	for _, n := range o.Needs {
		ids, names = append(ids, n.ID), append(names, n.Name, n.Say)
	}
	for _, r := range o.Behind {
		for _, s := range r.Rows {
			ids, names = append(ids, s.ID), append(names, s.Name, s.Value)
		}
	}
	for _, e := range o.Events {
		ids, names = append(ids, e.ID), append(names, e.When, e.Say)
	}
	for _, r := range o.Also {
		ids, names = append(ids, r.ID), append(names, r.Name, r.Say)
	}
	return ids, names
}

var widths = []int{30, 45, 75, 76, 80, 103, 104, 130, 220}

func fits(t *testing.T, name, frame string, w, h int) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	if len(lines) != h {
		t.Fatalf("%s: %d rows, not %d", name, len(lines), h)
	}
	for i, l := range lines {
		if got := ansi.StringWidth(l); got != w {
			t.Fatalf("%s: row %d is %d wide, not %d: %q", name, i, got, w, ansi.Strip(l))
		}
	}
}

func TestEveryDesignDrawsEverything(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := sample()
			ids, names := itemIDs(s.Overview)
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			// Tall enough for all of it at once.
			out := design.Draw(d, w, 150, s, design.View{})
			fits(t, at, out.Text, w, 150)
			var drawn []string
			pages, travels := map[string]bool{}, 0
			for _, g := range out.Targets {
				switch g.Do {
				case design.Open:
					drawn = append(drawn, g.ID)
				case design.Go:
					pages[g.ID] = true
				case design.Travel:
					travels++
				}
			}
			if !slices.Equal(drawn, ids) {
				t.Errorf("%s: items are\n%v, not\n%v", at, drawn, ids)
			}
			// A chart that leads to a page says which key does, or on a phone
			// that it leads on.
			for _, c := range s.Overview.Charts {
				key := c.Name + " " + c.Key
				if design.IsPhone(w) {
					key = "›"
				}
				if c.Key != "" && !spaced(ansi.Strip(out.Text), key) {
					t.Errorf("%s: %q isn't there", at, key)
				}
			}
			if travels == 0 {
				t.Errorf("%s: a tap on the charts goes nowhere", at)
			}
			text := ansi.Strip(out.Text)
			for _, c := range s.Overview.Charts {
				names = append(names, c.Name)
			}
			names = append(names, s.Overview.Moment.When)
			for _, n := range names {
				// A narrow screen may cut the end of what's said.
				if r := []rune(n); design.IsPhone(w) && len(r) > 6 {
					n = string(r[:6])
				}
				if !strings.Contains(text, n) {
					t.Errorf("%s: %q isn't there", at, n)
				}
			}
			// Every page is in the nav, or in a phone's menu.
			s.Menu, s.MenuPage = true, "Storage"
			if design.IsPhone(w) {
				menu := design.Draw(d, w, 40, s, design.View{})
				fits(t, at+" menu", menu.Text, w, 40)
				for _, g := range menu.Targets {
					if g.Do == design.Go {
						pages[g.ID] = true
					}
				}
			}
			for _, p := range s.Pages {
				if !pages[p.ID] {
					t.Errorf("%s: no way to the page %s", at, p.ID)
				}
			}
		}
	}
}

// A message is right above the keys, or a phone's pages, and covers nothing
// of them.
func TestMessagesAreAboveTheKeys(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := sample()
			rows := func() []string {
				return strings.Split(ansi.Strip(design.Draw(d, w, 40, s, design.View{}).Text), "\n")
			}
			was := rows()
			s.Flash = design.Note{Text: "Saved"}
			got := rows()
			at := slices.IndexFunc(got, func(l string) bool { return strings.TrimSpace(l) == "Saved" })
			keys := 1
			if design.IsPhone(w) {
				keys = 3
			}
			if at != len(got)-keys-1 || !slices.Equal(got[at+1:], was[at+1:]) {
				t.Errorf("%s at %d: the message is in row %d, over %q", d.Name(), w, at, got[len(got)-keys:])
			}
		}
	}
}

// Every size fits, the selected item is in sight, and no tap is off the
// screen; with everything there, and with nothing yet.
func TestEveryDesignFitsEverySize(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			for _, h := range []int{10, 24, 31, 32, 50} {
				at := fmt.Sprintf("%s at %dx%d", d.Name(), w, h)
				s := sample()
				ids, _ := itemIDs(s.Overview)
				s.Flash = design.Note{Text: strings.Repeat("a long message ", 20), Level: design.Warn}
				s.Bar = &design.Bar{Title: strings.Repeat("a long action ", 20), Say: strings.Repeat("a long step ", 20), Stage: design.Going, Part: .4, Clock: "1:00:41", Wait: "2 waiting", Key: "p"}
				scroll := 0
				for _, id := range ids {
					s.Selected = id
					out := design.Draw(d, w, h, s, design.View{Scroll: scroll, Follow: true})
					scroll = out.Scroll
					fits(t, at, out.Text, w, h)
					seen := false
					for _, g := range out.Targets {
						seen = seen || g.Do == design.Open && g.ID == id
						if g.X < 0 || g.Y < 0 || g.X+g.W > w || g.Y+g.H > h {
							t.Errorf("%s: a tap is off the screen: %+v", at, g)
						}
					}
					if !seen {
						t.Errorf("%s: %s is selected but not in sight", at, id)
					}
				}
				empty := &design.Screen{Pages: s.Pages, Overview: &design.Overview{Title: "Looking around…", Moment: design.Moment{Live: true, Fixed: true}}}
				fits(t, at+" empty", design.Draw(d, w, h, empty, design.View{Scroll: 99}).Text, w, h)
			}
		}
	}
}

// What a page of tables says, and the IDs of its items in order.
func sheetSays(s *design.Sheet) (ids, says []string) {
	for _, n := range s.Needs {
		ids, says = append(ids, n.ID), append(says, n.Name, n.Say)
	}
	for _, t := range s.Tables {
		says = append(says, t.Title, t.Empty)
		for _, r := range t.Rows {
			ids, says = append(ids, r.ID), append(says, r.Name)
			if r.Main != nil {
				says = append(says, r.Main.Value)
			}
			if r.Also != nil {
				says = append(says, r.Also.Value)
			}
			for _, l := range r.Limits {
				says = append(says, l.Name, l.Value, l.Till)
			}
		}
	}
	return ids, says
}

func has(t *testing.T, at, text string, says []string, w int) {
	t.Helper()
	for _, n := range says {
		if k := design.Width(n); k > 6 && (design.IsPhone(w) || k > 16) {
			n = ansi.Truncate(n, 6, "")
		}
		if !strings.Contains(text, n) {
			t.Errorf("%s: %q isn't there", at, n)
		}
	}
}

func TestEveryDesignDrawsTables(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			for _, make := range []func() *design.Screen{sheet, limits} {
				s := make()
				s.Detail = nil
				at := fmt.Sprintf("%s, %s at %d", d.Name(), s.Sheet.Tables[0].Title, w)
				ids, says := sheetSays(s.Sheet)
				for _, c := range s.Sheet.Charts {
					says = append(says, c.Name)
					for _, p := range c.Parts {
						says = append(says, p.Value)
					}
				}
				out := design.Draw(d, w, 150, s, design.View{})
				fits(t, at, out.Text, w, 150)
				var drawn []string
				for _, g := range out.Targets {
					if g.Do == design.Open {
						drawn = append(drawn, g.ID)
					}
				}
				if !slices.Equal(drawn, ids) {
					t.Errorf("%s: items are\n%v, not\n%v", at, drawn, ids)
				}
				text := ansi.Strip(out.Text)
				has(t, at, text, append(says, s.Sheet.Note.Text), w)
				if !design.IsPhone(w) && len(s.Sheet.Charts) > 0 {
					has(t, at, text, []string{"update", "down", "chat", "Part of"}, w)
				}
			}
		}
	}
}

// Details say the same wherever they are, and every button is there.
// Tiles are all there, in their order, beside each other as many as the
// arrows think there are, with all they say.
func TestEveryDesignDrawsTiles(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := tiles()
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			out := design.Draw(d, w, 150, s, design.View{})
			fits(t, at, out.Text, w, 150)
			var got []design.Target
			for _, g := range out.Targets {
				if g.Do == design.Open {
					got = append(got, g)
				}
			}
			starts := map[int]bool{}
			at0 := 0
			rows := design.TileRows(d, w, s.Sheet.Tiles)
			for _, row := range rows {
				if len(row) != len(rows[0]) {
					t.Errorf("%s: rows of %d and of %d", at, len(rows[0]), len(row))
				}
				starts[at0] = true
				at0 += len(row)
				if last := got[min(at0, len(got))-1]; last.X+last.W != w {
					t.Errorf("%s: the row up to %s doesn't reach the end", at, last.ID)
				}
			}
			for i, tile := range s.Sheet.Tiles {
				if i >= len(got) || got[i].ID != tile.ID {
					t.Fatalf("%s: tile %d isn't %s", at, i, tile.ID)
				}
				if !starts[i] && (got[i].Y != got[i-1].Y || got[i].X != got[i-1].X+got[i-1].W) || starts[i] && (got[i].X != 0 || i > 0 && got[i].Y <= got[i-1].Y) {
					t.Errorf("%s: %s isn't where the arrows think it is", at, tile.ID)
				}
			}
			has(t, at, ansi.Strip(out.Text), []string{"photos", "chat", "12M", "↓ 1.2K/s", "down", "Services"}, w)
		}
	}
}

func TestEveryDesignDrawsDetails(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := sheet()
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			out := design.Draw(d, w, 90, s, design.View{})
			fits(t, at, out.Text, w, 90)
			var keys, links []string
			for _, g := range out.Targets {
				switch g.Do {
				case design.PressButton:
					keys = append(keys, g.ID)
				case design.FollowLink:
					links = append(links, g.ID)
				}
			}
			if want := []string{"l", "r", "s", "m", design.CloseKey}; !slices.Equal(keys, want) {
				t.Errorf("%s: the choices are %v, not %v", at, keys, want)
			}
			if links = slices.Compact(links); !slices.Equal(links, []string{"site:photos", "in:a", "in:b", "ctr:a", "ctr:b"}) {
				t.Errorf("%s: the links are %v", at, links)
			}
			has(t, at, ansi.Strip(out.Text), []string{"Killed 3", "CPU", "Memory", "2.4.1", "photos.example.org", "~/apps/photos", "Containers", "photos-db", "up 9d", "It last wrote", "server listening", "×14", "Raise limit", "Close"}, w)
			if out.Most != 0 {
				t.Errorf("%s: it all fits, but %d rows are out of sight", at, out.Most)
			}
		}
	}
}

// What's behind a link can be reached with the keys: the one that's lit is
// scrolled to, and stands out.
func TestEveryDesignShowsTheLitLink(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := sheet()
			s.Detail.Text = append(s.Detail.Text, strings.Repeat("a long story ", 200))
			plain := design.Draw(d, w, 30, s, design.View{})
			for _, l := range s.Detail.Links {
				s.Detail.Lit = l.ID
				out := design.Draw(d, w, 30, s, design.View{Seek: true})
				if !slices.ContainsFunc(out.Targets, func(g design.Target) bool { return g.Do == design.FollowLink && g.ID == l.ID }) {
					t.Errorf("%s at %d: %s is lit but not in sight", d.Name(), w, l.ID)
				}
				if out.Inside == plain.Inside {
					t.Errorf("%s at %d: it didn't scroll to %s", d.Name(), w, l.ID)
				}
			}
		}
	}
}

// An action's screen has all its choices, and what doesn't fit of what it says
// can be scrolled to.
func TestEveryDesignAsks(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			for _, h := range []int{16, 24, 50} {
				s := asked(sheet())
				for i := range 40 {
					s.Act.About = append(s.Act.About, fmt.Sprintf("line %d", i))
				}
				at := fmt.Sprintf("%s at %dx%d", d.Name(), w, h)
				out := design.Draw(d, w, h, s, design.View{})
				if got, want := chosen(out), []string{"esc", "u", "w"}; !slices.Equal(got, want) {
					t.Errorf("%s: the choices are %v, not %v", at, got, want)
				}
				if out.ActMost == 0 {
					t.Errorf("%s: it can't all fit, but there's nothing to scroll", at)
				}
				out = design.Draw(d, w, h, s, design.View{Act: 999})
				fits(t, at, out.Text, w, h)
				if !strings.Contains(ansi.Strip(out.Text), "line 39") {
					t.Errorf("%s: the end of it can't be reached", at)
				}
			}
		}
	}
}

// chosen are the keys of the choices there are to tap, top to bottom. What's
// around them is the first one's too.
func chosen(out design.Drawing) (keys []string) {
	for i, g := range out.Targets {
		if g.Do == design.Choose && !(i == 0 && g.X == 0 && g.Y == 0) {
			keys = append(keys, g.ID)
		}
	}
	return keys
}

// Whatever stage an action is in, everything about it is there where there's
// room for it, and its choices always are.
func TestEveryDesignDrawsActions(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			for _, h := range []int{10, 24, 34, 60} {
				for name, make := range map[string]func() *design.Screen{"ask": func() *design.Screen { return asked(sheet()) }, "going": going, "worked": worked, "failed": failed, "typed": typed} {
					s := make()
					at := fmt.Sprintf("%s, %s at %dx%d", d.Name(), name, w, h)
					out := design.Draw(d, w, h, s, design.View{End: true})
					fits(t, at, out.Text, w, h)
					var want []string
					for _, c := range s.Act.Choices {
						want = append(want, c.Key)
					}
					if got := chosen(out); !slices.Equal(got, want) {
						t.Errorf("%s: the choices are %v, not %v", at, got, want)
					}
					if h < 60 || w < 45 {
						continue
					}
					says := []string{s.Act.Title}
					for _, x := range s.Act.Steps {
						says = append(says, x.Name, x.Took)
					}
					for _, l := range s.Act.Output {
						says = append(says, l.Say)
					}
					for _, l := range s.Act.Next {
						says = append(says, l.Name)
					}
					for _, c := range s.Act.Choices {
						says = append(says, c.Label)
					}
					has(t, at, ansi.Strip(out.Text), says, w)
				}
			}
		}
	}
}

// From the question to its end nothing of an action jumps: its title and its
// steps stay where they are.
func TestActionsStay(t *testing.T) {
	alone := func() *design.Screen { // the others have nothing waiting for them
		s := going()
		s.Act.Next = nil
		return s
	}
	for _, d := range Designs {
		for _, w := range []int{45, 80, 130} {
			for _, h := range []int{24, 40, 60, 90} {
				var was []int
				for _, make := range []func() *design.Screen{func() *design.Screen { return asked(sheet()) }, alone, worked} {
					rows := strings.Split(ansi.Strip(design.Draw(d, w, h, make(), design.View{End: true}).Text), "\n")
					var at []int
					for _, say := range []string{"photos", "Back up", "Download"} {
						at = append(at, slices.IndexFunc(rows, func(l string) bool { return strings.Contains(l, say) }))
					}
					// A phone says what each step does only in the question.
					if design.IsPhone(w) {
						at = at[:2]
					}
					if was != nil && !slices.Equal(at, was) {
						t.Errorf("%s at %dx%d: the title and the steps went from rows %v to %v", d.Name(), w, h, was, at)
					}
					was = at
				}
			}
		}
	}
}

// What an action prints is in sight at its end while it runs, and can be
// scrolled back.
func TestOutputFollows(t *testing.T) {
	for _, d := range Designs {
		for _, size := range [][2]int{{45, 44}, {80, 30}, {130, 50}} {
			s := going()
			s.Act.Output = nil
			for i := range 100 {
				s.Act.Output = append(s.Act.Output, design.LogLine{Say: fmt.Sprintf("line %d.", i)})
			}
			at := fmt.Sprintf("%s at %dx%d", d.Name(), size[0], size[1])
			out := design.Draw(d, size[0], size[1], s, design.View{End: true})
			if text := ansi.Strip(out.Text); !strings.Contains(text, "line 99.") || out.Act != out.ActMost || out.ActMost == 0 {
				t.Errorf("%s: it's at %d of %d, and not at the end", at, out.Act, out.ActMost)
			}
			if text := ansi.Strip(design.Draw(d, size[0], size[1], s, design.View{}).Text); !strings.Contains(text, "line 0.") {
				t.Errorf("%s: its start can't be reached", at)
			}
		}
	}
}

// The bar is right over the keys, or a phone's pages, on every page. It opens
// the action, and says what it is whole.
func TestEveryDesignDrawsTheBar(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths[1:] {
			for _, h := range []int{24, 44} {
				for name, act := range map[string]*design.Screen{"going": going(), "worked": worked(), "failed": failed()} {
					for _, page := range []*design.Screen{sample(), tiles(), logs()} {
						s := barred(page, act, "updating")
						at := fmt.Sprintf("%s, %s at %dx%d", d.Name(), name, w, h)
						out := design.Draw(d, w, h, s, design.View{Follow: true})
						fits(t, at, out.Text, w, h)
						i := slices.IndexFunc(out.Targets, func(g design.Target) bool { return g.Do == design.OpenAct })
						if i < 0 {
							t.Fatalf("%s: nothing opens it", at)
						}
						keys, tall := 1, 3
						if design.IsPhone(w) {
							keys = 3
						}
						if h < 32 {
							tall = 1
						}
						if g := out.Targets[i]; g.X != 0 || g.W != w || g.H != tall || g.Y+g.H != h-keys {
							t.Errorf("%s: it's at %+v", at, g)
						}
						row := strings.Split(ansi.Strip(out.Text), "\n")[out.Targets[i].Y+tall/2]
						if !strings.Contains(row, s.Bar.Title) || !strings.Contains(row, s.Bar.Clock) {
							t.Errorf("%s: it says %q", at, row)
						}
						if w >= 100 && !strings.Contains(row, s.Bar.Wait) {
							t.Errorf("%s: it doesn't say what waits: %q", at, row)
						}
					}
				}
			}
		}
	}
}

// What's being done to an app is on its tile.
func TestTilesSayWhatIsDone(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := barred(tiles(), going(), "updating")
			s.Bar = nil
			text := ansi.Strip(design.Draw(d, w, 80, s, design.View{}).Text)
			if !strings.Contains(text, "updating") {
				t.Errorf("%s at %d: it doesn't say so", d.Name(), w)
			}
			if w >= 45 && !strings.Contains(text, "3 of 4") {
				t.Errorf("%s at %d: it doesn't say how far", d.Name(), w)
			}
		}
	}
}

func TestEveryDesignDrawsTheLog(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			s := logs()
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			out := design.Draw(d, w, 150, s, design.View{Follow: true})
			fits(t, at, out.Text, w, 150)
			var lines, want, chips []string
			for _, g := range out.Targets {
				switch g.Do {
				case design.ReadLine:
					lines = append(lines, g.ID)
				case design.Narrow:
					chips = append(chips, g.ID)
				}
			}
			for i := range s.Log.Lines {
				if !s.Log.Lines[i].Mark {
					want = append(want, strconv.Itoa(i))
				}
			}
			if !slices.Equal(lines, want) {
				t.Errorf("%s: the lines are %v", at, lines)
			}
			// The keys of the page are in the last row, but a phone has them as
			// chips.
			if design.IsPhone(w) && w >= 45 && !slices.Equal(chips, []string{"all", "err", "own"}) {
				t.Errorf("%s: the chips are %v", at, chips)
			}
			if !design.IsPhone(w) {
				has(t, at, ansi.Strip(out.Text), []string{"Log", "line 70 of 80", "Today"}, w)
			}
			// The selected line is whole, over as many rows as it takes.
			text := strings.Join(strings.Fields(ansi.Strip(out.Text)), " ")
			if n := strings.Count(text, "and so on"); design.IsPhone(w) && n < 9 {
				t.Errorf("%s: the selected line isn't whole: %d of 9", at, n)
			}
		}
	}
}

// Every screen fits every size, with no tap off it and the selected thing in
// sight; and while there's a question, there's nothing else to press.
func TestEveryScreenFitsEverySize(t *testing.T) {
	for _, d := range Designs {
		for _, w := range widths {
			for _, h := range []int{10, 16, 24, 31, 32, 50} {
				for _, sc := range screens {
					s := sc.make()
					at := fmt.Sprintf("%s, %s at %dx%d", d.Name(), sc.name, w, h)
					out := design.Draw(d, w, h, s, design.View{Follow: true})
					fits(t, at, out.Text, w, h)
					line := false
					for _, g := range out.Targets {
						if g.X < 0 || g.Y < 0 || g.X+g.W > w || g.Y+g.H > h {
							t.Errorf("%s: a tap is off the screen: %+v", at, g)
						}
						switch g.Do {
						case design.Choose, design.Stay, design.Press, design.Dismiss:
						case design.ReadLine:
							line = line || g.ID == strconv.Itoa(s.Log.Selected)
						default:
							if s.Act != nil && s.Act.Stage == design.Asking {
								t.Errorf("%s: %+v can be pressed behind a question", at, g)
							}
						}
					}
					if s.Act != nil && len(chosen(out)) != len(s.Act.Choices) {
						t.Errorf("%s: the choices are %v", at, chosen(out))
					}
					if s.Log != nil && !line {
						t.Errorf("%s: the selected line isn't in sight", at)
					}
				}
			}
		}
	}
}

// Text reads on everything it's written on.
func TestPalettesRead(t *testing.T) {
	light := func(c design.RGB) float64 {
		out := 0.0
		for i, k := range []float64{.2126, .7152, .0722} {
			v := float64(c[i]) / 255
			if v <= .03928 {
				v /= 12.92
			} else {
				v = math.Pow((v+.055)/1.055, 2.4)
			}
			out += k * v
		}
		return out
	}
	contrast := func(a, b design.RGB) float64 {
		x, y := light(a), light(b)
		return (max(x, y) + .05) / (min(x, y) + .05)
	}
	for _, d := range Designs {
		p := d.Palette()
		reads := func(name string, ink, back design.RGB, least float64) {
			if c := contrast(ink, back); c < least {
				t.Errorf("%s: %s has a contrast of %.1f, under %.1f", d.Name(), name, c, least)
			}
		}
		for at, back := range map[string]design.RGB{"the page": p.Ground, "a popup": p.Panel, "a popup's buttons": p.Foot} {
			reads("text on "+at, p.Ink, back, 7)
			reads("idle text on "+at, p.Idle, back, 4.5)
			reads("quiet text on "+at, p.Soft, back, 4.5)
			reads("faint text on "+at, p.Faint, back, 3)
			reads("a link on "+at, p.Link, back, 4.5)
			reads("what's fine on "+at, p.Good, back, 4.5)
			reads("a warning on "+at, p.WarnText, back, 4.5)
			reads("a problem on "+at, p.BadText, back, 4.5)
			for k, c := range p.Kinds {
				reads(fmt.Sprintf("kind %d on %s", k, at), c, back, 4.5)
			}
		}
		reads("what's selected", p.OnPick, p.Pick, 7)
		reads("text on a warning", p.OnLevel, p.Warn, 4.5)
		reads("text on a problem", p.OnLevel, p.Bad, 4.5)
	}
}

func TestDesignNames(t *testing.T) {
	seen := map[string]bool{"": true}
	for _, d := range Designs {
		if seen[d.Name()] {
			t.Errorf("two designs are called %q", d.Name())
		}
		seen[d.Name()] = true
	}
}

func root(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// folders are the designs' folders.
func folders(t *testing.T) []string {
	t.Helper()
	list, err := os.ReadDir("..")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range list {
		if e.IsDir() && e.Name() != "all" {
			out = append(out, e.Name())
		}
	}
	return out
}

// Each design is its folder and its lines in all.go, and nothing else.
func TestDesignsKeepToThemselves(t *testing.T) {
	names := Names()
	slices.Sort(names)
	if dirs := folders(t); !slices.Equal(names, dirs) {
		t.Fatalf("the designs are %v but the folders are %v", names, dirs)
	}
	dir := root(t)
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && path != dir && strings.HasPrefix(e.Name(), ".") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if e.IsDir() || !strings.HasSuffix(rel, ".go") || rel == "internal/design/all/all.go" {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		own := ""
		if rest, ok := strings.CutPrefix(rel, "internal/design/"); ok {
			if name, _, inside := strings.Cut(rest, "/"); inside && name != "all" {
				own = name
			}
		}
		for _, im := range f.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			p, ours := strings.CutPrefix(p, module)
			if own != "" && ours && p != "internal/design" && !strings.HasPrefix(p, "internal/design/"+own) {
				t.Errorf("%s imports %s: a design only knows internal/design", rel, p)
			}
			for _, n := range names {
				if n != own && (p == "internal/design/"+n || strings.HasPrefix(p, "internal/design/"+n+"/")) {
					t.Errorf("%s imports the design %s: only all.go may", rel, n)
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
				if s, _ := strconv.Unquote(l.Value); s != own && slices.Contains(names, s) {
					t.Errorf("%s names the design %q: only its own folder may", rel, s)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// opsie, with its tests, compiles without each design: what README.md says
// to delete is all there is to delete.
func TestEachDesignCanBeRemoved(t *testing.T) {
	if testing.Short() {
		t.Skip("builds opsie")
	}
	dir := root(t)
	for _, name := range folders(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			gone := map[string]string{}
			files, err := filepath.Glob(filepath.Join(dir, "internal/design", name, "*.go"))
			if err != nil || len(files) == 0 {
				t.Fatal("no files", err)
			}
			for _, f := range files {
				gone[f] = ""
			}
			list := filepath.Join(dir, "internal/design/all/all.go")
			text, err := os.ReadFile(list)
			if err != nil {
				t.Fatal(err)
			}
			var kept []string
			cut := 0
			for _, l := range strings.Split(string(text), "\n") {
				if strings.Contains(l, "/design/"+name+`"`) || strings.HasPrefix(strings.TrimSpace(l), name+".") {
					cut++
					continue
				}
				kept = append(kept, l)
			}
			if cut != 2 {
				t.Fatalf("all.go has %d lines about %s, not 2", cut, name)
			}
			without := filepath.Join(tmp, "all.go")
			if err := os.WriteFile(without, []byte(strings.Join(kept, "\n")), 0o600); err != nil {
				t.Fatal(err)
			}
			gone[list] = without
			data, _ := json.Marshal(map[string]any{"Replace": gone})
			overlay := filepath.Join(tmp, "overlay.json")
			if err := os.WriteFile(overlay, data, 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("go", "vet", "-overlay", overlay, "./cmd/opsie", "./internal/tui", "./internal/design/all", "./internal/design")
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("opsie doesn't build without %s: %v\n%s", name, err, out)
			}
		})
	}
}

// The selected row has an arrow on both sides of what ← and → change, with
// nothing in it moved.
func TestEveryDesignDrawsSettings(t *testing.T) {
	row := design.Line{ID: "a", Name: "Logins", Text: "new", Side: "default", Turns: true, Less: true, More: true}
	amount := &design.Amount{Kind: design.Disk, Value: "85%", Part: .85}
	for _, d := range Designs {
		for _, w := range widths {
			draw := func(selected string, less, more bool) []string {
				a, b := row, design.Line{ID: "b", Name: "Disk", Main: amount, Wide: true, Turns: true, Less: less, More: more}
				a.Less, a.More = less, more
				s := &design.Screen{Selected: selected, Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Tables: []design.Table{
					{Title: "Alerts", Rows: []design.Line{a}},
					{Title: "When", Rows: []design.Line{b}},
				}}}
				text := design.Draw(d, w, 30, s, design.View{}).Text
				fits(t, d.Name(), text, w, 30)
				return strings.Split(ansi.Strip(text), "\n")
			}
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			plain := draw("", true, true)
			last := -1
			for _, want := range []string{"Alerts", "Logins", "When", "Disk"} {
				i := slices.IndexFunc(plain, func(l string) bool { return strings.Contains(l, want) })
				if i <= last {
					t.Errorf("%s: %s is in row %d, after %d", at, want, i, last)
				}
				last = i
			}
			if text := strings.Join(plain, "\n"); strings.ContainsAny(text, "<>") {
				t.Errorf("%s: arrows on what isn't selected", at)
			}
			for _, id := range []string{"a", "b"} {
				for _, ways := range [][2]bool{{true, true}, {false, true}, {true, false}, {false, false}} {
					lit := strings.Join(draw(id, ways[0], ways[1]), "\n")
					if !strings.Contains(lit, "<") || !strings.Contains(lit, ">") {
						t.Errorf("%s: %s with %v lacks an arrow", at, id, ways)
					}
					if strings.NewReplacer("<", " ", ">", " ").Replace(lit) != strings.Join(plain, "\n") {
						t.Errorf("%s: the arrows on %s moved something", at, id)
					}
				}
			}
		}
	}
}

// Sections are all there, in their order, in rows that are all full, and each
// has its name and its rows whole. How things are in one is said once: among
// its rows, or with its name.
func TestEveryDesignDrawsSections(t *testing.T) {
	for _, d := range Designs {
		for _, w := range append([]int{220}, widths...) {
			s := sections()
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			rows := design.SectionRows(d, w, s.Sheet.Sections)
			for _, r := range rows {
				if len(r) != len(rows[0]) {
					t.Errorf("%s: a row of %d sections and one of %d", at, len(rows[0]), len(r))
				}
			}
			if cols := len(rows[0]); design.IsPhone(w) && cols != 1 || w >= 80 && cols < 2 || w >= 220 && cols < 4 {
				t.Errorf("%s: %d sections beside each other", at, cols)
			}
			for _, sel := range []string{"", "sec:Alerts"} {
				s.Selected = sel
				out := design.Draw(d, w, 150, s, design.View{})
				fits(t, at, out.Text, w, 150)
				var ids []string
				lines, beds := glyphs(out.Text), map[[2]design.RGB]string{}
				for _, g := range out.Targets {
					if g.Do != design.Open || !strings.HasPrefix(g.ID, "sec:") {
						continue
					}
					ids = append(ids, g.ID)
					sec := s.Sheet.Sections[len(ids)-1]
					var tile []string
					for _, l := range lines[g.Y : g.Y+g.H] {
						var row strings.Builder
						for _, c := range l[g.X : g.X+g.W] {
							row.WriteRune(c.r)
						}
						tile = append(tile, row.String())
					}
					text := strings.Join(tile, "\n")
					if !strings.Contains(text, sec.Name) {
						t.Errorf("%s: %s has no name:\n%s", at, sec.Name, text)
					}
					if sec.Say != "" && w >= 45 && sec.Name != "Updates" && strings.Count(text, sec.Say) != 1 {
						t.Errorf("%s: %s says %q %d times:\n%s", at, sec.Name, sec.Say, strings.Count(text, sec.Say), text)
					}
					for _, r := range sec.Rows {
						if said := strings.Contains(text, r.Name); w >= 45 && (!said && !r.Said || !strings.Contains(text, r.Text)) {
							t.Errorf("%s: %s lacks %s, %s:\n%s", at, sec.Name, r.Name, r.Text, text)
						}
					}
					// Its color is its own, on the name or behind it.
					name := lines[g.Y+slices.IndexFunc(tile, func(l string) bool { return strings.Contains(l, sec.Name) })][g.X+2]
					if other := beds[[2]design.RGB{name.ink, name.bed}]; other != "" {
						t.Errorf("%s: %s looks like %s", at, sec.Name, other)
					}
					beds[[2]design.RGB{name.ink, name.bed}] = sec.Name
				}
				var want []string
				for _, sec := range s.Sheet.Sections {
					want = append(want, sec.ID)
				}
				if !slices.Equal(ids, want) {
					t.Errorf("%s: the items are %v", at, ids)
				}
			}
		}
	}
}

// A section that's open has its color in its head, which can be read whatever
// that is, and its rows have a note each where there's room. What's lit there
// can be changed with a tap on its arrows, and no row takes a second line.
func TestEveryDesignOpensSections(t *testing.T) {
	for _, d := range Designs {
		for _, w := range []int{34, 46, 80, 100, 130} {
			heads := map[design.RGB]string{}
			for i := range sections().Sheet.Sections {
				s := section()
				s.Detail.Section = &s.Sheet.Sections[i]
				name := s.Sheet.Sections[i].Name
				at := fmt.Sprintf("%s at %d, %s", d.Name(), w, name)
				out := design.Draw(d, w, 50, s, design.View{})
				fits(t, at, out.Text, w, 50)
				rows, text := glyphs(out.Text), ansi.Strip(out.Text)
				y := slices.IndexFunc(strings.Split(text, "\n"), func(l string) bool { return strings.Contains(l, "3 of 9") })
				left := 0 // where it starts
				switch {
				case w >= 100:
					left = (w - min(100, w-12)) / 2
				case !design.IsPhone(w):
					left = 2
				}
				if least, where, _ := legible(rows, left, w-left, y-1, y+1); least < 4.5 {
					t.Errorf("%s: its head has a contrast of %.1f for %s", at, least, where)
				}
				head := rows[y][left].bed
				if other := heads[head]; other != "" {
					t.Errorf("%s: its head is that of %s", at, other)
				}
				heads[head] = name

				noted := w >= 100
				if design.IsPhone(w) {
					text = strings.ReplaceAll(text, "checked 9h ago", "") // if there's room
				}
				for note, want := range map[string]bool{"warnings and problems": noted, "only problems get through": noted, "a JSON POST": false, "checked 9h ago": w >= 80} {
					if strings.Contains(text, note) != want {
						t.Errorf("%s: %q is there: %v\n%s", at, note, !want, text)
					}
				}
				if noted && !strings.Contains(text, "https://example.com/a-hook/of/my-own") {
					t.Errorf("%s: a long value has no room\n%s", at, text)
				}
				does := map[design.Do]int{}
				for _, g := range out.Targets {
					if g.Do == design.FollowLink || g.Do == design.Less || g.Do == design.More {
						does[g.Do]++
						if g.H != 1 {
							t.Errorf("%s: %+v takes more than a row", at, g)
						}
					}
				}
				if does[design.FollowLink] != 6 || does[design.Less] != 1 || does[design.More] != 1 {
					t.Errorf("%s: the taps are %v", at, does)
				}
			}
		}
	}
}

// spaced reports whether text has s, with any room between its words.
func spaced(text, s string) bool {
	words := strings.Fields(s)
	for i := range words {
		words[i] = regexp.QuoteMeta(words[i])
	}
	return regexp.MustCompile(strings.Join(words, ` +`)).MatchString(text)
}

// glyph is a character on the screen, as it's drawn.
type glyph struct {
	r        rune
	ink, bed design.RGB
}

var sgr = regexp.MustCompile("\x1b\\[([0-9;]*)m|([^\x1b])")

// glyphs reads a drawn screen back, a row at a time.
func glyphs(text string) [][]glyph {
	var out [][]glyph
	for _, line := range strings.Split(text, "\n") {
		var row []glyph
		var ink, bed design.RGB
		for _, m := range sgr.FindAllStringSubmatch(line, -1) {
			if m[2] != "" {
				r, _ := utf8.DecodeRuneInString(m[2])
				row = append(row, glyph{r, ink, bed})
				if ansi.StringWidth(m[2]) > 1 {
					row = append(row, glyph{' ', ink, bed})
				}
				continue
			}
			var n []int
			for _, s := range strings.Split(m[1], ";") {
				v, _ := strconv.Atoi(s)
				n = append(n, v)
			}
			for i := 0; i+4 < len(n); i++ {
				if (n[i] == 38 || n[i] == 48) && n[i+1] == 2 {
					c := design.RGB{uint8(n[i+2]), uint8(n[i+3]), uint8(n[i+4])}
					if n[i] == 38 {
						ink = c
					} else {
						bed = c
					}
					i += 4
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// legible is how well the letters and digits of rows top to end can be read,
// from column from to column to: the least contrast there is, where that is,
// and how many there are.
func legible(rows [][]glyph, from, to, top, end int) (least float64, where string, seen int) {
	least = 21
	for y, row := range rows[top:end] {
		for _, g := range row[from:to] {
			if !unicode.IsLetter(g.r) && !unicode.IsDigit(g.r) {
				continue
			}
			seen++
			if c := design.Contrast(g.ink, g.bed); c < least {
				least, where = c, fmt.Sprintf("%q in row %d", g.r, y+top)
			}
		}
	}
	return least, where, seen
}

// Everything an action says can be read on what it's drawn on, wherever its
// fill ends and whatever a gradient does under it.
func TestActionsCanBeRead(t *testing.T) {
	for _, d := range Designs {
		for name, make := range map[string]func() *design.Screen{"ask": func() *design.Screen { return asked(sheet()) }, "going": going, "worked": worked, "failed": failed, "typed": typed} {
			for _, part := range []float64{.03, .5, .97} {
				for _, w := range []int{46, 120} {
					s := make()
					s.Act.Part = part
					text := design.Draw(d, w, 44, s, design.View{End: true}).Text
					from, to := 0, w
					if !design.IsPhone(w) {
						from, to = 12, w-12 // the page round it is dimmed
					}
					top, end := 0, 0
					for y, l := range strings.Split(ansi.Strip(text), "\n") {
						if top == 0 && strings.Contains(l, s.Act.Title) {
							top = y
						}
						if strings.Contains(l, s.Act.Choices[len(s.Act.Choices)-1].Label) {
							end = y + 1
						}
					}
					if least, where, seen := legible(glyphs(text), from, to, top, end); seen < 20 || least < 4.5 {
						t.Errorf("%s, %s at %d, %.0f%% done: %d characters, and a contrast of %.1f for %s", d.Name(), name, w, 100*part, seen, least, where)
					}
				}
			}
		}
	}
}

// What's open says where it is in its list and how that is at every size,
// with a long name too: green for what's fine or on, and red for what's off.
// All of it can be read.
func TestEveryDesignSaysWhereItIs(t *testing.T) {
	hues := map[design.Tone]func(hue float64) bool{
		design.On:  func(hue float64) bool { return hue > 80 && hue < 175 },
		design.Off: func(hue float64) bool { return hue < 25 || hue > 340 },
	}
	for _, d := range Designs {
		for _, size := range [][2]int{{30, 40}, {40, 14}, {46, 44}, {76, 32}, {80, 24}, {104, 28}, {120, 40}, {180, 50}} {
			for _, brief := range []bool{true, false} {
				for _, name := range []string{"photos", "systemd-networkd-wait-online"} {
					for _, tone := range []design.Tone{design.Usual, design.On, design.Off, design.Own} {
						s := card()
						s.Detail.Brief, s.Detail.Title, s.Detail.State, s.Detail.Place = brief, name, "running · up 2d 1h · healthy", "11 of 50"
						s.Detail.Level, s.Detail.Tone = design.Calm, tone
						at := fmt.Sprintf("%s at %v, card %v, %s, tone %d", d.Name(), size, brief, name, tone)
						out := design.Draw(d, size[0], size[1], s, design.View{})
						fits(t, at, out.Text, size[0], size[1])
						jumps := map[string]design.Target{}
						for _, g := range out.Targets {
							if g.Do == design.Jump {
								jumps[g.ID] = g
							}
						}
						rows := glyphs(out.Text)
						back, next := jumps["back"], jumps["next"]
						if back.W < 3 || next.W < 3 || back.Y != next.Y {
							t.Fatalf("%s: the ways to the others are %+v", at, jumps)
						}
						var line strings.Builder
						for _, g := range rows[back.Y][:next.X+next.W] {
							line.WriteRune(g.r)
						}
						said := line.String()
						if !strings.HasSuffix(strings.TrimSpace(said), "‹  11 of 50  ›") {
							t.Errorf("%s: it's %q", at, said)
						}
						// There's no room for how it is beside a long name in a
						// head of one row.
						i := strings.Index(said, "running")
						if i < 0 {
							if size[1] > 28 || name == "photos" {
								t.Errorf("%s: how it is isn't in %q", at, said)
							}
							continue
						}
						from := len([]rune(said[:i]))
						hue, has := colored(rows[back.Y][from].ink, .2)
						if is := hues[tone]; is != nil && !(has && is(hue)) || tone == design.Usual && has {
							t.Errorf("%s: the word for how it is has the color %v", at, rows[back.Y][from].ink)
						}
						if least, where, _ := legible(rows, from, next.X+next.W, back.Y, back.Y+1); least < 4.5 {
							t.Errorf("%s: a contrast of %.1f for %s", at, least, where)
						}
					}
				}
			}
		}
	}
}

// A card has its readings, what it says and all that can be done, in the
// order it's given, at every size. What's lit is, and all of it can be read,
// whichever that is.
func TestEveryDesignDrawsCards(t *testing.T) {
	for _, d := range Designs {
		pick := d.Palette().Pick
		for _, size := range [][2]int{{30, 40}, {46, 44}, {76, 32}, {80, 24}, {104, 28}, {120, 40}, {180, 50}} {
			w, h := size[0], size[1]
			for name, make := range map[string]func() *design.Screen{"card": card, "warned": warned} {
				list := make().Detail.Choices
				for lit := range len(list) + 1 {
					s := make()
					s.Detail.Picked = lit
					at := fmt.Sprintf("%s, %s at %v with choice %d lit", d.Name(), name, size, lit)
					out := design.Draw(d, w, h, s, design.View{Seek: true})
					fits(t, at, out.Text, w, h)
					rows := glyphs(out.Text)
					box := design.Target{W: w, H: h}
					var keys []string
					for _, g := range out.Targets {
						switch g.Do {
						case design.Stay:
							box = g
						case design.FollowLink:
							t.Errorf("%s: %s is a link", at, g.ID)
						case design.PressButton:
							keys = append(keys, g.ID)
							on := rows[g.Y+g.H/2][g.X+g.W/2].bed == pick
							if g.ID != design.CloseKey && on != (g.ID == s.Detail.Choices[min(lit, len(list)-1)].Key && lit < len(list)) {
								t.Errorf("%s: that %s is lit is %v", at, g.ID, on)
							}
						}
					}
					var want []string
					for _, c := range list {
						want = append(want, c.Key)
					}
					if want = append(want, design.CloseKey); out.Most == 0 && !slices.Equal(keys, want) {
						t.Errorf("%s: the choices are %v, not %v", at, keys, want)
					}
					if out.Most > 0 && !design.IsPhone(w) {
						t.Errorf("%s: %d rows of it are out of sight", at, out.Most)
					}
					if least, where, seen := legible(rows, box.X, box.X+box.W, box.Y, box.Y+box.H); seen < 60 || least < 4.5 {
						t.Errorf("%s: %d characters, and a contrast of %.1f for %s", at, seen, least, where)
					}
					if out.Most > 0 {
						continue
					}
					text := ansi.Strip(out.Text)
					says := []string{s.Detail.Title}
					for _, c := range s.Detail.Charts {
						says = append(says, c.Name)
					}
					for _, a := range s.Detail.About {
						says = append(says, strings.Fields(a)...)
					}
					for _, c := range list {
						says = append(says, c.Label, c.Tag)
						if !design.IsPhone(w) {
							says = append(says, c.Say)
						}
					}
					has(t, at, text, says, w)
				}
			}
		}

		// Where there's no room for big figures, the readings are said.
		out := design.Draw(d, 100, 15, card(), design.View{})
		has(t, d.Name()+" at 100x15", ansi.Strip(out.Text), []string{"CPU", "1.9%", "Memory", "96M", "Network", "1.2K/s", "Details", "Raise limit to 1G"}, 100)
	}
}

// colored is the hue of text that has a color of its own, which is at least
// part of it: neutrals are only a little tinted, and what's dark is on a
// surface.
func colored(c design.RGB, part float64) (hue float64, ok bool) {
	r, g, b := float64(c[0]), float64(c[1]), float64(c[2])
	most, least := max(r, g, b), min(r, g, b)
	if most < 80 || (most-least)/most < part {
		return 0, false
	}
	switch most {
	case r:
		hue = math.Mod((g-b)/(most-least)+6, 6)
	case g:
		hue = (b-r)/(most-least) + 2
	default:
		hue = (r-g)/(most-least) + 4
	}
	return hue * 60, true
}

// toned is a page whose rows say in color how things are.
func toned() *design.Screen {
	disk := func(l design.Level) *design.Amount {
		return &design.Amount{Kind: design.Disk, Value: "91%", Part: .91, Off: l == design.Bad}
	}
	return &design.Screen{Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Tables: []design.Table{
		{Title: "Alerts", Rows: []design.Line{
			{ID: "on", Name: "Site checks", Text: "on", Side: "default", Tone: design.On},
			{ID: "off", Name: "Animations", Text: "off", Tone: design.Off},
			{ID: "own", Name: "Interval", Text: "3 days", Tone: design.Own},
			{ID: "unset", Name: "Webhook", Text: "not set", Tone: design.Unset},
			{ID: "new", Name: "opsie", Text: "v2 is out", New: true},
			{ID: "fine", Name: "Packages", Text: "all the newest", Fine: true},
			{ID: "warned", Name: "Clock", Text: "off by 4s", Level: design.Warn, Tag: design.Note{Text: "sync", Level: design.Warn}},
			{ID: "broken", Name: "Timer", Text: "failed", Level: design.Bad, Tag: design.Note{Text: "restart", Level: design.Bad}}}},
		{Title: "Disks", Rows: []design.Line{
			{ID: "over", Name: "Data", Main: disk(design.Warn), Wide: true, Level: design.Warn},
			{ID: "gone", Name: "Backup", Main: disk(design.Bad), Wide: true, Level: design.Bad}}},
		{Title: "Apps", Rows: []design.Line{
			{ID: "ticked", Name: "photos", Text: "3h ago", Box: design.Ticked},
			{ID: "empty", Name: "wiki", Text: "no backup yet", Box: design.Empty}}},
	}}}
}

// What's selected keeps its colors: a word that's green, amber or red on the
// page still is once its row is lit, and all of it can be read there.
func TestColorsStayOnWhatIsSelected(t *testing.T) {
	for _, d := range Designs {
		for _, w := range []int{46, 80, 130} {
			for name, make := range map[string]func() *design.Screen{"overview": sample, "sheet": sheet, "limits": limits, "settings": toned, "sections": sections} {
				s := make()
				s.Detail, s.Selected = nil, ""
				plain := design.Draw(d, w, 150, s, design.View{})
				before, seen := glyphs(plain.Text), 0
				for _, g := range plain.Targets {
					if g.Do != design.Open || g.ID == "" {
						continue
					}
					at := fmt.Sprintf("%s, %s at %d, %s lit", d.Name(), name, w, g.ID)
					s.Selected = g.ID
					lit := glyphs(design.Draw(d, w, 150, s, design.View{}).Text)
					for y := g.Y; y < g.Y+g.H; y++ {
						for x := g.X; x < g.X+g.W; x++ {
							was, is := before[y][x], lit[y][x]
							if !unicode.IsLetter(is.r) && !unicode.IsDigit(is.r) {
								continue
							}
							if c := design.Contrast(is.ink, is.bed); c < 4.5 {
								t.Errorf("%s: a contrast of %.1f for %q in row %d", at, c, is.r, y)
							}
							if was.r != is.r {
								continue
							}
							hue, had := colored(was.ink, .3)
							if !had {
								continue
							}
							seen++
							now, has := colored(is.ink, .2)
							if turned := math.Abs(math.Mod(now-hue+540, 360) - 180); !has || turned > 40 {
								t.Errorf("%s: %q in row %d was %v and is %v", at, is.r, y, was.ink, is.ink)
							}
						}
					}
				}
				if name == "settings" && seen < 20 {
					t.Errorf("%s, %s at %d: only %d characters have a color", d.Name(), name, w, seen)
				}
			}
		}
	}
}

// A phone's choices are blocks with their text in the middle, on a card and on
// an action's screen, also where they're so low that a block starts and ends
// within a row. The way out of a card is apart from what's over it.
func TestPhoneChoicesAreInTheMiddle(t *testing.T) {
	for _, d := range Designs {
		halves := 0
		for _, w := range []int{34, 46, 55, 70} {
			for h := 24; h <= 60; h += 3 {
				for name, make := range map[string]func() *design.Screen{"card": card, "act": func() *design.Screen { return asked(sheet()) }} {
					s := make()
					list, do := []design.Choice(nil), design.PressButton
					if s.Act != nil {
						list, do = s.Act.Choices, design.Choose
						s.Act.Picked = -1
					} else {
						list = s.Detail.Choices
						s.Detail.Picked = -1
					}
					out := design.Draw(d, w, h, s, design.View{})
					rows := glyphs(out.Text)
					// The color of each half row, in a column within the blocks
					// that has no text.
					const x = 2
					half := func(i int) design.RGB {
						if g := rows[i/2][x]; g.r == '▀' && i%2 == 0 {
							return g.ink
						}
						return rows[i/2][x].bed
					}
					for _, c := range list {
						i := slices.IndexFunc(out.Targets, func(g design.Target) bool { return g.Do == do && g.ID == c.Key && g.H < 8 }) // and not what's round a question
						if i < 0 || out.Most > 0 {
							continue // out of sight, or cut
						}
						at := fmt.Sprintf("%s, %s at %dx%d, %s", d.Name(), name, w, h, c.Label)
						first, last := -1, -1
						for y := out.Targets[i].Y; y < out.Targets[i].Y+out.Targets[i].H; y++ {
							if slices.ContainsFunc(rows[y], func(g glyph) bool { return g.r != ' ' && g.r != '▀' }) {
								if last = y; first < 0 {
									first = y
								}
							}
						}
						if first < 0 {
							t.Errorf("%s: it says nothing", at)
							continue
						}
						back, over, under := half(2*first), 0, 0
						for i := 2*first - 1; i >= 0 && half(i) == back; i-- {
							over++
						}
						for i := 2*last + 2; i < 2*h && half(i) == back; i++ {
							under++
						}
						if over != under {
							t.Errorf("%s: %d half rows are over it and %d under it", at, over, under)
						}
						if over == 1 {
							halves++
						}
						if rows[first][0].bed == back || rows[first][w-1].bed == back {
							t.Errorf("%s: it goes on to the edge", at)
						}
					}
					if name != "card" {
						continue
					}
					i := slices.IndexFunc(out.Targets, func(g design.Target) bool { return g.Do == do && g.ID == design.CloseKey })
					y := out.Targets[i].Y - 1
					more := strings.Contains(strings.Split(ansi.Strip(out.Text), "\n")[y], "more ↓")
					for x, g := range rows[y] {
						if g.r != ' ' && !more || g.bed != rows[y][0].bed || g.bed == rows[y+1][w/2].bed {
							t.Errorf("%s at %dx%d: nothing sets the way out apart, in column %d", d.Name(), w, h, x)
							break
						}
					}
				}
			}
		}
		if halves == 0 {
			t.Errorf("%s: no choice is 2 rows tall", d.Name())
		}
	}
}

// Where not all of a card or its details fits on a phone, the row over the way
// out says so, with how many choices are out of sight. A tap there goes on, and
// at the end it's gone.
func TestPhoneSaysThereIsMore(t *testing.T) {
	said := regexp.MustCompile(`(?:(\d+) )?more ↓`)
	for _, d := range Designs {
		for _, w := range []int{34, 46, 55, 70} {
			for h := 16; h <= 70; h += 3 {
				for name, make := range map[string]func() *design.Screen{"card": card, "details": sheet} {
					s := make()
					if name == "details" {
						s.Detail.Choices = nil
					}
					v, was := design.View{}, len(s.Detail.Choices)+1
					for turn := 0; ; turn++ {
						at := fmt.Sprintf("%s, %s at %dx%d, turn %d", d.Name(), name, w, h, turn)
						if turn > 40 {
							t.Fatalf("%s: it never ends", at)
						}
						out := design.Draw(d, w, h, s, v)
						text := ansi.Strip(out.Text)
						hidden := 0
						for _, c := range s.Detail.Choices {
							if !strings.Contains(text, "   "+c.Label) {
								hidden++
							}
						}
						i := slices.IndexFunc(out.Targets, func(g design.Target) bool { return g.Do == design.ScrollTo })
						m := said.FindStringSubmatch(text)
						if (i >= 0) != (m != nil) {
							t.Fatalf("%s: it says %q, and a tap goes on: %v", at, m, i >= 0)
						}
						if m == nil {
							if name == "details" && out.Inside != out.Most {
								t.Errorf("%s: it doesn't say that there's more", at)
							}
							if last := s.Detail.Choices; name == "card" && !strings.Contains(text, "   "+last[len(last)-1].Label) {
								t.Errorf("%s: it doesn't say that there's more to choose", at)
							}
							break
						}
						n, _ := strconv.Atoi(m[1])
						if name == "details" && m[1] != "" || name == "card" && (n < 1 || n > was || turn == 0 && n < hidden) {
							t.Errorf("%s: it says %q with %d out of sight", at, m[0], hidden)
						}
						was = n
						to, _ := strconv.Atoi(out.Targets[i].ID)
						if to <= v.Inside || to > out.Most {
							t.Fatalf("%s: a tap goes from %d to %d of %d", at, v.Inside, to, out.Most)
						}
						v.Inside = to
					}
				}
			}
		}
	}
}

// On a phone the charts of details are as wide as those of a page.
func TestPhoneChartsAreAsWideInDetails(t *testing.T) {
	width := func(d design.Design, w int, s *design.Screen) (x, wide int) {
		for _, g := range design.Draw(d, w, 60, s, design.View{}).Targets {
			if g.Do == design.Travel {
				x = max(x, g.X+g.W)
				wide = max(wide, g.W)
			}
		}
		return x, wide
	}
	for _, d := range Designs {
		for _, w := range []int{46, 55, 70} {
			page := sheet()
			page.Detail = nil
			x, wide := width(d, w, page)
			if dx, dw := width(d, w, sheet()); wide == 0 || dx != x || dw != wide {
				t.Errorf("%s at %d: a page's are %d wide and end at %d, those in details %d and %d", d.Name(), w, wide, x, dw, dx)
			}
		}
	}
}

// An option of a setting has the color of how it would be, in its name and at
// its edge, lit or not: on is green and off is red.
func TestOptionsHaveTheirColor(t *testing.T) {
	for _, d := range Designs {
		pal := d.Palette()
		for _, w := range []int{46, 100} {
			for lit := range 2 {
				s := card()
				s.Detail.Choices = []design.Choice{{Key: "o", Label: "on", Say: "each time", Tone: design.On}, {Key: "f", Label: "off", Say: "never", Tag: "now", Tone: design.Off}}
				s.Detail.Picked = lit
				out := design.Draw(d, w, 40, s, design.View{})
				rows := glyphs(out.Text)
				for i, c := range s.Detail.Choices {
					at := fmt.Sprintf("%s at %d, %s with %d lit", d.Name(), w, c.Label, lit)
					n := slices.IndexFunc(out.Targets, func(g design.Target) bool { return g.Do == design.PressButton && g.ID == c.Key })
					if n < 0 {
						t.Fatalf("%s: it isn't there", at)
					}
					g := out.Targets[n]
					edge, _ := pal.Edge(c.Tone)
					want, _ := colored(edge, .2)
					found := false
					side := g.X
					if design.IsPhone(w) {
						side++ // a phone's are blocks with a column free at both sides
					}
					for y := g.Y; y < g.Y+g.H; y++ {
						if rows[y][side].bed != edge {
							t.Errorf("%s: its edge is %v", at, rows[y][side].bed)
						}
						for x := side + 1; x < g.X+g.W; x++ {
							if rows[y][x].r != rune(c.Label[0]) || rows[y][x+1].r != rune(c.Label[1]) || found {
								continue
							}
							found = true
							hue, has := colored(rows[y][x].ink, .2)
							if turned := math.Abs(math.Mod(hue-want+540, 360) - 180); !has || turned > 40 {
								t.Errorf("%s: its name is %v", at, rows[y][x].ink)
							}
							if on := rows[y][x].bed == pal.Pick; on != (i == lit) {
								t.Errorf("%s: it's on %v", at, rows[y][x].bed)
							}
						}
					}
					if !found {
						t.Errorf("%s: no name", at)
					}
				}
			}
		}
	}
}

// How a setting is shows in the color of its value: on is green, off is red
// and a value of your own has its own. Nothing else in the row does, and the
// name stays the same. The box of what can be chosen is there, ticked or not.
func TestEveryDesignShowsHowSettingsAre(t *testing.T) {
	values := map[string]struct {
		text string
		tone design.Tone
	}{"on": {"on", design.On}, "off": {"off", design.Off}, "own": {"3 days", design.Own}}
	for _, d := range Designs {
		pal := d.Palette()
		for _, w := range []int{46, 80, 130} {
			out := design.Draw(d, w, 60, toned(), design.View{})
			rows := glyphs(out.Text)
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			seen := 0
			for _, g := range out.Targets {
				if g.Do != design.Open {
					continue
				}
				var text strings.Builder
				for _, c := range rows[g.Y][:w] {
					text.WriteRune(c.r)
				}
				switch box := strings.Contains(text.String(), "[✓] photos"); g.ID {
				case "ticked":
					if !box {
						t.Errorf("%s: a ticked row is %q", at, text.String())
					}
				case "empty":
					if !strings.Contains(text.String(), "[ ] wiki") {
						t.Errorf("%s: one that isn't is %q", at, text.String())
					}
				}
				want, ok := values[g.ID]
				if !ok {
					continue
				}
				seen++
				color := pal.Value(want.tone, pal.Idle)
				from := len([]rune(text.String()[:strings.LastIndex(text.String(), " "+want.text+" ")])) + 1
				for x, c := range rows[g.Y][:w] {
					if value := x >= from && x < from+len(want.text); value && c.r != ' ' && c.ink != color {
						t.Errorf("%s: %q has the color %v in %q", at, want.text, c.ink, text.String())
					} else if !value && (c.bed == color || c.r != ' ' && c.ink == color) {
						t.Errorf("%s: column %d of %q is colored too", at, x, text.String())
					}
				}
			}
			if seen != len(values) {
				t.Errorf("%s: %d of the settings are there", at, seen)
			}
		}
	}
}
