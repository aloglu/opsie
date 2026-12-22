package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// finishJob runs the job that's running to its end, here, and takes its
// end as the model would.
func finishJob(t *testing.T, m *Model) {
	t.Helper()
	j := m.running()
	if j == nil {
		t.Fatal("no job is running")
	}
	msg := m.work(j)().(jobDoneMsg)
	m.jobDone(msg.j)
}

// fakeHelper stands in for the admin helper: it notes what it's asked,
// fails the operations it's told to, and lists the containers it has.
type fakeHelper struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]error
	list  []priv.Container
	// answers are what an operation gives back.
	answers map[string]any
}

func (f *fakeHelper) Alive() bool { return true }

func (f *fakeHelper) Call(ctx context.Context, op string, args map[string]string, out any) error {
	f.mu.Lock()
	f.calls = append(f.calls, op)
	err := f.fail[op]
	list := f.list
	answer, answered := f.answers[op]
	f.mu.Unlock()
	if err != nil {
		return err
	}
	if op == "docker.list" {
		answer, answered = list, true
	}
	if answered && out != nil {
		b, _ := json.Marshal(answer)
		return json.Unmarshal(b, out)
	}
	return nil
}

func (f *fakeHelper) asked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// jobModel is a test model with a stand-in helper and a container of its
// own that no site goes to, so its checks stay in the test.
func jobModel(t *testing.T) (*Model, *fakeHelper) {
	t.Helper()
	m := testModel(t)
	worker := priv.Container{Name: "worker", State: "running", Image: "busybox", Project: "chores", Service: "worker"}
	m.facts.Containers = append(m.facts.Containers, worker)
	f := &fakeHelper{fail: map[string]error{}, list: []priv.Container{worker}}
	m.fakeAdmin = f
	return m, f
}

func restartWorker() health.Fix {
	return health.Fix{Label: "Restart", Op: "docker.restart", Args: map[string]string{"container": "worker"}, Done: "Restarted worker"}
}

func bodyOf(m *Model, key string) string {
	return bodyText(m.detailFor(key))
}

func fixLabels(d detail) []string {
	var l []string
	for _, f := range d.fixes {
		l = append(l, f.Label)
	}
	return l
}

// An action runs as a job, on its own screen: its steps, what it's on, and
// what it found. Closing that leaves it running, and the bar has it until how
// it went was seen.
func TestActionRunsAsAJob(t *testing.T) {
	m, f := jobModel(t)
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	j := m.running()
	if j == nil || j.title != "Restart worker" {
		t.Fatalf("no job, or the wrong one: %+v", j)
	}
	if m.shownJob() != j || m.jobBar() != nil {
		t.Fatal("its screen isn't open, or the bar shows it too")
	}
	finishStep := func(at int) { // as far as the screen can tell
		j.mu.Lock()
		j.steps[at].state, j.steps[at].started = stepNow, time.Now()
		j.mu.Unlock()
	}
	finishStep(0)
	for _, want := range []string{"Restarting worker", "step 1 of 2", "1 Restart docker restart worker", "2 See that it works", "[esc] Close", "[s] Stop after this step"} {
		if text := actText(m); !strings.Contains(text, want) {
			t.Errorf("its screen doesn't say %q:\n%s", want, text)
		}
	}

	// Esc leaves it running, and the bar has it.
	arrow(m, "esc")
	if m.modal != nil || m.running() != j {
		t.Fatal("closing its screen stopped it, or didn't close it")
	}
	if b := m.jobBar(); b == nil || b.Title != "Restarting worker" || b.Say != "1 of 2 · Restart" || b.Key != barKey || b.Stage != design.Going {
		t.Errorf("the bar while it runs: %+v", b)
	}
	j.steps[0].state, j.steps[0].started = stepWaiting, time.Time{}
	finishJob(t, m)
	if j.state != runDone || j.result != "running" {
		t.Fatalf("state %v, result %q", j.state, j.result)
	}
	if got := f.asked(); len(got) < 2 || got[0] != "docker.restart" || got[1] != "docker.list" {
		t.Errorf("asked the helper %v; want the restart, then a look that it runs", got)
	}
	if b := m.jobBar(); b == nil || b.Title != "Restarted worker" || b.Say != "running" || b.Stage != design.Over || b.Level != design.Calm {
		t.Errorf("the bar after it's done, unseen: %+v", b)
	}

	// The bar opens it, from any page, and then it's been seen.
	m.switchTab(tabSecurity)
	press(m, barKey)
	if m.shownJob() != j || m.jobBar() != nil {
		t.Fatalf("%s doesn't open what's in the bar: %+v", barKey, m.modal)
	}
	for _, want := range []string{"Restarted worker", "2 See that it works running", "> worker is running", "[esc] Close", "[l] Logs"} {
		if text := actText(m); !strings.Contains(text, want) {
			t.Errorf("its screen doesn't say %q once it's done:\n%s", want, text)
		}
	}
	arrow(m, "esc")
	if m.modal != nil || m.jobBar() != nil || m.tab != tabSecurity {
		t.Error("closing it doesn't go back to the page, without the bar")
	}

	// The details of what it was done to say so too.
	if body := bodyOf(m, "ctr:worker"); !strings.Contains(body, "✓ Running.") || !strings.Contains(body, "Last action Restarted worker") || strings.Count(body, "Restarted") != 1 {
		t.Errorf("the details don't say it works:\n%s", body)
	}
}

