package tui

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design/all"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	tea "github.com/aloglu/opsie/internal/term"
)

// anyMsg is something that could come in at any time: a key, the mouse, another
// size, or what was read about the server, which may have lost anything. What
// it changes is a copy, as what's read is new each time.
func anyMsg(r *rand.Rand, m, full *Model) tea.Msg {
	x, y := r.Intn(m.width+2)-1, r.Intn(m.height+2)-1
	buttons := []tea.MouseButton{tea.MouseLeft, tea.MouseLeft, tea.MouseLeft, tea.MouseRight, tea.MouseNone}
	switch n := r.Intn(100); {
	case n < 30:
		keys := []rune{tea.KeyUp, tea.KeyDown, tea.KeyDown, tea.KeyLeft, tea.KeyRight, tea.KeyRight, tea.KeyEnter, tea.KeyEnter, tea.KeyEnter, tea.KeyEscape,
			tea.KeyTab, tea.KeyPgUp, tea.KeyPgDown, tea.KeyHome, tea.KeyEnd, tea.KeyBackspace, tea.KeyDelete}
		k := tea.KeyPressMsg{Code: keys[r.Intn(len(keys))]}
		if r.Intn(8) == 0 {
			k.Mod = tea.ModShift
		}
		return k
	case n < 52:
		c := rune(' ' + r.Intn('~'-' '+1))
		return tea.KeyPressMsg{Code: c, Text: string(c)}
	case n < 54:
		return tea.KeyPressMsg{Code: rune('a' + r.Intn(26)), Mod: tea.ModCtrl}
	case n < 55:
		return tea.PasteMsg{Content: []string{"", "one\ntwo", "https://example.com/a/very/long/address?of=something", "写真\x1b[31m", "04:30"}[r.Intn(5)]}
	case n < 67:
		if len(m.targets) > 0 && r.Intn(3) > 0 {
			// Mostly on what does something there.
			t := m.targets[r.Intn(len(m.targets))]
			return tea.MouseClickMsg{X: t.X + r.Intn(max(t.W, 1)), Y: t.Y + r.Intn(max(t.H, 1)), Button: tea.MouseLeft}
		}
		return tea.MouseClickMsg{X: x, Y: y, Button: buttons[r.Intn(len(buttons))]}
	case n < 71:
		return tea.MouseMotionMsg{X: x, Y: y, Button: buttons[r.Intn(len(buttons))]}
	case n < 75:
		return tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}
	case n < 81:
		return tea.MouseWheelMsg{X: x, Y: y, Button: []tea.MouseButton{tea.MouseWheelUp, tea.MouseWheelDown}[r.Intn(2)]}
	case n < 85:
		if r.Intn(6) == 0 {
			return tea.WindowSizeMsg{Width: 1 + r.Intn(30), Height: 1 + r.Intn(10)}
		}
		return tea.WindowSizeMsg{Width: 30 + r.Intn(180), Height: 10 + r.Intn(55)}
	case n < 88:
		return clockMsg(m.now.Add(time.Duration(r.Intn(90)) * time.Second))
	case n < 91:
		s := full.snap
		s.CPU, s.Mem.Percent = r.Float64()*100, r.Float64()*100
		if r.Intn(4) == 0 {
			s = metrics.Snapshot{}
		}
		return sampleMsg(s)
	case n < 95:
		f := full.facts
		if r.Intn(3) == 0 {
			f = facts.Facts{}
		}
		f.Containers = some(r, f.Containers)
		f.Listen, f.Tunnels, f.Sites, f.Stale = some(r, f.Listen), some(r, f.Tunnels), some(r, f.Sites), some(r, f.Stale)
		if r.Intn(2) == 0 {
			return onlineMsg(f)
		}
		return factsMsg(f)
	case n < 96:
		return logsMsg{lines: logEntries(madeUpLog(m.now)), more: r.Intn(2) == 0}
	case n < 97:
		if r.Intn(2) == 0 {
			return backupsMsg{b: priv.Backups{Dir: full.backupDir(), Free: 20 << 30, List: some(r, madeUpBackups(m.now))}}
		}
		return servicesMsg{units: some(r, full.svc.units), timers: some(r, full.svc.timers)}
	}
	// What's running comes to its end, one way or another.
	j := m.running()
	if j == nil {
		return jobTickMsg{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.state = []runState{runDone, runFailed, runStopped}[r.Intn(3)]
	if j.state == runFailed {
		j.err = "it didn't start"
	}
	return jobDoneMsg{j}
}

func madeUpBackups(now time.Time) (out []priv.BackupInfo) {
	for i, app := range []string{"site", "chores", "gone", "site"} {
		b := priv.BackupInfo{Path: fmt.Sprintf("/home/debian/opsie-backups-dev/%s-2026110%d-030000.tar.gz", app, i+1), Size: uint64(i+1) << 28}
		b.Project, b.Created, b.Folder = app, now.Add(-time.Duration(i*20)*time.Hour), "/home/debian/apps/"+app
		out = append(out, b)
	}
	return out
}

// some is part of a list, or none or all of it.
func some[T any](r *rand.Rand, list []T) []T {
	part := r.Intn(3)
	return slices.DeleteFunc(slices.Clone(list), func(T) bool { return r.Intn(2) < part })
}

// Whatever is pressed and whatever comes in, in any order, nothing falls over
// and every page fits the terminal. What it would start is never started.
func TestAnythingGoes(t *testing.T) {
	steps, seed := 700, int64(1)
	if s := os.Getenv("OPSIE_ANYTHING"); s != "" { // "SEED STEPS", to look for longer
		if _, err := fmt.Sscan(s, &seed, &steps); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range all.Designs {
		t.Run(d.Name(), func(t *testing.T) {
			full := testModel(t)
			m := testModel(t)
			t.Setenv("HOME", t.TempDir()) // some settings are in files there
			t.Setenv("SHELL", "/bin/bash")
			newTabs(m)
			services(m)
			m.env.Config.Design = d.Name()
			m.fakeAdmin = &fakeHelper{fail: map[string]error{}}
			m.width, m.height = 130, 45
			r := rand.New(rand.NewSource(seed))
			var last []string
			defer func() {
				if p := recover(); p != nil {
					t.Fatalf("seed %d: %v, after %q\n%s", seed, p, last, debug.Stack())
				}
			}()
			opened, ran := map[string]bool{}, 0
			for i := range steps {
				msg := anyMsg(r, m, full)
				last = append(last[max(len(last)-12, 0):], strconv.Itoa(i)+fmt.Sprintf(" %T", msg))
				if k, ok := msg.(tea.KeyPressMsg); ok {
					last[len(last)-1] += " " + k.String()
				}
				had := len(m.jobs)
				m.Update(msg)
				if items := m.items(m.tab); i%25 == 0 && len(items) > 0 {
					// Straight to something that can be done, as keys alone
					// rarely get that far.
					id := items[r.Intn(len(items))]
					m.openItem(m.tab, id)
					if m.modal != nil && len(m.detailFor(m.modal.key).fixes) > 0 {
						fixes := m.detailFor(m.modal.key).fixes
						f := fixes[r.Intn(len(fixes))]
						last = append(last, fmt.Sprintf("%s of %s", f.Label, m.modal.key))
						m.chooseFix(f)
						for range 3 {
							if m.modal != nil && m.modal.stage != stageView && m.modal.stage != stageJob && len(m.choices()) > 0 {
								m.pressChoice(r.Intn(len(m.choices())), r.Intn(2) == 0)
							}
						}
					}
				}
				if len(m.jobs) > had {
					ran++
				}
				if m.modal != nil {
					opened[m.modal.key] = true
				}
				// It's drawn as it would be: not after each of them.
				if r.Intn(3) > 0 {
					checkFrame(t, fmt.Sprintf("seed %d, after %q", seed, last), m.render(), m.width, m.height)
				}
				if t.Failed() {
					return
				}
				// Nobody gets lost for good.
				if i%200 == 199 {
					for range 12 {
						arrow(m, "esc")
					}
					if m.modal != nil {
						t.Fatalf("seed %d: esc doesn't close %q, after %q", seed, m.modal.key, last)
					}
					m.switchTab(tabs[r.Intn(len(tabs))].id)
				}
			}
			t.Logf("%d things were opened, and %d started", len(opened), ran)
			if len(opened) < 5 {
				t.Errorf("only %d things were opened", len(opened))
			}
		})
	}
}

// odd puts text nobody expects into what was read: everything on a server was
// named by somebody.
func odd(r *rand.Rand, v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		if v.CanSet() && r.Intn(2) == 0 {
			with := []string{"", "写真 フォルダ", "🎉👩‍👩‍👧", "\x1b[31mred\x1b[0m", "two\nlines\tand a tab", "e\u0301\u0301\u0301", "\u202eback", "\u200b", "\xff\xfe", strings.Repeat("long", 60), "a/b:c d", "\x00\x07"}
			v.SetString(v.String()[:r.Intn(len(v.String())+1)] + with[r.Intn(len(with))])
		}
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			return
		}
		for i := range v.NumField() {
			odd(r, v.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			odd(r, v.Index(i))
		}
	case reflect.Pointer:
		if !v.IsNil() {
			odd(r, v.Elem())
		}
	}
}

// However things on the server are named, every page and everything that opens
// fits, and nothing of it gets to the terminal but text.
func TestOddNamesFit(t *testing.T) {
	seeds := int64(3)
	if n, err := strconv.ParseInt(os.Getenv("OPSIE_ODD"), 10, 64); err == nil {
		seeds = n // to look for longer
	}
	for seed := range seeds {
		r := rand.New(rand.NewSource(seed))
		m := testModel(t)
		newTabs(m)
		services(m)
		m.bk = backupsState{at: m.now, b: priv.Backups{List: madeUpBackups(m.now)}}
		for _, v := range []any{&m.facts, &m.snap, &m.svc.units, &m.svc.timers, &m.procs.list, &m.cron.tab, &m.net.ifaces, &m.net.results, &m.agents.list, &m.agents.services, &m.history, &m.dock.unused, &m.bk.b, &m.dock.apps} {
			odd(r, reflect.ValueOf(v).Elem())
		}
		m.evaluate()
		m.env.Config.Design = all.Designs[int(seed)%len(all.Designs)].Name()
		size := sizes[r.Intn(len(sizes))]
		m.width, m.height = size[0], size[1]
		for _, tb := range tabs {
			m.switchTab(tb.id)
			draw := func(what string) {
				frame := m.render()
				checkFrame(t, fmt.Sprintf("seed %d, %s, %s", seed, tb.name, what), frame, m.width, m.height)
				if i := strings.IndexFunc(ansi.Strip(frame), func(c rune) bool { return c < ' ' && c != '\n' || c >= 0x7f && c < 0xa0 }); i >= 0 {
					t.Errorf("seed %d, %s, %s: a control character is drawn", seed, tb.name, what)
				}
			}
			draw("the page")
			for _, id := range m.items(tb.id) {
				m.openItem(tb.id, id)
				draw("opened " + strconv.Quote(id))
				m.modal = nil
				if t.Failed() {
					return
				}
			}
		}
	}
}
