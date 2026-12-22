package tui

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// asksToQuit reports whether the question is open, with Cancel lit.
func asksToQuit(m *Model) bool { return asks(m) && m.modal.fix.Special == quitSpecial }

// question is what the open question says.
func question(m *Model) string {
	a := m.ask()
	return a.Title + "\n" + strings.Join(a.Say, "\n")
}

// Quitting with nothing going on asks nothing. While something is being done
// it asks, from wherever it's pressed, and Cancel goes back to what was open.
func TestQuitAsksWhileSomethingIsDone(t *testing.T) {
	ctrlC := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	for _, wide := range []int{130, 50} {
		m, _ := jobModel(t)
		m.width, m.height = wide, 50
		if m.quit() == nil || m.modal != nil {
			t.Fatal("quitting with nothing going on asks")
		}
		m.runFix(restartWorker())
		m.modal = nil
		if press(m, "q"); !asksToQuit(m) {
			t.Fatalf("at %d wide, q doesn't ask", wide)
		}
		m.View()
		arrow(m, "esc")
		if m.modal != nil {
			t.Fatal("Cancel doesn't go back to the page")
		}

		m.modal = &modal{key: "ctr:worker"}
		m.handleKey(ctrlC)
		if !asksToQuit(m) {
			t.Fatal("ctrl+c doesn't ask")
		}
		m.View()
		arrow(m, "esc")
		if m.modal == nil || m.modal.key != "ctr:worker" || m.modal.stage != stageView {
			t.Fatalf("Cancel doesn't go back to the details: %+v", m.modal)
		}

		// Over another question, which is still there after.
		m.chooseFix(health.Fix{Label: "Stop", Op: "docker.stop", Args: map[string]string{"container": "worker"}, Danger: true})
		m.handleKey(ctrlC)
		if !asksToQuit(m) {
			t.Fatal("ctrl+c doesn't ask over another question")
		}
		m.View()
		arrow(m, "esc")
		if !asks(m) || m.modal.fix.Op != "docker.stop" {
			t.Fatalf("Cancel closed the question under it too: %+v", m.modal)
		}

		// Again, or with the answer, it quits.
		m.handleKey(ctrlC)
		if m.handleKey(ctrlC) == nil {
			t.Error("ctrl+c a second time doesn't quit")
		}
		if m.answer(design.Yes) == nil {
			t.Error("answering it doesn't quit")
		}
	}
}

// It says what becomes of what's being done.
func TestQuitSaysWhatHappens(t *testing.T) {
	m, _ := jobModel(t)
	m.runFix(restartWorker())
	j := m.running()
	on := func(steps []*jobStep, at int) string {
		j.mu.Lock()
		for i, s := range steps {
			s.state = stepWaiting
			if i < at {
				s.state = stepDone
			}
			if i == at {
				s.state = stepNow
			}
		}
		j.steps = steps
		j.mu.Unlock()
		m.modal = nil
		m.quit()
		return question(m)
	}
	want := func(when, got string, all ...string) {
		t.Helper()
		for _, w := range all {
			if !strings.Contains(got, w) {
				t.Errorf("%s it doesn't say %q:\n%s", when, w, got)
			}
		}
	}
	works := &jobStep{name: "See that it works", check: true}
	backup, update := &jobStep{name: "Back up", op: "backup.create"}, &jobStep{name: "Update", op: "compose.update"}
	want("on its only step,", on([]*jobStep{update, works}, 0), "Quit?", "Restart worker isn't done yet", "finishes by itself")
	want("with more to come,", on([]*jobStep{backup, update, works}, 0), "“Back up” finishes by itself", "doesn't run: Update.")
	want("while it's checked,", on([]*jobStep{update, works}, 1), "Restart worker is done")
	want("for work in opsie itself,", on([]*jobStep{{name: "Copy off this server"}}, 0), "it stops where it is")
	m.modal = nil
	m.runFix(restartWorker())
	m.runFix(restartWorker())
	want("with more behind it,", on([]*jobStep{update, works}, 0), "The 2 actions waiting behind it don't run")
	// It goes on while the question is open.
	m.jobs = nil
	want("once it's done,", question(m), "is done")
}