// Closing the screen of a job that's done goes back to where it was asked
// for: the details, or the page.
func TestClosingAnActionGoesBack(t *testing.T) {
	for _, direct := range []bool{false, true} {
		m, _ := jobModel(t)
		m.modal = &modal{key: "ctr:worker", direct: direct}
		m.runFix(restartWorker())
		finishJob(t, m)
		choose(t, m, "Close")
		if open := m.modal != nil && m.modal.stage == stageView && m.modal.key == "ctr:worker"; open == direct {
			t.Errorf("asked for from the page: %v; now it's %+v", direct, m.modal)
		}
	}
}

// What's being done to something is what opening it shows, and so is how that
// went, until it's been seen.
func TestOpeningShowsTheAction(t *testing.T) {
	m, _ := jobModel(t)
	m.runFix(restartWorker())
	j := m.running()
	open := func() { m.modal = nil; m.openLink("ctr:worker") }
	if open(); m.shownJob() != j {
		t.Error("it's running, and its details open")
	}
	m.modal = nil
	finishJob(t, m)
	if open(); m.shownJob() != j {
		t.Error("how it went wasn't seen, and its details open")
	}
	if open(); m.shownJob() != nil {
		t.Error("how it went was seen, and shows again")
	}
	// Its steps are still one key away: a fact opens them.
	facts := m.detailFor("ctr:worker").body.facts
	if len(facts) == 0 || facts[0].ID != runKey(j.id) {
		t.Fatalf("no fact opens it: %+v", facts)
	}
	if m.openLink(facts[0].ID); m.shownJob() != j {
		t.Error("the fact doesn't open it")
	}
	if arrow(m, "esc"); m.modal == nil || m.modal.key != "ctr:worker" || m.modal.stage != stageView {
		t.Errorf("closing it doesn't go back to the details: %+v", m.modal)
	}
}

// A second action waits its turn, and says so.
func TestSecondActionQueues(t *testing.T) {
	m, f := jobModel(t)
	m.runFix(restartWorker())
	first := m.running()
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(health.Fix{Label: "Stop", Op: "docker.stop", Args: map[string]string{"container": "worker"}})
	if len(m.jobs) != 2 || m.jobs[1].state != runQueued {
		t.Fatalf("the second isn't waiting: %d jobs", len(m.jobs))
	}
	if text := actText(m); m.shownJob() != m.jobs[1] || !strings.Contains(text, "starts when this is done: restart worker") || !strings.Contains(text, "[x] Discard") {
		t.Errorf("its screen doesn't say it waits:\n%s", text)
	}
	if b := m.jobBar(); b == nil || b.Title != "Restarting worker" || b.Wait != "1 waiting" {
		t.Errorf("the bar: %+v", b)
	}
	press(m, barKey)
	if text := actText(m); m.shownJob() != first || !strings.Contains(text, "next: Stop worker") {
		t.Errorf("the first doesn't say what's next:\n%s", text)
	}
	finishJob(t, m)
	if first.state != runDone || m.running() != m.jobs[1] {
		t.Fatal("the second didn't start when the first was done")
	}
	f.mu.Lock()
	f.list = []priv.Container{{Name: "worker", State: "exited", Project: "chores"}}
	f.mu.Unlock()
	finishJob(t, m)
	if s := m.jobs[1]; s.state != runDone || s.result != "stopped" {
		t.Errorf("stop: state %v, result %q", s.state, s.result)
	}

	// One that waits can be taken back.
	m.modal = nil
	m.runFix(restartWorker())
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	choose(t, m, "Discard")
	if len(m.jobs) != 3 || m.modal == nil || m.modal.stage != stageView {
		t.Errorf("it's still there, or its screen is: %d jobs, %+v", len(m.jobs), m.modal)
	}
}

