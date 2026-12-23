package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
)

// openAt has something open at a size, on a page with a bit of everything.
func openAt(t *testing.T, key string, w, h int) *Model {
	t.Helper()
	m := testModel(t)
	newTabs(m)
	m.width, m.height = w, h
	m.modal = &modal{key: key}
	m.render()
	return m
}

// What opens is a card if there's something to be done about it. It has all
// there is to say, or else Details, first and lit, with the rest. What there's
// nothing to do about, and lists, open whole. See docs/behaviour.md.
func TestWhatOpensIsACard(t *testing.T) {
	kinds := map[string]int{}
	for _, key := range everything(t) {
		m := openAt(t, key, 120, 40)
		all, s := m.detailFor(key), m.opened(m.modal)
		do := slices.DeleteFunc(slices.Clone(all.fixes), func(f health.Fix) bool { return f.Special == "span" })
		details := len(s.btns) > 0 && s.btns[0].key == detailsKey
		if out := s.btns[len(s.btns)-1]; out.key != design.CloseKey {
			t.Errorf("%s: the last isn't the way out but %q", key, out.label)
		}
		switch {
		case len(do) == 0 || all.list:
			kinds["whole"]++
			if s.brief || details || s.deep || len(s.btns) != len(do)+1 {
				t.Errorf("%s: it should open whole: %+v", key, s.btns)
			}
		case !s.brief || s.deep:
			t.Errorf("%s: there's something to do about it, and it's no card", key)
		case !details:
			kinds["short"]++
			if card, whole := bodyText(s.detail), bodyText(all); card != whole {
				t.Errorf("%s: the card has only\n%s\nof\n%s\nand no Details", key, card, whole)
			}
			if len(s.btns) != len(do)+1 {
				t.Errorf("%s: %d can be done, and the card has %d", key, len(do), len(s.btns)-1)
			}
		default:
			kinds["card"]++
			if b := s.btns[0]; m.modal.focus != 0 || m.modal.link != "" || b.label != "Details" || b.group != health.Look || b.tone != design.Usual || b.say == "" {
				t.Errorf("%s: Details is %+v, and %d is lit", key, b, m.modal.focus)
			}
			if len(s.btns) != len(do)+2 {
				t.Errorf("%s: %d can be done, and the card has %d", key, len(do), len(s.btns)-2)
			}
			if len(s.body.charts)+len(s.body.about)+len(s.body.facts)+len(s.body.news) == 0 {
				t.Errorf("%s: the card says nothing", key)
			}
			if len(s.body.log)+len(s.body.more)+len(s.links)+len(s.tables) > 0 {
				t.Errorf("%s: the card has what's for the details", key)
			}
			// The details have all of it, and nothing to do.
			m.modalKey(detailsKey)
			deep := m.opened(m.modal)
			if !deep.deep || deep.brief || len(deep.btns) != 1 || deep.headline.text != "details" {
				t.Errorf("%s: its details are %+v", key, deep.btns)
			}
			if got, whole := bodyText(deep.detail), bodyText(all); got != whole {
				t.Errorf("%s: the details have only\n%s\nof\n%s", key, got, whole)
			}
		}
	}
	for _, kind := range []string{"whole", "short", "card"} {
		if kinds[kind] < 5 {
			t.Errorf("only %d of kind %s", kinds[kind], kind)
		}
	}
}

// Everything on a card is there in full: each choice, and what comes of it.
func TestCardsSayItAll(t *testing.T) {
	for _, key := range everything(t) {
		m := openAt(t, key, 120, 40)
		s := m.opened(m.modal)
		text := shown(m)
		for _, b := range s.btns[:len(s.btns)-1] {
			if long := design.Width(b.say); long > health.MostSay || b.tag == "suggested" && long > health.MostWanted {
				t.Errorf("%s: %q says %q, which is long", key, b.label, b.say)
			}
			if b.say == "" && !strings.HasPrefix(key, "set:") {
				t.Errorf("%s: %q doesn't say what comes of it", key, b.label)
			}
			if !strings.Contains(text, b.label) || !strings.Contains(text, b.say) || !strings.Contains(text, b.tag) {
				t.Errorf("%s: %q, %q or %q is cut:\n%s", key, b.label, b.say, b.tag, text)
			}
		}
	}
}