// Updating opsie waits for what's being done, as it starts again after.
func TestUpdateWaitsForAJob(t *testing.T) {
	m, _ := jobModel(t)
	m.runFix(restartWorker())
	m.runFix(health.Fix{Label: "Update", Special: "update"})
	if !strings.Contains(m.flash.text, "Restart worker") {
		t.Errorf("flash %q", m.flash.text)
	}
}

// Each step tells the helper what it's part of, which is all that's needed to
// show it as that again.
func TestStepsSayWhatTheyArePartOf(t *testing.T) {
	m, f := jobModel(t)
	m.runFix(restartWorker())
	j := m.running()
	j.back, j.backTo = "busybox=sha256:"+strings.Repeat("a", 64), "1.36"
	first := j.steps[0].do
	var got priv.Job
	j.steps[0].do = func(ctx context.Context, j *job) error {
		j.mu.Lock()
		got = j.partOf(0)
		j.mu.Unlock()
		return first(ctx, j)
	}
	finishJob(t, m)
	if got.Title != "Restart worker" || got.Op != "docker.restart" || got.At != 0 || len(got.Steps) != 1 || got.Back != j.back || len(got.Keys) == 0 {
		t.Errorf("%+v", got)
	}
	if len(f.asked()) == 0 {
		t.Error("nothing was asked")
	}
}

func leftUpdate(m *Model) priv.Left {
	at := time.Now().Add(-time.Hour)
	return priv.Left{ID: "7-1", Op: "backup.create", Args: map[string]string{"project": "chores"}, Started: at, Ended: at.Add(5 * time.Minute),
		Data: json.RawMessage(`{"project":"chores"}`),
		Job: &priv.Job{Title: "Update worker", Done: "Updated worker", Label: "Update", Op: "compose.update", Args: map[string]string{"project": "chores"},
			Keys: []string{"ctr:worker"}, Steps: []string{"Download", "Back up", "Update"}, At: 1}}
}

// What the last opsie left to finish shows as the job it was, once it's asked
// about, without getting in the way of what you're doing.
func TestLeftJobIsPickedUp(t *testing.T) {
	m, f := jobModel(t)
	l := leftUpdate(m)
	f.answers = map[string]any{"actions.left": []priv.Left{l}}
	msg, ok := m.loadLeft()().(leftMsg)
	if !ok || len(msg) != 1 {
		t.Fatalf("got %+v", msg)
	}
	if m.loadLeft() != nil {
		t.Error("it's asked a second time")
	}
	// A question that's open stays open.
	m.modal = &modal{key: "ctr:worker", stage: stageConfirm, fix: restartWorker()}
	m.takeLeft(msg)
	if m.modal == nil || m.modal.stage != stageConfirm {
		t.Error("the open question was closed")
	}
	m.modal = nil
	j := m.running()
	if j == nil || j.title != "Update worker" || !j.started.Equal(l.Started) {
		t.Fatalf("%+v", j)
	}
	if body := bodyOf(m, "ctr:worker"); !strings.Contains(body, "Update worker") {
		t.Errorf("its details don't show it:\n%s", body)
	}
	finishJob(t, m)
	if j.state != runStopped || j.steps[0].state != stepDone || j.steps[1].state != stepDone || j.steps[2].state != stepSkipped {
		t.Errorf("state %v, steps %v %v %v", j.state, j.steps[0].state, j.steps[1].state, j.steps[2].state)
	}
	if !j.ended.Equal(l.Ended) || j.steps[1].ended.Sub(j.steps[1].started) != 5*time.Minute {
		t.Errorf("it says it ended at %v; want %v", j.ended, l.Ended)
	}
	for where, body := range map[string]string{"its details": bodyOf(m, "ctr:worker"), "its run": bodyOf(m, runKey(j.id))} {
		if !strings.Contains(body, "as opsie was closed") || strings.Contains(body, "as asked") {
			t.Errorf("%s don't say why it stopped:\n%s", where, body)
		}
	}
	if got := f.asked(); len(got) != 2 || got[1] != "actions.left" {
		t.Errorf("asked %v; want nothing done again", got)
	}
	log := audit.Read(m.env.Paths.AuditLog(), 5)
	if len(log) != 1 || log[0].Action != "backup.create" || log[0].Result != "ok" || !log[0].Time.Equal(l.Ended) {
		t.Errorf("audit log %+v", log)
	}
}