// A failure stops there: what was waiting is held back, the screen says what
// broke, and offers to go back, try again, or go on.
func TestFailureHoldsTheRest(t *testing.T) {
	m, f := jobModel(t)
	f.fail["docker.restart"] = errors.New("Error response from daemon: boom")
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	m.runFix(health.Fix{Label: "Restart", Op: "docker.restart", Args: map[string]string{"container": "web"}})
	failed := m.running()
	failed.back, failed.backTo = "busybox=sha256:"+strings.Repeat("a", 64), "1.36"
	m.closeModal()
	finishJob(t, m)
	// Not seen yet: the bar says so until it is.
	if b := m.jobBar(); b == nil || b.Title != "Couldn't restart worker" || b.Level != design.Bad || b.Wait != "1 held back" || !strings.HasPrefix(b.Say, "failed at step 1 of 2") {
		t.Errorf("the bar: %+v", b)
	}
	if failed.state != runFailed || m.jobs[1].state != runHeld {
		t.Fatalf("states %v, %v; want failed, held", failed.state, m.jobs[1].state)
	}
	if m.running() != nil {
		t.Fatal("a job runs after a failure")
	}
	press(m, barKey)
	text := actText(m)
	for _, want := range []string{"Couldn't restart worker", "1 Restart Error response from daemon: boom", "next: Restart web held back",
		"[c] Roll back · to 1.36, which ran before suggested", "[t] Retry · from the start", "[n] Continue · with the one that waits", "[x] Discard rest"} {
		if !strings.Contains(text, want) {
			t.Errorf("the screen doesn't say %q:\n%s", want, text)
		}
	}
	// It stays in the bar while it holds something back.
	arrow(m, "esc")
	if m.modal != nil || m.jobBar() == nil {
		t.Error("with an action held back the bar is gone")
	}
	d := m.detailFor("ctr:worker")
	for _, want := range []string{"boom", "held back: the action before it failed"} {
		if body := bodyText(d); !strings.Contains(body, want) {
			t.Errorf("the details don't say %q:\n%s", want, body)
		}
	}
	labels := strings.Join(fixLabels(d), " | ")
	for _, want := range []string{"Roll back", "Retry", "Continue", "Discard rest"} {
		if !strings.Contains(labels, want) {
			t.Errorf("no %q among %s", want, labels)
		}
	}

	// Trying again runs now, though the rest are held.
	delete(f.fail, "docker.restart")
	press(m, barKey)
	choose(t, m, "Retry")
	again := m.running()
	if again == nil || again == failed || again.title != "Restart worker" || m.shownJob() != again {
		t.Fatalf("trying again didn't run, or show: %+v", again)
	}
	finishJob(t, m)
	if m.jobs[1].state != runHeld {
		t.Error("trying again let the held ones go")
	}
	choose(t, m, "Continue")
	if m.running() != m.jobs[1] || m.shownJob() != m.jobs[1] {
		t.Error("going on didn't start the held one, or show it")
	}
}

// Trying again goes on from the step that failed: what worked isn't done
// twice, and a check that failed means doing what it checked.
func TestRetryGoesOnFromTheStep(t *testing.T) {
	update := func() health.Fix {
		return health.Fix{Label: "Update", Op: "compose.update", Args: map[string]string{"project": "chores", "mode": "pull", withBackup: "1"}, Danger: true}
	}
	for fails, want := range map[string]int{"backup.create": 0, "compose.update": 1, "docker.list": 2} {
		m, f := jobModel(t)
		m.facts.Containers[len(m.facts.Containers)-1].ImageID = "sha256:" + strings.Repeat("a", 64)
		f.fail[fails] = errors.New("boom")
		m.modal = &modal{key: "proj:chores"}
		m.runFix(update())
		j := m.running()
		if fails == "docker.list" {
			// The check fails, as it does when time is up.
			j.steps[3].do = func(context.Context, *job) error { return errors.New("worker isn't running") }
		}
		finishJob(t, m)
		if j.state != runFailed || j.againFrom() != want {
			t.Fatalf("%s: state %v, from %d; want %d", fails, j.state, j.againFrom(), want)
		}
		// Going back is only offered once there's something to go back from.
		if back := strings.Contains(actText(m), "Roll back"); back != (want == 2) {
			t.Errorf("%s: going back is offered: %v", fails, back)
		}
		if want > 0 && !strings.Contains(actText(m), fmt.Sprintf("Retry · from step %d", want+1)) {
			t.Errorf("%s: it doesn't say where it starts:\n%s", fails, actText(m))
		}
		delete(f.fail, fails)
		m.facts.Containers = nil // what ran before isn't known any more
		choose(t, m, "Retry")
		again := m.running()
		if again.back != j.back || again.back == "" {
			t.Errorf("%s: it forgot what ran before", fails)
		}
		for i, s := range again.steps {
			if (s.state == stepDone) != (i < want) {
				t.Errorf("%s: step %d is %v", fails, i+1, s.state)
			}
		}
	}
}

