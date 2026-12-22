package watch

import (
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/notify"
)

var t0 = time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)

func res(id string, st health.Status) health.Result {
	return health.Result{ID: id, Title: id, Status: st, Summary: "s", Detail: []string{"It's " + id + "."}}
}

type run struct {
	s *State
	n config.Notify
	t time.Time
}

func (r *run) step(results ...health.Result) (*notify.Message, []Event) {
	r.t = r.t.Add(30 * time.Second)
	return r.s.Step(results, r.t, r.n)
}

func newRun() *run {
	return &run{s: &State{}, n: config.Default().Notify, t: t0}
}

func TestFirstRoundIsOneSummary(t *testing.T) {
	r := newRun()
	m, ev := r.step(res("disk", health.Warn), res("load", health.OK))
	if m == nil || len(ev) != 1 || ev[0].Kind != "watching" || !strings.Contains(m.Text(), "1 thing needs attention") || m.Level != notify.LevelWarn {
		t.Fatalf("%+v %+v", m, ev)
	}
	// Nothing new on the next round.
	if m, _ := r.step(res("disk", health.Warn), res("load", health.OK)); m != nil {
		t.Fatalf("repeated: %+v", m)
	}
	r2 := newRun()
	if m, _ := r2.step(res("load", health.OK)); m == nil || !strings.Contains(m.Text(), "Nothing needs attention") {
		t.Fatalf("all-clear start: %+v", m)
	}
}

func TestProblemsMustSettle(t *testing.T) {
	r := newRun()
	r.step(res("load", health.OK))
	if m, _ := r.step(res("load", health.Crit)); m != nil {
		t.Fatal("one bad check shouldn't alert")
	}
	if m, _ := r.step(res("load", health.OK)); m != nil {
		t.Fatal("a spike that went away shouldn't alert")
	}
	r.step(res("load", health.Crit))
	m, ev := r.step(res("load", health.Crit))
	if m == nil || ev[0].Kind != "problem" || m.Level != notify.LevelCrit || m.Title != "load: s" || m.Lines[0] != "It's load." {
		t.Fatalf("%+v", m)
	}
	// Recovery also needs two checks.
	if m, _ := r.step(res("load", health.OK)); m != nil {
		t.Fatal("recovered too soon")
	}
	m, ev = r.step(res("load", health.OK))
	if m == nil || ev[0].Kind != "recovered" || m.Level != notify.LevelOK || m.Title != "load is fine again" || m.Lines[0] != "Before: load: s, for 1m." {
		t.Fatalf("%+v", m)
	}
}

func TestEscalationAndReminders(t *testing.T) {
	r := newRun()
	r.step()
	r.step(res("disk", health.Warn))
	if m, _ := r.step(res("disk", health.Warn)); m == nil {
		t.Fatal("warn")
	}
	r.step(res("disk", health.Crit))
	if m, ev := r.step(res("disk", health.Crit)); m == nil || ev[0].Kind != "problem" || m.Level != notify.LevelCrit {
		t.Fatal("getting worse should alert again")
	}
	// Twelve hours later, a reminder.
	r.t = r.t.Add(12 * time.Hour)
	if m, ev := r.step(res("disk", health.Crit)); m == nil || ev[0].Kind != "still" || m.Title != "disk: s" || m.Lines[0] != "For 12h 2m now." {
		t.Fatalf("reminder %+v", m)
	}
	if m, _ := r.step(res("disk", health.Crit)); m != nil {
		t.Fatal("reminder twice")
	}
}

