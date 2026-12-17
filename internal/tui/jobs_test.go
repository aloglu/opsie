package tui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/charmbracelet/x/ansi"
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
	return ansi.Strip(strings.Join(m.detailFor(key, 70).body, "\n"))
}

func fixLabels(d detail) []string {
	var l []string
	for _, f := range d.fixes {
		l = append(l, f.Label)
	}
	return l
}

// An action runs as a job: its detail view stays open on it, it's
// checked when it's done, and it says so in its view and the header
// until that view is seen.
func TestActionRunsAsAJob(t *testing.T) {
	m, f := jobModel(t)
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(restartWorker())
	j := m.running()
	if j == nil || j.title != "Restart worker" {
		t.Fatalf("no job, or the wrong one: %+v", j)
	}
	if m.modal == nil || m.modal.key != "ctr:worker" {
		t.Fatal("the detail view it ran from closed")
	}
	if body := bodyOf(m, "ctr:worker"); !strings.Contains(body, "Restart worker") || !strings.Contains(body, "1 of 2") {
		t.Errorf("its view doesn't show it running:\n%s", body)
	}
	if badge, _ := m.jobBadge(); !strings.Contains(ansi.Strip(badge), "◷ Restart worker") {
		t.Errorf("header badge while it runs: %q", ansi.Strip(badge))
	}

	// Esc leaves it running.
	m.closeModal()
	if m.running() != j {
		t.Fatal("closing its view stopped it")
	}
	finishJob(t, m)
	if j.state != runDone || j.result != "running" {
		t.Fatalf("state %v, result %q", j.state, j.result)
	}
	if got := f.asked(); len(got) < 2 || got[0] != "docker.restart" || got[1] != "docker.list" {
		t.Errorf("asked the helper %v; want the restart, then a look that it runs", got)
	}
	badge, open := m.jobBadge()
	if !strings.Contains(ansi.Strip(badge), "✓ Restarted worker") || open == nil {
		t.Errorf("header badge after it's done, unseen: %q", ansi.Strip(badge))
	}
	if body := bodyOf(m, "ctr:worker"); !strings.Contains(body, "Restarted worker, and it works: running") {
		t.Errorf("its view doesn't say it works:\n%s", body)
	}
	if badge, _ := m.jobBadge(); badge != "" {
		t.Errorf("the badge stays once its view is seen: %q", ansi.Strip(badge))
	}
}

// A second action waits its turn, and says so.
func TestSecondActionQueues(t *testing.T) {
	m, f := jobModel(t)
	m.runFix(restartWorker())
	first := m.running()
	m.runFix(health.Fix{Label: "Stop", Op: "docker.stop", Args: map[string]string{"container": "worker"}})
	if !strings.Contains(m.flash.text, "Stop worker: after Restart worker is done") {
		t.Errorf("flash %+v", m.flash)
	}
	if len(m.jobs) != 2 || m.jobs[1].state != runQueued {
		t.Fatalf("the second isn't waiting: %d jobs", len(m.jobs))
	}
	if body := bodyOf(m, "ctr:worker"); !strings.Contains(body, "Next") || !strings.Contains(body, "starts when this is done") {
		t.Errorf("the view doesn't say what's next:\n%s", body)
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
}

// A failure stops there: what was waiting is held, the view says what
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
	// Not seen yet: the header says so until it is.
	if badge, _ := m.jobBadge(); !strings.Contains(ansi.Strip(badge), "✗ Restart worker: failed") {
		t.Errorf("badge %q", ansi.Strip(badge))
	}
	if failed.state != runFailed || m.jobs[1].state != runHeld {
		t.Fatalf("states %v, %v; want failed, held", failed.state, m.jobs[1].state)
	}
	if m.running() != nil {
		t.Fatal("a job runs after a failure")
	}
	d := m.detailFor("ctr:worker", 70)
	body := ansi.Strip(strings.Join(d.body, "\n"))
	for _, want := range []string{"failed at 1 of 2", "boom", "held: the job before it failed"} {
		if !strings.Contains(body, want) {
			t.Errorf("the view doesn't say %q:\n%s", want, body)
		}
	}
	labels := strings.Join(fixLabels(d), " | ")
	for _, want := range []string{"Go back to 1.36", "Try again", "Go on with the rest", "Drop the rest"} {
		if !strings.Contains(labels, want) {
			t.Errorf("no %q among %s", want, labels)
		}
	}

	// Trying again runs now, though the rest are held.
	delete(f.fail, "docker.restart")
	m.runFix(health.Fix{Special: "job:retry:" + idOf(failed)})
	again := m.running()
	if again == nil || again == failed || again.title != "Restart worker" {
		t.Fatalf("trying again didn't run: %+v", again)
	}
	finishJob(t, m)
	if m.jobs[1].state != runHeld {
		t.Error("trying again let the held ones go")
	}
	m.runFix(health.Fix{Special: "job:resume"})
	if m.running() != m.jobs[1] {
		t.Error("going on didn't start the held one")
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

// What the work prints shows under the step it's on.
func TestJobShowsWhatItPrints(t *testing.T) {
	m, _ := jobModel(t)
	m.runFix(restartWorker())
	j := m.running()
	j.steps[0].do = func(ctx context.Context, j *job) error {
		j.print("Pulling worker")
		j.print("layer 3: Downloading 12MB/40MB")
		if body := bodyOf(m, "ctr:worker"); !strings.Contains(body, "layer 3: Downloading 12MB/40MB") {
			t.Errorf("the last line it printed isn't shown:\n%s", body)
		}
		return nil
	}
	finishJob(t, m)
	if len(j.out) != 2 {
		t.Errorf("kept %d lines; want 2", len(j.out))
	}
}

// Every job is kept as a run: it's on What happened, opens to its steps,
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
	body := bodyOf(fresh, key)
	for _, want := range []string{"Restart", "See that it works", "running"} {
		if !strings.Contains(body, want) {
			t.Errorf("its run doesn't show %q:\n%s", want, body)
		}
	}
	found := false
	for _, e := range fresh.events() {
		if e.run == j.id {
			found = true
		}
	}
	if !found {
		t.Error("the run isn't on What happened")
	}
}

// What does away with its subject leaves the view on its run, not on
// something that's gone.
func TestRemovingShowsItsRun(t *testing.T) {
	m, _ := jobModel(t)
	m.modal = &modal{key: "ctr:worker"}
	m.runFix(health.Fix{Label: "Remove", Op: "docker.remove", Args: map[string]string{"container": "worker"}})
	j := m.running()
	finishJob(t, m)
	if m.modal == nil || m.modal.key != runKey(j.id) {
		t.Errorf("modal %+v; want its run", m.modal)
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