// A letter doesn't choose anything right after another key, so that one held
// down or pressed twice doesn't both ask and answer. What's lit can be
// chosen at any time: it was seen.
func TestLettersNeedCalm(t *testing.T) {
	m, _ := jobModel(t)
	m.width, m.height = 120, 40
	m.modal = &modal{key: "ctr:worker"}
	restart := func() bool { return len(m.jobs) > 0 }
	m.pressed()
	m.chooseFix(askFirst(restartWorker(), "worker"))
	if !asks(m) {
		t.Fatalf("it doesn't ask: %+v", m.modal)
	}
	if press(m, "rrr"); restart() || !asks(m) {
		t.Fatal("r held down restarts it")
	}
	// Nor does a second click where the button was.
	if m.tapped(design.Target{Do: design.Choose, ID: "r"}); restart() {
		t.Fatal("a double click restarts it")
	}
	m.pressedAt = time.Now().Add(-calmAfter)
	if press(m, "r"); !restart() {
		t.Error("r restarts nothing after a pause")
	}

	m, _ = jobModel(t)
	m.width, m.height = 120, 40
	m.modal = &modal{key: "ctr:worker"}
	m.pressed()
	m.chooseFix(askFirst(restartWorker(), "worker"))
	arrow(m, "down")
	if arrow(m, "enter"); !restart() {
		t.Error("⏎ on what's lit waits")
	}
}

// When things change under an open screen, what's lit is harmless again.
func TestWhatIsLitStartsOver(t *testing.T) {
	m, f := jobModel(t)
	m.width, m.height = 120, 40
	f.fail["docker.restart"] = errors.New("boom")
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	m.act()
	if arrow(m, "down"); m.act().Picked != 1 {
		t.Fatal("↓ doesn't light the next")
	}
	finishJob(t, m)
	if a := m.act(); a.Picked != 0 || a.Choices[0].Label != "Close" {
		t.Errorf("%q is lit once it failed", a.Choices[a.Picked].Label)
	}
}

// The tile of an app says what's being done to it, and how that went until
// it's been seen.
func TestTileSaysWhatIsDone(t *testing.T) {
	m, f := jobModel(t)
	m.width, m.height = 130, 40
	now := func() *design.Bar {
		m.made = nil
		for _, l := range m.listTiles() {
			if l.ID == "proj:chores" {
				return l.Now
			}
		}
		t.Fatal("no tile")
		return nil
	}
	if now() != nil {
		t.Error("nothing is done, and the tile says so")
	}
	f.fail["docker.restart"] = errors.New("boom")
	m.runFix(restartWorker()) // one of its containers
	m.running().steps[0].state = stepNow
	if b := now(); b == nil || b.Title != "restarting" || b.Say != "1 of 2" {
		t.Errorf("while it runs: %+v", b)
	}
	m.running().steps[0].state = stepWaiting
	finishJob(t, m)
	if b := now(); b == nil || b.Title != "failed" || b.Level != design.Bad {
		t.Errorf("once it failed: %+v", b)
	}
	if press(m, barKey); now() != nil {
		t.Error("it was seen, and the tile still says it")
	}
}

func idOf(j *job) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return runKey(j.id)[len("run:"):]
}

// Asked to stop, it stops after the step it's on.
func TestStopAfterThisStep(t *testing.T) {
	m, _ := jobModel(t)
	m.runFix(restartWorker())
	j := m.running()
	m.runFix(health.Fix{Special: "job:stop:" + idOf(j)})
	finishJob(t, m)
	if j.state != runStopped || j.steps[0].state != stepDone || j.steps[1].state != stepSkipped {
		t.Errorf("state %v, steps %v %v", j.state, j.steps[0].state, j.steps[1].state)
	}
}

// What the work prints shows as it does, and then what the check found.
func TestJobShowsWhatItPrints(t *testing.T) {
	m, _ := jobModel(t)
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	j := m.running()
	j.steps[0].do = func(ctx context.Context, j *job) error {
		j.print("Pulling worker")
		j.print("layer 3: Downloading 12MB/40MB")
		if text := actText(m); !strings.Contains(text, "> Pulling worker") || !strings.Contains(text, "> layer 3: Downloading 12MB/40MB") {
			t.Errorf("what it printed isn't shown:\n%s", text)
		}
		return nil
	}
	finishJob(t, m)
	if len(j.out) != 3 || j.out[2] != "worker is running" {
		t.Errorf("kept %q", j.out)
	}
}

