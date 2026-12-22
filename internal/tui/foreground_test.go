package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// What's open is what you act on. Moving through time in details changes
// nothing behind them, on any page: not a word, not a color, and no time
// shows up there. The page, and the card the details are of, are at the time
// they were once you're back.
func TestThePageBehindStays(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		for tab, key := range map[tabID]string{tabServices: "proj:site", tabNow: "proj:site", tabCPU: "ctr:worker", tabMemory: "result:memory"} {
			m.modal, m.page, m.when = nil, nil, when{}
			m.switchTab(tab)
			behind := func() string {
				d := m.modal
				m.modal = nil
				defer func() { m.modal = d }()
				return onPageAt(m)
			}
			for _, away := range []bool{false, true} {
				if away {
					if tab == tabServices {
						continue // it's about now
					}
					arrow(m, "left")
				}
				at := tabs[tab].name
				page, was := m.render(), m.when
				m.openLink(key)
				card := m.when
				m.deepen()
				before := behind()
				arrow(m, "left")
				arrow(m, "left")
				if m.when.moment.Equal(was.moment) {
					t.Fatalf("%s: ← doesn't move in the details", at)
				}
				if after := behind(); after != before {
					t.Errorf("%s, away %v: the page behind changed with the details", at, away)
				}
				if tab == tabServices && strings.Contains(behindText(m), " at "+m.moment.Local().Format("15:04")) {
					t.Errorf("%s: the page behind says the time of the details", at)
				}
				m.stepBack()
				if m.when.moment != card.moment {
					t.Errorf("%s: the card is at %v, not at %v", at, m.when.moment, card.moment)
				}
				m.stepBack()
				if m.modal != nil || m.when.moment != was.moment || m.page != nil {
					t.Errorf("%s: closed, the page is at %v, not at %v", at, m.when.moment, was.moment)
				}
				if now := m.render(); now != page {
					t.Errorf("%s, away %v: closed, the page isn't as it was", at, away)
				}
			}
		}
	})
}

// onPageAt is the page as it's drawn behind what's open.
func onPageAt(m *Model) string {
	at, page := m.when, m.page
	if page != nil {
		m.when, m.page = *page, nil
	}
	defer func() { m.when, m.page = at, page }()
	return m.render()
}

// behindText is what the page behind what's open says.
func behindText(m *Model) string {
	s := m.screen()
	s.Detail = nil
	return design.Draw(m.design(), m.width, m.height, s, design.View{}).Text
}

// Going to the next item keeps the time you're looking at, and the page still
// has its own.
func TestTheNextItemKeepsTheTime(t *testing.T) {
	m := withDay(t, "proj:site")
	m.modal = nil
	m.switchTab(tabServices)
	m.openItem(tabServices, "proj:site")
	m.deepen()
	arrow(m, "left")
	at := m.moment
	if at.IsZero() {
		t.Fatal("← doesn't move in the details")
	}
	was := m.modal.key
	press(m, "]")
	if m.modal.key == was || !m.moment.Equal(at) {
		t.Errorf("the next is %s at %v, not at %v", m.modal.key, m.moment, at)
	}
	for m.modal != nil {
		m.stepBack()
	}
	if !m.moment.IsZero() {
		t.Errorf("the page went along to %v", m.moment)
	}
}

// What runs says so in green wherever it does, also an app with a container
// that has done its work and is off.
func TestRunningIsGreen(t *testing.T) {
	m := testModel(t)
	m.facts.Containers = append(m.facts.Containers,
		priv.Container{Name: "sync-db", Project: "sync", Image: "couchdb:3", State: "running", Started: m.now.Add(-time.Hour)},
		priv.Container{Name: "sync-setup", Project: "sync", Image: "curl:8", State: "exited", Finished: m.now.Add(-time.Hour)})
	for _, key := range []string{"proj:sync", "ctr:sync-db"} {
		m.modal = &modal{key: key}
		if d := m.drawnDetail(m.modal); d.Tone != design.On || d.Level != design.Calm || !strings.HasPrefix(d.State, "running") {
			t.Errorf("%s is %q, tone %d, level %d", key, d.State, d.Tone, d.Level)
		}
	}
	m.modal = &modal{key: "ctr:sync-setup"}
	if d := m.drawnDetail(m.modal); d.Tone != design.Usual {
		t.Errorf("what's off is %q in green", d.State)
	}
	if s := headline(m.th, health.Warn, "running", "unhealthy"); s.tone != design.Usual {
		t.Error("what runs badly is green")
	}
}