// Details go back to the card they're behind, with Details lit, and from
// there to where it was opened from. The next item opens as deep as this one.
func TestDetailsAreBehindTheCard(t *testing.T) {
	for _, w := range []int{46, 120} {
		for _, back := range []string{"esc", "q", "backspace"} {
			m := testModel(t)
			m.width, m.height = w, 40
			m.switchTab(tabServices)
			m.openItem(tabServices, "proj:site")
			m.render()
			m.modalKey(detailsKey)
			if d := m.modal; d == nil || !d.deep {
				t.Fatalf("%d wide: d didn't open the details", w)
			}
			if text := shown(m); !strings.Contains(text, "Back") || strings.Contains(text, "Restart all") {
				t.Errorf("%d wide: the details have the wrong way out, or something to do:\n%s", w, text)
			}
			m.modalKey(back)
			if d := m.modal; d == nil || d.deep || d.key != "proj:site" {
				t.Fatalf("%d wide: %s went to %+v", w, back, d)
			}
			m.render()
			if want := map[bool]int{true: -1}[m.phone()]; m.modal.focus != want || m.modal.link != "" {
				t.Errorf("%d wide: back on the card, %d is lit", w, m.modal.focus)
			}
			if m.modalKey(back); m.modal != nil {
				t.Errorf("%d wide: %s didn't close the card", w, back)
			}
		}
	}

	// A tap on the page beside them does the same, one step at a time.
	m := testModel(t)
	m.width, m.height = 120, 40
	m.switchTab(tabServices)
	m.openItem(tabServices, "proj:site")
	m.modalKey(detailsKey)
	m.render()
	m.tapped(design.Target{Do: design.Close})
	if m.modal == nil || m.modal.deep {
		t.Fatalf("a tap beside the details went to %+v", m.modal)
	}
	if m.tapped(design.Target{Do: design.Close}); m.modal != nil {
		t.Error("a tap beside the card didn't close it")
	}

	// What's opened from the details goes back to them.
	m.openItem(tabServices, "proj:site")
	m.modalKey(detailsKey)
	m.openLink("ctr:web")
	if m.modal.deep {
		t.Error("what's opened from the details starts as details")
	}
	m.modalKey("esc")
	if m.modal == nil || m.modal.key != "proj:site" || !m.modal.deep || m.modal.link != "ctr:web" {
		t.Errorf("esc went to %+v", m.modal)
	}

	// The next ones are cards after a card, and details after details, also
	// past one that has none.
	for _, deep := range []bool{false, true} {
		m := testModel(t)
		newTabs(m)
		m.width, m.height = 120, 40
		m.switchTab(tabCPU)
		ids := slices.DeleteFunc(m.items(tabCPU), func(id string) bool { return !strings.HasPrefix(id, "pid:") })
		m.openItem(tabCPU, ids[0])
		m.modal.deep = deep
		for i, id := range ids {
			s := m.opened(m.modal)
			if m.modal.key != id {
				t.Fatalf("item %d is %s, not %s", i, m.modal.key, id)
			}
			if len(m.detailFor(id).fixes) > 0 && s.deep != deep {
				t.Errorf("%s: deep is %v after one that's %v", id, s.deep, deep)
			}
			m.modalKey("]")
		}
	}
}

// h has the charts of what's open show another stretch, wherever they are in
// full: not on a card, which has only what they read now.
func TestRangeIsForCharts(t *testing.T) {
	m := openAt(t, "history:io", 120, 40)
	if m.opened(m.modal).span == nil || !strings.Contains(shown(m), "h range") {
		t.Fatalf("there's no range:\n%s", shown(m))
	}
	was := m.modal.span
	if m.modalKey(design.SpanKey); m.modal.span == was {
		t.Error("h didn't change it")
	}
	was = m.modal.span
	if m.tapped(design.Target{Do: design.PressButton, ID: design.SpanKey}); m.modal.span == was {
		t.Error("a tap didn't change it")
	}
	m = openAt(t, "vol:/", 120, 40)
	if m.opened(m.modal).span != nil || strings.Contains(shown(m), "h range") {
		t.Error("a card offers a range")
	}
	if m.modalKey(detailsKey); m.opened(m.modal).span == nil {
		t.Error("its details don't")
	}
}