// Every job is kept as a run: it's among the events, opens to its steps,
// and is read back by a new session.
func TestRunsAreKept(t *testing.T) {
	m, _ := jobModel(t)
	m.runFix(restartWorker())
	j := m.running()
	finishJob(t, m)
	b, err := os.ReadFile(m.runsFile())
	if err != nil || !strings.Contains(string(b), `"title":"Restart worker"`) {
		t.Fatalf("runs file %q, %v", b, err)
	}
	key := runKey(j.id)

	fresh := testModel(t)
	fresh.env, fresh.runs, fresh.runsRead, fresh.now = m.env, nil, false, time.Now()
	r, ok := fresh.runNamed(key[len("run:"):])
	if !ok || r.Title != "Restart worker" || len(r.Steps) != 2 {
		t.Fatalf("read back %+v, %v", r, ok)
	}
	fresh.modal = nil
	fresh.openLink(key)
	text := actText(fresh)
	for _, want := range []string{"Restarted worker", "1 Restart", "2 See that it works running", "> worker is running", j.ended.Local().Format("Mon 2 Jan 15:04"), "[esc] Close"} {
		if !strings.Contains(text, want) {
			t.Errorf("its run doesn't show %q:\n%s", want, text)
		}
	}
	// It only shows: nothing is done again from a record.
	if n := len(fresh.choices()); n > 3 || strings.Contains(text, "Retry") {
		t.Errorf("it can be done again:\n%s", text)
	}
	if arrow(fresh, "esc"); fresh.modal != nil {
		t.Error("it doesn't close")
	}
	found := false
	for _, e := range fresh.events() {
		if e.run == j.id {
			found = true
		}
	}
	if !found {
		t.Error("the run isn't among the events")
	}
}

// What does away with its subject leaves its own screen open, and closing that
// doesn't go to something that's gone.
func TestRemovingShowsItsRun(t *testing.T) {
	m, _ := jobModel(t)
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(health.Fix{Label: "Remove", Op: "docker.remove", Args: map[string]string{"container": "worker"}})
	j := m.running()
	finishJob(t, m)
	if m.shownJob() != j {
		t.Errorf("modal %+v; want its screen", m.modal)
	}
	if arrow(m, "esc"); m.modal != nil {
		t.Errorf("closing it opens %s", m.modal.key)
	}
}

// Every action that asks the helper goes through a job: no other code
// runs a helper operation from the dashboard, or shows its own running
// stage for one.
func TestEveryActionIsAJob(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	// What reads, and isn't done to anything, may still ask on its own.
	allowed := map[string]bool{"jobs.go": true}
	runRe := regexp.MustCompile(`\.Run\(ctx|runner\(\)\.Run\(|ops\.Runner\{`)
	stageRe := regexp.MustCompile(`stage\s*=\s*stageRunning`)
	reads := map[string]bool{"checkVersion": true, "runSpeedTest": true}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || allowed[name] {
			continue
		}
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fn := ""
		for i, line := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(line, "func ") {
				fn = funcName(line)
			}
			if runRe.MatchString(line) && !reads[fn] {
				t.Errorf("%s:%d (%s) runs a helper operation outside a job: %s", name, i+1, fn, strings.TrimSpace(line))
			}
			if stageRe.MatchString(line) && !reads[fn] {
				t.Errorf("%s:%d (%s) shows its own running stage; actions run as jobs", name, i+1, fn)
			}
		}
	}
}

func funcName(line string) string {
	line = strings.TrimPrefix(line, "func ")
	if strings.HasPrefix(line, "(") {
		if i := strings.Index(line, ") "); i >= 0 {
			line = line[i+2:]
		}
	}
	if i := strings.IndexAny(line, "(["); i >= 0 {
		line = line[:i]
	}
	return line
}

// What a job did is said once, in its details, in the action's own
// words, and its record keeps them.
func TestJobSaysItOnce(t *testing.T) {
	m, f := jobModel(t)
	f.answers = map[string]any{"docker.prune": uint64(3 << 30)}
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(health.Fix{Label: "Clean up", Op: "docker.prune", Done: "Cleaned up"})
	m.flash = flash{}
	finishJob(t, m)
	if m.flash.text != "" {
		t.Errorf("it's flashed too: %q", m.flash.text)
	}
	m.runs, m.runsRead = nil, false
	m.loadRuns()
	if len(m.runs) != 1 || !strings.HasPrefix(m.runs[0].Done, "Freed ") {
		t.Errorf("its record says %+v; want what it freed", m.runs)
	}
}