// How it went is told: that it failed, and that it can be tried again.
func TestLeftJobThatFailed(t *testing.T) {
	m, f := jobModel(t)
	l := leftUpdate(m)
	l.Err, l.Data = "no space left on device", nil
	f.answers = map[string]any{"actions.left": []priv.Left{l}}
	m.takeLeft([]priv.Left{l})
	j := m.running()
	finishJob(t, m)
	d := m.detailFor("ctr:worker")
	if j.state != runFailed || !strings.Contains(bodyText(d), "no space left on device") {
		t.Errorf("state %v:\n%s", j.state, bodyText(d))
	}
	if !strings.Contains(strings.Join(fixLabels(d), "|"), "Retry") {
		t.Errorf("it can't be tried again: %v", fixLabels(d))
	}
	if log := audit.Read(m.env.Paths.AuditLog(), 5); len(log) != 1 || log[0].Result != "failed" || log[0].Error == "" {
		t.Errorf("audit log %+v", log)
	}
}

// One without the job it was part of, or whose key wasn't kept, is told too,
// but can't be done again from here.
func TestLeftJobThatCannotBeRetried(t *testing.T) {
	m, f := jobModel(t)
	bare := priv.Left{ID: "8-1", Op: "docker.restart", Args: map[string]string{"container": "worker"}, Started: time.Now(), Ended: time.Now(), Err: "boom"}
	key := leftUpdate(m)
	key.Err, key.Job.Args = "boom", map[string]string{"project": "chores", "identity": "(hidden)"}
	for name, l := range map[string]priv.Left{"without its job": bare, "without its key": key} {
		m.jobs, m.held = nil, nil
		f.answers = map[string]any{"actions.left": []priv.Left{l}}
		m.takeLeft([]priv.Left{l})
		if j := m.running(); j == nil || j.title == "" {
			t.Fatalf("%s: %+v", name, j)
		}
		finishJob(t, m)
		if labels := strings.Join(fixLabels(m.detailFor("ctr:worker")), "|"); strings.Contains(labels, "Retry") {
			t.Errorf("%s it can be tried again: %s", name, labels)
		}
	}
}

// Two dashboards may wait for the same one: it's written down once.
func TestLeftJobIsWrittenDownOnce(t *testing.T) {
	m, f := jobModel(t)
	l := leftUpdate(m)
	l.Told = time.Now()
	f.answers = map[string]any{"actions.left": []priv.Left{l}}
	m.takeLeft([]priv.Left{l})
	j := m.running()
	finishJob(t, m)
	if j.state != runStopped {
		t.Errorf("state %v", j.state)
	}
	if log := audit.Read(m.env.Paths.AuditLog(), 5); len(log) != 0 {
		t.Errorf("audit log %+v", log)
	}
	if _, err := os.Stat(m.runsFile()); err == nil {
		t.Error("its run is written down again")
	}
}

// Docker's disk use that couldn't be measured isn't asked for again right
// away: it's the slowest thing there is to ask.
func TestFailedMeasuringWaits(t *testing.T) {
	m, _ := jobModel(t)
	m.dock.dfAt = time.Time{}
	m.dfUpdated(dfMsg{err: context.DeadlineExceeded})
	if time.Since(m.dock.dfAt) > time.Second || m.dock.dfBusy {
		t.Error("a failure is tried again at once")
	}
}
