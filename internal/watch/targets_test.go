package watch

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
)

func kinds(events []Event) string {
	s := ""
	for _, e := range events {
		s += e.Kind + ":" + e.ID + " "
	}
	return s
}

// What couldn't be looked at isn't fine: neither a result that's held, nor
// those another one stands in for, like the containers when Docker is down.
func TestWhatCannotBeSeenIsNotFine(t *testing.T) {
	r := newRun()
	r.step()
	for range 2 {
		r.step(res("ctr:web", health.Crit), res("site:a", health.Crit))
	}
	down := res("docker:down", health.Crit)
	down.Covers = []string{"ctr:", "site:a"}
	said := ""
	for range 5 {
		_, ev := r.step(down)
		said += kinds(ev)
	}
	if said != "problem:docker:down " {
		t.Errorf("while Docker is down: %q; want only that it is", said)
	}
	// Back, and the container with it.
	said = ""
	for range 3 {
		held := res("site:a", health.OK)
		held.Held = true
		_, ev := r.step(res("ctr:web", health.OK), held)
		said += kinds(ev)
	}
	if said != "recovered:ctr:web recovered:docker:down " && said != "recovered:docker:down recovered:ctr:web " {
		t.Errorf("once it's back: %q; want the container and Docker, and not the site that's held", said)
	}
	// An exact name covers that one only.
	if covered("site:ab", []string{"site:a"}) || !covered("ctr:db", []string{"ctr:"}) {
		t.Error("what a result covers is taken too widely, or not at all")
	}
}

// Something critical that eases to a warning for a while and then gets
// critical again is told again. Hovering around the line isn't.
func TestCriticalAgainIsTold(t *testing.T) {
	r := newRun()
	r.step()
	r.step(res("disk", health.Crit))
	if m, _ := r.step(res("disk", health.Crit)); m == nil {
		t.Fatal("critical isn't told")
	}
	for i := range 40 {
		st := health.Warn
		if i%8 > 4 {
			st = health.Crit
		}
		if m, _ := r.step(res("disk", st)); m != nil {
			t.Fatalf("hovering around the line is told, at check %d: %s", i, m.Text())
		}
	}
	for range ease {
		if m, _ := r.step(res("disk", health.Warn)); m != nil {
			t.Fatalf("easing is told: %s", m.Text())
		}
	}
	r.step(res("disk", health.Crit))
	if m, ev := r.step(res("disk", health.Crit)); m == nil || kinds(ev) != "problem:disk " {
		t.Error("critical again after easing isn't told")
	}
}

func twoTargets() config.Notify {
	n := config.Default().Notify
	n.NtfyURL, n.WebhookURL = "https://ntfy.example/topic", "https://hook.example"
	return n
}

// A target that can't be reached is told once it can, and the one that heard
// isn't told again.
func TestTargetsAreOnTheirOwn(t *testing.T) {
	w, n, now := &Watch{}, twoTargets(), t0
	broken := ""
	step := func(results ...health.Result) map[string]string {
		now = now.Add(30 * time.Second)
		_, alerts, _ := w.Step(results, now, n)
		got := map[string]string{}
		for _, a := range alerts {
			if a.Target != broken {
				a.Sent()
				got[a.Target] = a.Message.Text()
			}
		}
		return got
	}
	if got := step(res("disk", health.OK)); len(got) != 2 {
		t.Fatalf("the first round went to %v", got)
	}
	var names []string
	for name := range w.Targets {
		names = append(names, name)
	}
	broken = names[0]
	step(res("disk", health.Crit))
	if got := step(res("disk", health.Crit)); len(got) != 1 {
		t.Fatalf("with one broken, the alert went to %v", got)
	}
	for range 5 {
		if got := step(res("disk", health.Crit)); len(got) != 0 {
			t.Fatalf("the one that heard is told again: %v", got)
		}
	}
	was := broken
	broken = ""
	if got := step(res("disk", health.Crit)); len(got) != 1 || got[was] == "" {
		t.Errorf("once it's back, the alert went to %v; want only %s", got, was)
	}
}

// One that's added later starts from how things are, and one that's taken
// away is forgotten.
func TestNewTargetJoinsQuietly(t *testing.T) {
	w, n, now := &Watch{}, twoTargets(), t0
	hook := n.WebhookURL
	n.WebhookURL = ""
	step := func(results ...health.Result) int {
		now = now.Add(30 * time.Second)
		_, alerts, _ := w.Step(results, now, n)
		for _, a := range alerts {
			a.Sent()
		}
		return len(alerts)
	}
	step()
	step(res("disk", health.Warn))
	step(res("disk", health.Warn))
	n.WebhookURL = hook
	if got := step(res("disk", health.Warn)); got != 0 {
		t.Errorf("a new target sets off %d messages about what's known", got)
	}
	if len(w.Targets) != 2 {
		t.Fatalf("%d targets are kept", len(w.Targets))
	}
	n.WebhookURL = ""
	step(res("disk", health.Warn))
	if len(w.Targets) != 1 {
		t.Error("a target that's gone is still kept")
	}
}

// What an opsie from before targets were apart wrote down still counts.
func TestOldStateLoads(t *testing.T) {
	old := State{}
	n, now := twoTargets(), t0
	old.Step([]health.Result{res("disk", health.Warn)}, now, n)
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var w Watch
	if err := json.Unmarshal(raw, &w); err != nil {
		t.Fatal(err)
	}
	if !w.Started || w.Tracks["disk"] == nil {
		t.Fatalf("not taken over: %+v", w)
	}
	if msg, alerts, _ := w.Step([]health.Result{res("disk", health.Warn)}, now.Add(30*time.Second), n); msg != nil || len(alerts) != 0 {
		t.Error("what was told before is told again after an update")
	}
}

// What was wrong with the tunnel was a site whose app you stopped since: the
// tunnel is fine, but nobody says that the site is.
func TestStoppedIsNotFineAgain(t *testing.T) {
	r := newRun()
	r.step()
	down := res("tunnel:cloudflared", health.Warn)
	down.Over = "wiki.example.com is fine again"
	for range 2 {
		r.step(down)
	}
	fine := res("tunnel:cloudflared", health.OK)
	fine.Over = "The tunnel works again"
	var said []string
	for range 3 {
		_, ev := r.step(fine)
		for _, e := range ev {
			said = append(said, e.Line())
		}
	}
	if len(said) != 1 || said[0] != "✓ The tunnel works again" {
		t.Errorf("%q", said)
	}
}
