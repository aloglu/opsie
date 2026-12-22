package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

const openRow = "ports:*containers are open to the internet"

// withOpenPorts is a server with little wrong but containers anyone can
// reach, one with a database among them.
func withOpenPorts(m *Model, names ...string) {
	m.facts.FailedUnits, m.facts.Containers, m.facts.Sites, m.facts.Tunnels = nil, nil, nil, nil
	for _, n := range names {
		port := "*:3478 → 3478/udp"
		if n == "db" {
			port = "*:5432 → 5432/tcp"
		}
		m.facts.Containers = append(m.facts.Containers, priv.Container{Name: n, State: "running", Image: n, Started: time.Now().Add(-time.Hour), Ports: []string{port}})
	}
	m.evaluate()
}

func ids(list []design.Need) (out []string) {
	for _, n := range list {
		out = append(out, n.ID)
	}
	return out
}

// Warnings that say the same of several things are one row, on Overview, in
// the list of all of it and on their page. It opens to each of them. A
// problem always has a row of its own.
func TestAlikeWarningsShareARow(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		m.width, m.height = 140, 50
		withOpenPorts(m, "chat", "db", "game", "voice")
		all := m.inOrder()
		for name, list := range map[string][]string{"Overview": trim(ids(all), "need:"), "Security": trim(ids(m.needsOn(tabSecurity)), "result:")} {
			if !slices.Contains(list, openRow) || !slices.Contains(list, "ports:db") || slices.Contains(list, "ports:chat") {
				t.Errorf("%s has %q", name, list)
			}
		}
		// The count is of the warnings, not of the rows.
		counted := 0
		for _, r := range m.alerts() {
			if strings.HasPrefix(r.ID, "ports:") {
				counted++
			}
		}
		if counted != 4 {
			t.Errorf("%d of them count, not 4", counted)
		}

		m.switchTab(tabSecurity)
		hasAll(t, shown(m), "3 containers are open to the internet", "chat, game, voice")
		m.openItem(tabSecurity, "result:"+openRow)
		d := m.detailFor(m.modal.key)
		var links []string
		for _, l := range d.links {
			links = append(links, l.key)
		}
		if want := []string{"result:ports:chat", "result:ports:game", "result:ports:voice"}; !slices.Equal(links, want) {
			t.Fatalf("it opens to %v", links)
		}
		hasAll(t, shown(m), "3 containers are open to the internet", "Containers", "chat", "game", "voice", "3478/udp")
		// One of them opens as itself, and esc is back to the row.
		m.openLink("result:ports:game")
		hasAll(t, shown(m), "game is open to the internet", "Is it meant to be open?", "Yes, allow it")
		m.modalKey("esc")
		if m.modal == nil || m.modal.key != "result:"+openRow {
			t.Fatalf("esc went to %+v", m.modal)
		}
	})
}

// inOrder is everything that needs you, as Overview would have it with room
// for all of it.
func (m *Model) inOrder() (out []design.Need) {
	for _, r := range inRows(m.alerts()) {
		out = append(out, r.need("need:"))
	}
	return out
}

func trim(list []string, prefix string) (out []string) {
	for _, s := range list {
		out = append(out, strings.TrimPrefix(s, prefix))
	}
	return out
}

