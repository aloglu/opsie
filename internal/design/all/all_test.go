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
				has(t, at, ansi.Strip(out.Text), []string{"What it wrote", "line 70 of 80", "Today"}, w)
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

// The name of a section is over its tables, and the selected row has an
// arrow on both sides of what ← and → change, with nothing in it moved.
func TestEveryDesignDrawsSettings(t *testing.T) {
	row := design.Line{ID: "a", Name: "Logins", Text: "new", Side: "default", Turns: true, Less: true, More: true}
	amount := &design.Amount{Kind: design.Disk, Value: "85%", Part: .85}
	for _, d := range Designs {
		for _, w := range widths {
			draw := func(selected string, less, more bool) []string {
				a, b := row, design.Line{ID: "b", Name: "Disk", Main: amount, Wide: true, Turns: true, Less: less, More: more}
				a.Less, a.More = less, more
				s := &design.Screen{Selected: selected, Sheet: &design.Sheet{Moment: design.Moment{Live: true}, Tables: []design.Table{
					{Section: &design.Section{Name: "Alerts", Say: "by ntfy"}, Rows: []design.Line{a}},
					{Section: &design.Section{Name: "Checks"}, Title: "When", Rows: []design.Line{b}},
				}}}
				text := design.Draw(d, w, 30, s, design.View{}).Text
				fits(t, d.Name(), text, w, 30)
				return strings.Split(ansi.Strip(text), "\n")
			}
			at := fmt.Sprintf("%s at %d", d.Name(), w)
			plain := draw("", true, true)
			last := -1
			for _, want := range []string{"Alerts", "Logins", "Checks", "When", "Disk"} {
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
