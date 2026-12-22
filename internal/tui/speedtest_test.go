package tui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/speedtest"
)

// speedServer answers a speed test, or only times it.
func speedServer(t *testing.T, broken bool) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken && r.URL.Query().Get("bytes") != "0" && r.URL.Path == "/__down" {
			http.Error(w, "no", http.StatusTeapot)
			return
		}
		switch r.URL.Path {
		case "/cdn-cgi/trace":
			io.WriteString(w, "colo=TST\n")
		case "/__down":
			n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
			_, _ = w.Write(make([]byte, n))
		case "/__up":
			_, _ = io.Copy(io.Discard, r.Body)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// A speed test has one popup: it's watched there, it stays there, and what it
// found takes the place of what the last one did. That's so from its row, from
// the row of the first one and from Find alike.
func TestSpeedTestStaysInItsPopup(t *testing.T) {
	for _, from := range []string{"speedtest", "do:speedtest"} {
		m := testModel(t)
		m.width, m.height = 120, 40
		m.env.Paths.State = t.TempDir()
		m.net.results = nil
		m.switchTab(tabNetwork)
		m.modal = &modal{key: from, direct: from != speedKey}
		inPlace := func(when, choice string) *design.Detail {
			t.Helper()
			if m.modal == nil || m.modal.key != speedKey || m.modal.stage != stageView || m.jobBar() != nil {
				t.Fatalf("%s, %s: %+v", from, when, m.modal)
			}
			d := m.drawnDetail(m.modal)
			if !d.Brief || len(d.Charts) != 3 || len(d.Choices) != 1 || d.Choices[0].Label != choice || len(d.Facts) != 1 || len(d.About) > 0 {
				t.Fatalf("%s, %s: %+v", from, when, d)
			}
			return d
		}
		j := m.speedTestJob(speedFix, &speedtest.Test{URL: speedServer(t, false)})
		m.startJob(j)
		if d := inPlace("while it runs", "Stop"); d.State != "measuring latency" || d.Stage != design.Going || d.Part != 0 || d.Charts[0].Figure != "–" {
			t.Errorf("%s: %q, %+v", from, d.State, d.Charts[0])
		}
		if row := m.speedRow(); row.ID != speedKey || row.Tag.Text != "running" {
			t.Errorf("%s: the page says %+v", from, row)
		}
		// Asked for again, it's the same one.
		if m.runSpeedTest(speedFix); len(m.jobs) != 1 {
			t.Errorf("%s: %d tests", from, len(m.jobs))
		}
		m.Update(m.work(j)())
		if j.state != runDone || len(m.net.results) != 1 || len(speedtest.Load(m.speedFile())) != 1 || m.speedJob() != nil {
			t.Fatalf("%s: %v %s, kept %+v", from, j.state, j.err, m.net.results)
		}
		d := inPlace("after it", "Run")
		for i, name := range []string{"Latency", "Download", "Upload"} {
			if c := d.Charts[i]; c.Name != name || c.Figure == "–" || c.Unit == "" {
				t.Errorf("%s: %+v", from, c)
			}
		}
		if d.Facts[0].Value != "Cloudflare TST" || strings.Contains(strings.Join(d.Text, ""), "↓") {
			t.Errorf("%s: %q, and before it %q", from, d.Facts[0].Value, d.Text)
		}
		// It says that it's over for as long as it's open.
		if d.Stage != design.Over || d.State != "finished" {
			t.Errorf("%s: after it, it's at stage %v and says %q", from, d.Stage, d.State)
		}
		// Closed, there's nothing under it.
		if m.stepBack(); m.modal != nil {
			t.Errorf("%s: under it is %+v", from, m.modal)
		}
		m.modal = &modal{key: speedKey}
		if d := inPlace("opened later", "Run"); d.Stage != design.Asking || !strings.HasSuffix(d.State, " ago") {
			t.Errorf("%s: later it's at stage %v and says %q", from, d.Stage, d.State)
		}
	}
}

// Closed while it runs, the bar has it, and opens the popup again.
func TestSpeedTestInTheBar(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.env.Paths.State = t.TempDir()
	m.switchTab(tabNetwork)
	m.modal = &modal{key: speedKey}
	j := m.speedTestJob(speedFix, &speedtest.Test{URL: speedServer(t, false)})
	m.startJob(j)
	m.modal = nil
	if b := m.jobBar(); b == nil || b.Title != "Running speed test" {
		t.Fatalf("%+v", b)
	}
	m.Update(m.work(j)())
	if b := m.jobBar(); b == nil || !strings.Contains(b.Title, "peed test") {
		t.Fatalf("%+v", b)
	}
	if m.openBar(); m.modal == nil || m.modal.key != speedKey || m.modal.stage != stageView || m.jobBar() != nil || !j.seen {
		t.Errorf("%+v, seen %v", m.modal, j.seen)
	}
	if d := m.drawnDetail(m.modal); d.Stage != design.Over || d.State != "finished" {
		t.Errorf("opened from the bar, it's at stage %v and says %q", d.Stage, d.State)
	}
	// Among the events, where it's kept, it opens the same.
	m.modal = &modal{key: runKey(j.id)}
	if m.entered(); m.modal.key != speedKey || m.modal.stage != stageView {
		t.Errorf("%+v", m.modal)
	}
}

// It can be stopped, but not by the enter that started it pressed twice. What
// it found by then isn't kept.
func TestSpeedTestStops(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.env.Paths.State = t.TempDir()
	m.net.results = nil
	m.switchTab(tabNetwork)
	m.modal = &modal{key: speedKey}
	j := m.speedTestJob(speedFix, &speedtest.Test{URL: speedServer(t, false)})
	m.startJob(j)
	ended := make(chan tea.Msg)
	if m.stopSpeedTest(); m.net.stop == nil || m.speedJob() != j {
		t.Fatal("stopped right after it was started")
	}
	j.queued = j.queued.Add(-time.Second)
	m.stopSpeedTest()
	go func() { ended <- m.work(j)() }()
	m.Update(<-ended)
	if j.state != runStopped || len(m.net.results) != 0 || m.net.err != "" || m.net.test != nil {
		t.Errorf("%v, %q, %+v", j.state, m.net.err, m.net.results)
	}
	// One that waits its turn is taken out of the queue.
	other := &job{title: "Update photos", state: runRunning, steps: []*jobStep{{name: "Update", state: stepNow}}}
	m.jobs = []*job{other}
	m.runSpeedTest(speedFix)
	if d := m.drawnDetail(m.modal); d.State != "waits its turn" {
		t.Errorf("behind another action: %q", d.State)
	}
	m.speedJob().queued = time.Time{}
	if m.stopSpeedTest(); len(m.jobs) != 1 || m.net.test != nil {
		t.Errorf("still there: %d", len(m.jobs))
	}
}

// One that fails says why, once, and holds nothing back.
func TestSpeedTestThatFails(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.env.Paths.State = t.TempDir()
	m.net.results = nil
	m.switchTab(tabNetwork)
	m.modal = &modal{key: speedKey}
	j := m.speedTestJob(speedFix, &speedtest.Test{URL: speedServer(t, true)})
	m.startJob(j)
	next := &job{title: "Update photos", state: runQueued}
	m.jobs = append(m.jobs, next)
	m.Update(m.work(j)())
	if j.state != runFailed || !strings.HasPrefix(m.net.err, "download: ") || len(m.net.results) != 0 || next.state == runHeld {
		t.Fatalf("%v, %q, %+v, and the next is %v", j.state, m.net.err, m.net.results, next.state)
	}
	d := m.drawnDetail(m.modal)
	if d.State != "didn't finish" || d.Stage != design.Asking || d.Level != design.Bad || strings.Count(strings.Join(d.About, " "), "418") != 1 || len(d.Choices) != 1 || d.Choices[0].Label != "Run" {
		t.Errorf("%+v", d)
	}
	if row := m.speedRow(); row.Text != "the last one didn't finish" {
		t.Errorf("the page says %+v", row)
	}
}

// Run is lit when it opens, and enter starts it, but not the enter that opened
// it pressed twice. tab goes to the way out and back, as in any popup.
func TestSpeedTestKeys(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 120, 40
	m.env.Paths.State = t.TempDir()
	m.switchTab(tabNetwork)
	m.lists[tabNetwork].pick(speedKey, m.items(tabNetwork))
	m.render()
	press := func(code rune) {
		m.handleKey(tea.KeyPressMsg{Code: code})
		m.render()
	}
	press(tea.KeyEnter)
	if m.modal == nil || m.modal.key != speedKey || litButton(m).label != "Run" {
		t.Fatalf("it opens with %q lit", litButton(m).label)
	}
	if press(tea.KeyEnter); m.speedJob() != nil {
		t.Fatal("enter pressed twice on its row started a test")
	}
	press(tea.KeyTab)
	if litButton(m).key != design.CloseKey {
		t.Errorf("tab goes to %q", litButton(m).label)
	}
	press(tea.KeyTab)
	if litButton(m).label != "Run" {
		t.Errorf("tab goes back to %q", litButton(m).label)
	}
	m.modal.at = time.Time{}
	if press(tea.KeyEnter); m.speedJob() == nil || litButton(m).label != "Stop" {
		t.Fatalf("enter doesn't start it: %q is lit", litButton(m).label)
	}
	if press(tea.KeyEnter); m.speedJob() == nil {
		t.Error("the same enter pressed twice stopped it")
	}
}

// A speed has three digits at most, whatever it is, so its big figure fits on
// a phone.
func TestSpeedsAreShort(t *testing.T) {
	for bps, want := range map[float64]string{
		640e3: "640 kbps", 999.7e3: "1.0 Mbps", 99.5e6: "99.5 Mbps", 99.96e6: "100 Mbps", 940e6: "940 Mbps",
		999.6e6: "1.00 Gbps", 1.96e9: "1.96 Gbps", 9.996e9: "10.0 Gbps", 24.67e9: "24.7 Gbps", 120e9: "120 Gbps",
	} {
		if got := bitRate(bps); got != want {
			t.Errorf("%.0f is %q, not %q", bps, got, want)
		}
	}
}