// The same thing has the same letter wherever it is, and no other thing gets
// one of those that are on most cards. The options of a setting have their
// own: there's nothing else there to take them for.
func TestLettersAreTheSameEverywhere(t *testing.T) {
	where := map[string]string{} // the label's letter and where it was seen
	for _, key := range everything(t) {
		m := openAt(t, key, 120, 40)
		fixes := m.detailFor(key).fixes
		for i, k := range letters(fixes) {
			f := fixes[i]
			if f.Special == "span" || f.Special == "config:set" && f.Input == nil {
				continue
			}
			label := strings.ToLower(f.Label)
			was, seen := where[label]
			if letter, at, _ := strings.Cut(was, " "); seen && letter != k {
				t.Errorf("%q is %s in %s, and %s in %s", f.Label, k, key, letter, at)
			}
			if !seen {
				where[label] = fmt.Sprintf("%s %s", k, key)
			}
			if strings.Contains(kept, k) && letterOf(f) != k {
				t.Errorf("%s: %q got %s, which is kept", key, f.Label, k)
			}
		}
	}
	if len(where) < 40 {
		t.Errorf("only %d were seen", len(where))
	}
	for name, k := range usual {
		if len(k) != 1 || strings.Contains(taken, k) {
			t.Errorf("%q would like %q, which is taken", name, k)
		}
	}
	for name, k := range byWord {
		if len(k) != 1 || strings.Contains(taken, k) {
			t.Errorf("%q would like %q, which is taken", name, k)
		}
	}
}

// Containers of an app that were stopped are stopped, whatever Docker last
// said of their health, and with the rest of it fine starting them isn't
// called for.
func TestStoppedOnPurposeIsFine(t *testing.T) {
	m := testModel(t)
	for i := range m.facts.Containers {
		if c := &m.facts.Containers[i]; c.Name == "web" {
			c.Health = "healthy"
		} else if c.Project == "site" && c.State != "running" {
			c.Health = "unhealthy"
		}
	}
	d := m.detailFor("proj:site")
	if text := bodyText(d); strings.Contains(text, "unhealthy") || !strings.Contains(text, "stopped") {
		t.Errorf("the containers:\n%s", text)
	}
	if f := fixCalled(t, m, "proj:site", "Start all"); f.Wanted {
		t.Error("starting them is suggested")
	}
	// An app of one container doesn't open itself.
	for _, p := range []string{"proj:chores"} {
		if opens := m.detailFor(p).opens(); slices.Contains(opens, p) {
			t.Errorf("%s opens itself: %v", p, opens)
		}
	}
}

// On a phone a tap on "3 more ↓" scrolls on, to the last of what can be done.
func TestMoreScrollsOn(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 46, 30
	m.switchTab(tabServices)
	m.openItem(tabServices, "proj:site")
	taps := 0
	for ; taps < 20; taps++ {
		m.render()
		i := slices.IndexFunc(m.targets, func(g design.Target) bool { return g.Do == design.ScrollTo })
		if i < 0 {
			break
		}
		if text := shown(m); !strings.Contains(text, " more ↓") {
			t.Fatalf("it doesn't say that there's more:\n%s", text)
		}
		g := m.targets[i]
		m.Update(tea.MouseClickMsg{X: g.X + g.W/2, Y: g.Y, Button: tea.MouseLeft})
		if m.modal == nil {
			t.Fatal("it closed")
		}
	}
	list := m.opened(m.modal).btns
	if last := list[len(list)-2].label; taps == 0 || taps == 20 || !strings.Contains(shown(m), last) {
		t.Errorf("after %d taps %s is out of sight:\n%s", taps, last, shown(m))
	}
}