func TestQuietHoursHoldWarnings(t *testing.T) {
	r := newRun()
	r.n.QuietHours = "11:00-13:00"
	r.step()
	r.step(res("swap", health.Warn), res("svc", health.Crit))
	m, ev := r.step(res("swap", health.Warn), res("svc", health.Crit))
	if m == nil || len(ev) != 1 || ev[0].ID != "svc" {
		t.Fatalf("only problems get through quiet hours: %+v", ev)
	}
	// After quiet hours the held warning goes out.
	r.t = time.Date(2026, 11, 10, 13, 0, 0, 0, time.UTC)
	if _, ev := r.step(res("swap", health.Warn), res("svc", health.Crit)); len(ev) != 1 || ev[0].ID != "swap" {
		t.Fatalf("held warning: %+v", ev)
	}
}

func TestCritOnlyLevel(t *testing.T) {
	r := newRun()
	r.n.Level = "crit"
	r.step()
	r.step(res("swap", health.Warn))
	if m, _ := r.step(res("swap", health.Warn)); m != nil {
		t.Fatal("warnings shouldn't send at level crit")
	}
}

func TestGoneResultsRecover(t *testing.T) {
	r := newRun()
	r.step(res("ctr:web", health.Crit))
	r.step()
	m, ev := r.step()
	if m == nil || ev[0].Kind != "recovered" || ev[0].ID != "ctr:web" {
		t.Fatalf("%+v", ev)
	}
	if len(r.s.Tracks) != 0 {
		t.Fatal("gone results should be forgotten")
	}
}

func TestUnknownIsNoNews(t *testing.T) {
	r := newRun()
	r.step(res("disk", health.Crit))
	for range 3 {
		if m, _ := r.step(res("disk", health.Unknown)); m != nil {
			t.Fatalf("unknown sent %+v", m)
		}
	}
}

func TestCloneIsDeep(t *testing.T) {
	r := newRun()
	r.step(res("disk", health.Warn))
	c := r.s.Clone()
	r.s.Tracks["disk"].Told = health.OK
	if c.Tracks["disk"].Told != health.Warn {
		t.Fatal("clone shares tracks")
	}
}

// A warning that was sent, and whose item then goes away during quiet
// hours, is still said to be fine once they're over.
func TestGoneDuringQuietHoursRecoversAfter(t *testing.T) {
	r := newRun()
	r.n.QuietHours = "13:00-14:00"
	r.step()
	r.step(res("ports:web", health.Warn))
	if m, _ := r.step(res("ports:web", health.Warn)); m == nil {
		t.Fatal("the warning should have been sent")
	}
	r.t = time.Date(2026, 11, 10, 13, 0, 0, 0, time.UTC)
	for range 3 {
		if m, _ := r.step(); m != nil {
			t.Fatalf("nothing is said in quiet hours: %v", m.Lines)
		}
	}
	r.t = time.Date(2026, 11, 10, 14, 0, 0, 0, time.UTC)
	m, ev := r.step()
	if m == nil || len(ev) != 1 || ev[0].Kind != "recovered" || ev[0].ID != "ports:web" {
		t.Fatalf("after quiet hours: %+v", ev)
	}
	if len(r.s.Tracks) != 0 {
		t.Fatal("it should be forgotten once said")
	}
}

// Apps without a backup are something to set up, not something that happened:
// they're a warning on the dashboard, and no alert.
func TestNoAlertForWhatsStillToBeSetUp(t *testing.T) {
	s := &State{}
	now := time.Now()
	for i := range 5 {
		_, events := s.Step([]health.Result{{ID: health.UnsavedID, Title: "3 apps aren't backed up", Status: health.Warn}}, now.Add(time.Duration(i)*time.Minute), config.Notify{Level: "warn"})
		for _, e := range events {
			if e.ID == health.UnsavedID {
				t.Fatalf("round %d: %+v", i, e)
			}
		}
	}
}