// They're put off together and brought back together, and each can be by
// itself. One that turns into a problem is back alone.
func TestSnoozingAlikeWarnings(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 50
	withOpenPorts(m, "chat", "game", "voice")
	before := len(m.alerts())
	m.openItem(tabSecurity, "result:"+openRow)
	m.render()
	press(m, "z")
	if m.modal != nil || len(m.alerts()) != before-3 {
		t.Fatalf("%d of %d are left", len(m.alerts()), before)
	}
	also := func() (out []string) {
		for _, r := range m.also() {
			out = append(out, r.ID+" "+r.Say)
		}
		return out
	}
	if list := strings.Join(also(), "\n"); strings.Count(list, "ports:") != 1 || !strings.Contains(list, "also:"+openRow+" until ") {
		t.Fatalf("worth knowing has\n%s", list)
	}
	// One is brought back: it needs you by itself, and the others wait.
	m.setSnooze("ports:chat", time.Time{})
	if list := ids(m.needsOn(tabSecurity)); !slices.Contains(list, "result:ports:chat") || slices.Contains(list, "result:"+openRow) {
		t.Errorf("on the page: %v", list)
	}
	labels := func() (out []string) {
		for _, f := range m.detailOf("result:" + openRow).fixes {
			out = append(out, f.Label)
		}
		return out
	}
	if got := labels(); !slices.Equal(got, []string{"Snooze", "Unsnooze"}) {
		t.Errorf("with one of them back it offers %v", got)
	}
	m.setSnooze(openRow, time.Time{})
	if len(m.alerts()) != before {
		t.Errorf("%d of %d are back", len(m.alerts()), before)
	}
	if got := labels(); !slices.Equal(got, []string{"Snooze"}) {
		t.Errorf("with all of them back it offers %v", got)
	}
	m.setSnooze(openRow, m.now.Add(snoozeFor))
	for i := range m.results {
		if m.results[i].ID == "ports:game" {
			m.results[i].Status = health.Crit
		}
	}
	m.syncLists()
	if list := ids(m.needsOn(tabSecurity)); !slices.Contains(list, "result:ports:game") {
		t.Errorf("one got worse and stayed hidden: %v", list)
	}
}

// When only one is left the row is that one's, also in what's open; and with
// none left it says so.
func TestAlikeWarningsGoAway(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 50
	withOpenPorts(m, "chat", "game")
	m.openItem(tabSecurity, "result:"+openRow)
	withOpenPorts(m, "game")
	hasAll(t, shown(m), "game is open to the internet", "Is it meant to be open?", "Yes, allow it")
	withOpenPorts(m)
	hasAll(t, shown(m), "Fine now.")
}

// Going to the page of one lights the row it's in there.
func TestOneOfAlikeIsFoundInItsRow(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 140, 50
	withOpenPorts(m, "chat", "game")
	m.openPage("Security", "result:ports:game")
	if got := m.selectedID(); got != "result:"+openRow {
		t.Errorf("%q is lit", got)
	}
	m = testModel(t)
	m.width, m.height = 140, 50
	const failed = "unit:a-service-with-a-really-long-name-for-testing.service"
	m.openPage("Services", failed)
	if got := m.selectedID(); got != "result:"+failed {
		t.Errorf("%q is lit", got)
	}
}

// A service that failed is on Services once, where what needs you is, and
// opens as the service it is: with its facts, and what it wrote.
func TestFailedServiceIsThereOnce(t *testing.T) {
	const name = "a-service-with-a-really-long-name-for-testing.service"
	eachDesign(t, func(t *testing.T, m *Model) {
		m.width, m.height = 140, 200
		m.switchTab(tabServices)
		if n := strings.Count(shown(m), "a-service"); n != 1 {
			t.Errorf("it's there %d times:\n%s", n, shown(m))
		}
		a, b := m.detailOf("result:unit:"+name), m.detailOf("unit:"+name)
		if a.title != b.title || len(a.fixes) != len(b.fixes) || len(a.body.facts) != len(b.body.facts) {
			t.Errorf("it opens as\n%+v, not\n%+v", a, b)
		}
		// The checks haven't seen it yet: it's among the services until then.
		m.results = slices.DeleteFunc(m.results, func(r health.Result) bool { return r.ID == "unit:"+name })
		if n := strings.Count(shown(m), "a-service"); n != 1 {
			t.Errorf("before the checks saw it, it's there %d times", n)
		}
	})
}

// On a phone, what needs you says its name and what's wrong whole.
func TestPhoneCutsNothingThatNeedsYou(t *testing.T) {
	eachDesign(t, func(t *testing.T, m *Model) {
		for _, w := range []int{30, 45, 60} {
			m.width, m.height = w, 200
			withOpenPorts(m, "chat-with-a-long-name", "game-server", "voice")
			m.facts.FailedUnits = []string{"a-service-with-a-really-long-name-for-testing.service"}
			m.evaluate()
			frame := strings.Join(strings.Fields(ansi.Strip(shown(m))), "")
			for _, n := range m.needs() {
				for _, s := range []string{n.Name, n.Say} {
					if !strings.Contains(frame, strings.ReplaceAll(s, " ", "")) {
						t.Errorf("at %d: %q isn't there whole:\n%s", w, s, shown(m))
					}
				}
			}
		}
	})
}