// A problem, its reminders and its end are one notification, which the newest
// of them is; the next time it goes wrong is another.
func TestOneProblemIsOneThread(t *testing.T) {
	r := newRun()
	r.step()
	threads := func(st health.Status) (out []string) {
		for range settle {
			if m, _ := r.step(res("disk:/", st)); m != nil {
				out = append(out, m.Thread)
			}
		}
		return out
	}
	warn, crit := threads(health.Warn), threads(health.Crit)
	r.t = r.t.Add(12 * time.Hour)
	still, over, again := threads(health.Crit), threads(health.OK), threads(health.Warn)
	for name, got := range map[string][]string{"worse": crit, "still": still, "over": over} {
		if len(got) != 1 || got[0] == "" || got[0] != warn[0] {
			t.Errorf("%s has thread %q, not %q", name, got, warn)
		}
	}
	if len(again) != 1 || again[0] == warn[0] {
		t.Errorf("the next time has the same thread: %q", again)
	}
}

// How long it took ends when it was over, not when that's told.
func TestOverIsWhenItEnded(t *testing.T) {
	r := newRun()
	r.n.QuietHours = "13:00-14:00"
	r.step()
	r.step(res("swap", health.Warn))
	r.step(res("swap", health.Warn))
	r.t = time.Date(2026, 11, 10, 13, 0, 0, 0, time.UTC)
	for range 3 {
		r.step(res("swap", health.OK))
	}
	r.t = time.Date(2026, 11, 10, 14, 0, 0, 0, time.UTC)
	m, _ := r.step(res("swap", health.OK))
	if m == nil || m.Lines[0] != "Before: swap: s, for 59m." || len(m.More) != 1 || !strings.HasPrefix(m.More[0], "It was over at ") {
		t.Fatalf("%+v", m)
	}
}

// The title is what happened, the first line what to know about it, and the
// rest is for who opens it.
func TestMessagesSayWhatHappened(t *testing.T) {
	r := newRun()
	r.step()
	loop := health.Result{ID: "ctr:web", Status: health.Crit, Title: "web", Summary: "restart loop", Says: "web keeps restarting",
		Detail: []string{"It crashed 14 times.", "Image: web:1."},
		Fixes:  []health.Fix{{Label: "Logs", Special: "logs"}, {Label: "Restart", Op: "docker.restart"}, {Label: "Open Services", Special: "tab:services"}}}
	r.step(loop)
	m, _ := r.step(loop)
	if want := "🔴 📦 web keeps restarting\nIt crashed 14 times.\n\nImage: web:1.\n\nIn opsie: Logs, Restart"; m == nil || m.Text() != want {
		t.Fatalf("%q", m.Text())
	}
	if loop.Detail[1] != "Image: web:1." || len(loop.Detail) != 2 {
		t.Errorf("the message changed the result: %q", loop.Detail)
	}
	// Several at once are one message, named for the worst.
	full := health.Result{ID: "disk:/", Status: health.Warn, Title: "Disk /", Says: "Disk / is 91% full", Over: "Disk / has room again"}
	r.step(full)
	m, ev := r.step(full, res("unit:x", health.Crit))
	if m == nil || m.Title != "Disk / is 91% full" || len(ev) != 2 || strings.Join(m.Lines, "|") != "🟢 web is fine again" {
		t.Fatalf("%+v %+v", m, ev)
	}
	r.step()
	m, ev = r.step()
	if m == nil || m.Title != "Disk / has room again" || ev[0].Line() != "✓ Disk / has room again" {
		t.Fatalf("%+v %+v", m, ev)
	}
}

func TestEveryCheckHasASubject(t *testing.T) {
	for id, want := range map[string]notify.About{"disk:/": notify.AboutDisk, "ctr:web": notify.AboutApp, "site:https://a.example.com": notify.AboutSite,
		"ports:db": notify.AboutFirewall, "ssh:root": notify.AboutLogin, "updates:auto": notify.AboutUpdate, "unit:x.service": notify.AboutService,
		"docker:down": notify.AboutDocker, "docker-logs": notify.AboutLogs, "spend:openai:": notify.AboutSpending} {
		if got := subject(id); got != want {
			t.Errorf("%s is about %s", id, got)
		}
	}
}
