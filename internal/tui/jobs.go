package tui

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// Every action is a job: the steps it takes, done one after the other,
// each shown as it happens, and a result that says whether the thing
// works afterwards, not only whether the command returned. Jobs run one
// at a time; one asked for while another runs waits its turn, and a job
// that fails holds the ones after it. Closing a job's screen leaves it
// running: the bar says what it's doing on every page, and keeps how it went
// until it's been seen. Each finished job is kept as a run, which What
// happened opens.

type runState int

const (
	runQueued runState = iota
	runRunning
	runDone
	runFailed
	runStopped
	// runHeld is waiting behind a job that failed, until it's let go on
	// or dropped.
	runHeld
)

func (s runState) over() bool { return s == runDone || s == runFailed || s == runStopped }

type stepRun int

const (
	stepWaiting stepRun = iota
	stepNow
	stepDone
	stepFailed
	stepSkipped
)

// jobStep is one of the things a job does.
type jobStep struct {
	name, about string
	do          func(ctx context.Context, j *job) error
	// op is the helper's operation it runs, which the helper sees through
	// though opsie is closed; check is a step that only looks.
	op    string
	check bool
	// down is the step that takes the thing out of service, and up the
	// one that sees it back, for saying how long it was out.
	down, up bool

	state          stepRun
	started, ended time.Time
	// note is what it found or did, said after it's done.
	note string
	// usual is how long it took the last time, or 0.
	usual time.Duration
}

type job struct {
	mu sync.Mutex

	id  int64
	fix health.Fix
	// title is what it is ("Update cloudflared"); done, what to say when
	// it worked ("Updated cloudflared").
	title, done string
	// keys are the detail views it belongs to.
	keys []string
	// meaning is what it means for the things that depend on it, said
	// before and while it runs.
	meaning string
	// sites is how many sites go out with it, for saying what it meant.
	sites int
	steps []*jobStep

	state                  runState
	queued, started, ended time.Time
	// upAt is when the check first saw it running again.
	upAt time.Time
	err  string
	// result is what the check found, when it worked; meant is what it
	// meant afterwards, like how long the sites were out.
	result, meant string
	// out is what its commands printed and its checks found, and at the end,
	// if the thing didn't come up, its own last words.
	out       []string
	stopAfter bool
	seen      bool
	// answer is a job asked for from a failed one (try again, go back):
	// it runs though the rest are held.
	answer bool
	// left is a job the last opsie left to finish by itself, told one that
	// another dashboard has written down already, and once one that can't be
	// tried again from here.
	left, told, once bool
	// partly is a job that did only some of what it was asked, like
	// restarting services when one of them wouldn't.
	partly bool
	// outSince is when the thing went out in the job this one tries again,
	// if it did.
	outSince time.Time
	// back is what going back to the images before an update needs:
	// "ref=id" pairs; backTo names them ("2025.11.1").
	back, backTo string
	// raw is what the helper answered, for the result's wording.
	raw json.RawMessage
	// live says what a step that reports on its own is on now, and far how
	// much of it is done.
	live func() string
	far  func() float64
	// after runs on the model when the job ends, however it ends.
	after func(m *Model, j *job) tea.Cmd
}

const jobOutLines = 400

// print takes a line the job's commands printed.
func (j *job) print(line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.out = append(j.out, line)
	if len(j.out) > jobOutLines {
		j.out = j.out[len(j.out)-jobOutLines:]
	}
}

// current is the step it's on, or nil.
func (j *job) current() (int, *jobStep) {
	for i, s := range j.steps {
		if s.state == stepNow {
			return i, s
		}
	}
	return -1, nil
}

// These need the job locked.

// said is what a step that reports on its own is on now.
func (j *job) said() string {
	if j.live == nil {
		return ""
	}
	return j.live()
}

// printing are the operations of a single step that print as they go.
var printing = map[string]bool{
	"apt.upgrade": true, "apt.update": true, "apt.autoremove": true, "ufw.install": true, "fail2ban.install": true,
	"compose.update": true, "compose.up": true, "backup.create": true, "backup.restore": true,
}

// prints reports whether there will be something to read while it runs.
func (j *job) prints() bool {
	return len(j.steps) > 1 || printing[j.fix.Op] || j.live != nil
}

// changed reports whether it got as far as changing what runs, so that there
// is something to go back from.
func (j *job) changed() bool {
	return slices.ContainsFunc(j.steps, func(s *jobStep) bool { return s.down && !s.started.IsZero() })
}

// againFrom is the step trying again starts from: the one that failed, or
// where that only looks, the last one before it that did something.
func (j *job) againFrom() int {
	at := slices.IndexFunc(j.steps, func(s *jobStep) bool { return s.state == stepFailed })
	for at > 0 && j.steps[at].check {
		at--
	}
	return max(at, 0)
}

// part is how much of it is done. It goes by how long its steps took the last
// time. The first time they count the same, and the one it's on comes nearer
// to its end without getting there.
func (j *job) part() float64 {
	known := !slices.ContainsFunc(j.steps, func(s *jobStep) bool { return s.usual == 0 })
	all, done := 0.0, 0.0
	for _, s := range j.steps {
		size := 1.0
		if known {
			size = max(s.usual.Seconds(), 1)
		}
		all += size
		switch s.state {
		case stepDone:
			done += size
		case stepNow:
			switch t := time.Since(s.started).Seconds(); {
			case j.far != nil:
				done += size * j.far()
			case known:
				done += size * min(t/size, .95)
			default:
				done += size * .95 * t / (t + 15)
			}
		}
	}
	if all == 0 {
		return 0
	}
	return done / all
}

// belongs reports whether the job shows in the detail view key.
func (j *job) belongs(key string) bool { return slices.Contains(j.keys, key) }

type (
	jobDoneMsg struct{ j *job }
	jobTickMsg struct{}
)

// running is the job that's running now, or nil.
func (m *Model) running() *job {
	for _, j := range m.jobs {
		j.mu.Lock()
		s := j.state
		j.mu.Unlock()
		if s == runRunning {
			return j
		}
	}
	return nil
}

// startJob puts a job in the queue, and starts it if nothing else runs.
func (m *Model) startJob(j *job) tea.Cmd {
	if !m.caller().Alive() {
		if j.needsAdmin() {
			return m.setFlash("Admin access is locked; unlock it first", flashError, 5*time.Second)
		}
	}
	j.id = time.Now().UnixNano()
	for _, h := range m.jobs {
		if h.id >= j.id {
			j.id = h.id + 1
		}
	}
	j.state, j.queued = runQueued, time.Now()
	for _, h := range m.jobs {
		if j.answer {
			// Asked for from the failure itself: it's what to do next.
			break
		}
		h.mu.Lock()
		held := h.state == runHeld
		h.mu.Unlock()
		if held {
			j.state = runHeld
			break
		}
	}
	m.jobs = append(m.jobs, j)
	// Keep the session's last few finished ones; the rest are runs.
	if len(m.jobs) > 30 {
		kept := m.jobs[:0]
		for i, h := range m.jobs {
			h.mu.Lock()
			old := h.state.over() && h.seen && i < len(m.jobs)-30
			h.mu.Unlock()
			if !old {
				kept = append(kept, h)
			}
		}
		m.jobs = kept
	}
	m.timeSteps(j)
	cmd := m.runNext()
	if m.modal != nil && !j.left {
		m.showJob(j) // in the place of where it was asked for
	}
	return cmd
}

// needsAdmin reports whether any of its steps asks the helper.
func (j *job) needsAdmin() bool { return j.fix.Op != "" }

// runNext starts the next job waiting, unless one runs.
func (m *Model) runNext() tea.Cmd {
	if m.running() != nil {
		return nil
	}
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.state != runQueued {
			j.mu.Unlock()
			continue
		}
		j.state = runRunning
		if j.started.IsZero() {
			j.started = time.Now()
		}
		j.mu.Unlock()
		return tea.Batch(m.work(j), jobTick())
	}
	return nil
}

func jobTick() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return jobTickMsg{} })
}

// tickJobs redraws while a job runs, so its times and output move.
func (m *Model) tickJobs() tea.Cmd {
	if m.running() == nil {
		return nil
	}
	return jobTick()
}

// work goes through a job's steps, stopping at the first that fails, or
// after the one it's on when it's asked to stop.
func (m *Model) work(j *job) tea.Cmd {
	return func() tea.Msg {
		ctx := priv.WithProgress(context.Background(), j.print)
		ran := false
		for i, s := range j.steps {
			j.mu.Lock()
			if s.state == stepDone {
				j.mu.Unlock()
				continue // a job that was left to finish starts where it was
			}
			if ran && j.stopAfter {
				for _, r := range j.steps[i:] {
					r.state = stepSkipped
				}
				j.state = runStopped
				j.mu.Unlock()
				return jobDoneMsg{j}
			}
			ran = true
			s.state = stepNow
			if s.started.IsZero() {
				s.started = time.Now()
			}
			part := j.partOf(i)
			j.mu.Unlock()
			err := s.do(priv.WithJob(ctx, part), j)
			j.mu.Lock()
			if s.ended.IsZero() {
				s.ended = time.Now()
			}
			if err != nil {
				s.state = stepFailed
				j.err = err.Error()
				for _, r := range j.steps[i+1:] {
					r.state = stepSkipped
				}
				j.state = runFailed
				j.mu.Unlock()
				return jobDoneMsg{j}
			}
			s.state = stepDone
			if s.up && j.upAt.IsZero() {
				j.upAt = s.ended
			}
			j.mu.Unlock()
		}
		j.mu.Lock()
		j.state = runDone
		j.mu.Unlock()
		return jobDoneMsg{j}
	}
}

// jobDone takes a job's end: what it meant, its record, its own
// follow-up, and then the next job, or holding them when it failed.
func (m *Model) jobDone(j *job) tea.Cmd {
	j.mu.Lock()
	j.ended = time.Now()
	for _, s := range j.steps {
		if j.left && !s.ended.IsZero() {
			j.ended = s.ended
		}
	}
	state := j.state
	// How long it was out, from the step that took it down to the check
	// that saw it back.
	down := j.outSince
	for _, s := range j.steps {
		if s.down && !s.started.IsZero() && down.IsZero() {
			down = s.started
			break
		}
	}
	if !down.IsZero() && !j.upAt.IsZero() && state == runDone {
		out := human.Duration(max(j.upAt.Sub(down).Round(time.Second), time.Second))
		switch {
		case j.sites == 1:
			j.meant = "Its site was out for about " + out + "."
		case j.sites > 1:
			j.meant = fmt.Sprintf("The %d sites behind it were out for about %s.", j.sites, out)
		default:
			j.meant = "It was out for about " + out + "."
		}
	}
	// Its screen, or what it was done to, is what's open: it's been seen.
	if d := m.modal; d != nil && (d.stage == stageJob && d.job == j || d.stage == stageView && j.belongs(d.key)) {
		j.seen = true
	}
	j.mu.Unlock()

	if state == runFailed {
		for _, h := range m.jobs {
			h.mu.Lock()
			if h.state == runQueued {
				h.state = runHeld
			}
			h.mu.Unlock()
		}
	}
	// Its own follow-up first: it can say what was done in its own words,
	// which the record keeps.
	var cmds []tea.Cmd
	if j.after != nil {
		cmds = append(cmds, j.after(m, j))
	}
	m.saveRun(j)
	cmds = append(cmds, m.runNext())
	return tea.Batch(cmds...)
}

// jobSpecial handles the job controls in a detail view.
func (m *Model) jobSpecial(f health.Fix) (tea.Cmd, bool) {
	verb, rest, ok := strings.Cut(strings.TrimPrefix(f.Special, "job:"), ":")
	if !ok && verb != "resume" && verb != "dropheld" {
		return nil, false
	}
	find := func() *job {
		for _, j := range m.jobs {
			if fmt.Sprint(j.id) == rest {
				return j
			}
		}
		return nil
	}
	switch verb {
	case "stop":
		if j := find(); j != nil {
			j.mu.Lock()
			j.stopAfter = true
			j.mu.Unlock()
		}
		return nil, true
	case "drop":
		if j := find(); j != nil {
			m.dropJob(j)
			if m.shownJob() == j {
				m.leaveJob()
			}
		}
		return nil, true
	case "retry":
		if j := find(); j != nil {
			return m.retry(j), true
		}
		return nil, true
	case "back":
		if j := find(); j != nil {
			back := m.rollbackJob(j)
			back.answer = true
			return m.startJob(back), true
		}
		return nil, true
	case "resume":
		for _, h := range m.jobs {
			h.mu.Lock()
			if h.state == runHeld {
				h.state = runQueued
			}
			h.mu.Unlock()
		}
		cmd := m.runNext()
		if j := m.running(); j != nil && m.shownJob() != nil {
			m.showJob(j)
		}
		return cmd, true
	case "dropheld":
		for _, h := range slices.Clone(m.jobs) {
			h.mu.Lock()
			held := h.state == runHeld
			h.mu.Unlock()
			if held {
				m.dropJob(h)
			}
		}
		return nil, true
	}
	return nil, false
}

func (m *Model) dropJob(j *job) {
	m.jobs = slices.DeleteFunc(m.jobs, func(h *job) bool { return h == j })
}

// --- what each action does ---

func (m *Model) runner() ops.Runner {
	return ops.Runner{Caller: m.caller(), AuditLog: m.env.Paths.AuditLog(), Policy: ops.AllowAll}
}

// caller is what runs helper operations: the helper, or a test's stand-in.
func (m *Model) caller() priv.Caller {
	if m.fakeAdmin != nil {
		return m.fakeAdmin
	}
	return m.admin
}

// opStep is a step that runs one helper operation.
func (m *Model) opStep(name, about, op string, args map[string]string) *jobStep {
	runner := m.runner()
	return &jobStep{name: name, about: about, op: op, do: func(ctx context.Context, j *job) error {
		var out json.RawMessage
		err := runner.Run(ctx, op, args, &out)
		j.mu.Lock()
		j.raw = out
		j.mu.Unlock()
		return err
	}}
}

// subjectOf is what an action is done to, for its title and where it
// shows: a container, an app, or a service.
func subjectOf(f health.Fix) (name string, keys []string) {
	if c := f.Args["container"]; c != "" {
		return c, []string{"ctr:" + c}
	}
	if p := f.Args["project"]; p != "" {
		return p, []string{"app:" + p, "proj:" + p, "backup:" + p}
	}
	if u := f.Args["unit"]; u != "" {
		short := strings.TrimSuffix(u, ".service")
		return short, []string{"unit:" + u, "service:" + u, "unit:" + short, "service:" + short}
	}
	return "", nil
}

// titled is what a job is called: its action and what it's done to.
func titled(f health.Fix, name string) string {
	label := f.Name()
	if label == "" {
		label = "Do it"
	}
	if f.Full != "" || name == "" || strings.Contains(strings.ToLower(label), strings.ToLower(name)) {
		return label
	}
	if act, ok := strings.CutSuffix(label, " now"); ok {
		return act + " " + name + " now"
	}
	return strings.TrimSuffix(label, " all") + " " + name
}

// stepName is what an action's own step is called: the action, as what it's
// done to is in the title.
func stepName(f health.Fix) string {
	return strings.TrimSuffix(strings.TrimSuffix(f.Name(), " all"), " now")
}

// timeSteps notes how long each step took the last time all of this worked.
func (m *Model) timeSteps(j *job) {
	m.loadRuns()
	for i := len(m.runs) - 1; i >= 0; i-- {
		r := m.runs[i]
		if r.Title != j.title || r.State != "done" || len(r.Steps) != len(j.steps) {
			continue
		}
		for k, s := range j.steps {
			s.usual = r.Steps[k].Took
		}
		return
	}
}

// retry does a failed job again, though the rest are held.
func (m *Model) retry(j *job) tea.Cmd {
	if j.fix.Op != "" {
		return m.startJob(m.retryJob(j))
	}
	// It's done by opsie itself, with the settings as they are now.
	cmd := m.runFix(j.fix)
	if again := m.jobs[len(m.jobs)-1]; again.state == runHeld {
		again.state = runQueued
		cmd = tea.Batch(cmd, m.runNext())
	}
	return cmd
}

// retryJob is a job that failed, done again from the step that did: what
// worked before it isn't done twice.
func (m *Model) retryJob(old *job) *job {
	j := m.jobFor(old.fix, old.keys)
	j.answer = true
	old.mu.Lock()
	defer old.mu.Unlock()
	if len(j.steps) != len(old.steps) {
		return j // it was picked up from an opsie before, which kept less
	}
	from := old.againFrom()
	for i, s := range old.steps[:from] {
		if s.name != j.steps[i].name || s.state != stepDone {
			return j
		}
	}
	for i, s := range old.steps[:from] {
		n := j.steps[i]
		n.state, n.started, n.ended, n.about, n.note = s.state, s.started, s.ended, s.about, s.note
	}
	// What ran before it all is known only from then.
	j.back, j.backTo, j.outSince = old.back, old.backTo, old.outSince
	for _, s := range old.steps {
		if s.down && !s.started.IsZero() && j.outSince.IsZero() {
			j.outSince = s.started
		}
	}
	return j
}

// jobFor turns an action into the steps it takes. keys are the detail
// views it was asked from, and it shows in those too.
func (m *Model) jobFor(f health.Fix, keys []string) *job {
	name, own := subjectOf(f)
	j := &job{fix: f, title: titled(f, name), done: f.Done}
	for _, k := range append(slices.Clone(keys), own...) {
		if !slices.Contains(j.keys, k) {
			j.keys = append(j.keys, k)
		}
	}
	if j.done == "" {
		j.done = did(j.title)
	}
	project, container := f.Args["project"], f.Args["container"]
	switch {
	case isUpdate(f):
		m.updatePlan(j)
	case f.Op == "compose.rollback":
		down := m.opStep("Go back", "the images it ran before", f.Op, f.Args)
		down.down = true
		j.steps = []*jobStep{down, m.checkStep(project, "")}
	case f.Op == "compose.update" || f.Op == "compose.up":
		s := m.opStep(stepName(f), "every container, keeping the volumes", f.Op, f.Args)
		s.down = f.Op == "compose.update"
		j.steps = []*jobStep{s, m.checkStep(project, "")}
	case f.Op == "docker.restart" || f.Op == "docker.start":
		s := m.opStep(stepName(f), "docker "+strings.TrimPrefix(f.Op, "docker.")+" "+container, f.Op, f.Args)
		s.down = f.Op == "docker.restart"
		j.steps = []*jobStep{s, m.checkStep("", container)}
	case f.Op == "docker.project" && (f.Args["action"] == "restart" || f.Args["action"] == "start"):
		s := m.opStep(stepName(f), "docker "+f.Args["action"]+", every container", f.Op, f.Args)
		s.down = f.Args["action"] == "restart"
		j.steps = []*jobStep{s, m.checkStep(project, "")}
	case f.Op == "docker.project" && f.Args["action"] == "stop", f.Op == "docker.stop":
		what := "docker stop " + container
		if project != "" {
			what = "docker stop, every container"
		}
		s := m.opStep(stepName(f), what, f.Op, f.Args)
		j.steps = []*jobStep{s, m.stoppedStep(project, container)}
		m.meanOut(j, project, container, "Stopping it takes it out of service")
	case (f.Op == "unit.restart" || f.Op == "unit.start" || f.Op == "unit.reload") && f.Args["unit"] != "":
		s := m.opStep(stepName(f), "systemctl "+strings.TrimPrefix(f.Op, "unit.")+" "+f.Args["unit"], f.Op, f.Args)
		j.steps = []*jobStep{s, unitStep(f.Args["unit"])}
		if f.Args["unit"] == priv.MCPServiceUnit {
			j.meaning = "AI agents connected over MCP lose their connection for a moment and connect again."
		}
	default:
		j.steps = []*jobStep{m.opStep(stepName(f), "", f.Op, f.Args)}
	}
	if j.meaning == "" {
		switch f.Op {
		case "docker.restart", "docker.project", "compose.update", "compose.rollback":
			if f.Args["action"] != "start" {
				m.meanOut(j, project, container, "While it restarts, it's out of service")
			}
		}
	}
	j.after = afterFix(f)
	return j
}

// afterFix is what follows an action: what it changed is looked at again.
func afterFix(f health.Fix) func(*Model, *job) tea.Cmd {
	return func(m *Model, j *job) tea.Cmd {
		j.mu.Lock()
		raw, failed := j.raw, j.state == runFailed
		var err error
		if failed {
			err = errors.New(j.err)
		}
		j.mu.Unlock()
		return m.fixDone(fixDoneMsg{fix: f, out: raw, err: err, job: j})
	}
}

// funcJob is a job of one step that does its work in this process, like
// sending a test alert. then takes what the work produced, on the model.
func (m *Model) funcJob(f health.Fix, keys []string, live func() string, work func(j *job) (tea.Msg, error), then func(m *Model, j *job, msg tea.Msg) tea.Cmd) *job {
	j := &job{fix: f, title: f.Name(), done: f.Done, keys: slices.Clone(keys), live: live}
	if j.done == "" {
		j.done = did(j.title)
	}
	var msg tea.Msg
	j.steps = []*jobStep{{name: stepName(f), do: func(_ context.Context, j *job) error {
		var err error
		msg, err = work(j)
		return err
	}}}
	j.after = func(m *Model, j *job) tea.Cmd {
		if then != nil {
			return then(m, j, msg)
		}
		j.mu.Lock()
		var err error
		if j.state == runFailed {
			err = errors.New(j.err)
		}
		j.mu.Unlock()
		return m.fixDone(fixDoneMsg{fix: f, err: err, job: j})
	}
	return j
}

// modalKeys are the detail view that's open, for a job to show in.
func (m *Model) modalKeys() []string {
	if m.modal == nil {
		return nil
	}
	return []string{m.modal.key}
}

// meanOut says what goes out of service with a container or an app: the
// sites behind it, or behind the tunnel it is.
func (m *Model) meanOut(j *job, project, container, lead string) {
	urls := m.sitesBehind(project, container)
	j.sites = len(urls)
	switch len(urls) {
	case 0:
		return
	case 1:
		j.meaning = lead + ": " + hostOf(urls[0]) + " won't answer until it's back."
	default:
		hosts := make([]string, 0, 3)
		for _, u := range urls[:min(3, len(urls))] {
			hosts = append(hosts, hostOf(u))
		}
		list := strings.Join(hosts, ", ")
		if len(urls) > 3 {
			list += " and the rest"
		}
		j.meaning = fmt.Sprintf("%s: the %d sites behind it, %s, won't answer until it's back.", lead, len(urls), list)
	}
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.TrimSuffix(u, "/")
}

// sitesBehind are the addresses that stop answering when a container or
// app goes out: all of a tunnel's, when it's the tunnel.
func (m *Model) sitesBehind(project, container string) []string {
	var urls []string
	add := func(r priv.Route) {
		if strings.Contains(r.Host, "*") {
			return
		}
		u := "https://" + r.Host + r.Path
		if !slices.Contains(urls, u) {
			urls = append(urls, u)
		}
	}
	for _, t := range m.facts.Tunnels {
		if t.Kind == "container" && (t.Name == container || (project != "" && t.Project == project)) {
			for _, r := range t.Routes {
				add(r)
			}
		}
	}
	routes := m.routesTo(project, container)
	for _, r := range routes {
		add(r)
	}
	slices.Sort(urls)
	return urls
}

// tunnelIn is the tunnel connector among a container or app, if one is.
func (m *Model) tunnelIn(project, container string) string {
	for _, t := range m.facts.Tunnels {
		if t.Kind == "container" && (t.Name == container || (project != "" && t.Project == project)) {
			return t.Name
		}
	}
	return ""
}

// updatePlan is an app update's steps: back it up if asked, fetch the new
// images, start it on them, and see that it works.
func (m *Model) updatePlan(j *job) {
	f := j.fix
	project := f.Args["project"]
	args := map[string]string{}
	for k, v := range f.Args {
		if k != withBackup {
			args[k] = v
		}
	}
	stop, n := "", 0
	var back []string
	var was string
	for _, c := range m.facts.Containers {
		if c.Project != project {
			continue
		}
		n++
		if c.State == "running" {
			stop = "1"
		}
		if c.ImageID != "" && !strings.Contains(c.Image, "@") {
			pair := c.Image + "=" + c.ImageID
			if !slices.Contains(back, pair) {
				back = append(back, pair)
			}
		}
		if was == "" && c.Version != "" {
			was = c.Version
		}
	}
	j.back, j.backTo = strings.Join(back, " "), was
	if f.Args[withBackup] != "" {
		copyArgs := m.backupArgs(project, stop)
		about := "it stops while its data is copied"
		if z := m.appSizes[project]; z.ok {
			about = "it stops while its " + human.Bytes(z.bytes) + " is copied"
		}
		s := m.opStep("Back up", about, "backup.create", copyArgs)
		inner := s.do
		s.do = func(ctx context.Context, j *job) error {
			if err := inner(ctx, j); err != nil {
				return fmt.Errorf("the backup didn't work, so nothing was updated: %w", err)
			}
			return nil
		}
		j.steps = append(j.steps, s)
	}
	fetch := map[string]string{"stage": "fetch"}
	start := map[string]string{"stage": "start"}
	for k, v := range args {
		fetch[k], start[k] = v, v
	}
	name, about := "Download", "the newest images there are"
	if list := m.newIn(project); len(list) > 0 {
		about = "new images for " + strings.Join(list, ", ")
	}
	if f.Args["mode"] == "build" {
		name, about = "Build", "new images from the app's own files, which can take a while"
	}
	j.steps = append(j.steps, m.opStep(name, about, "compose.update", fetch))
	recreate := m.opStep("Recreate", human.Plural(n, "container", "containers")+" on the new images, keeping the volumes", "compose.update", start)
	recreate.down = true
	j.steps = append(j.steps, recreate, m.checkStep(project, ""))
	m.meanOut(j, project, "", "Recreating stops it for a few seconds")
}

// rollbackJob goes back to the images a failed update replaced.
func (m *Model) rollbackJob(failed *job) *job {
	project := failed.fix.Args["project"]
	full := "Roll back " + project
	if failed.backTo != "" {
		full += " to " + failed.backTo
	}
	return m.jobFor(health.Fix{Label: "Roll back", Full: full, Op: "compose.rollback", Args: map[string]string{"project": project, "images": failed.back},
		Done: did(full)}, failed.keys)
}

// works is what the check found, of what does.
func (j *job) works(found string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.result = found
	if _, s := j.current(); s != nil {
		s.note = found
	}
}

// finds is for what a check sees while it waits: each thing is printed once,
// until it's something else.
func (j *job) finds() func(string) {
	was := ""
	return func(s string) {
		if s != was {
			was = s
			j.print(s)
		}
	}
}

// printLast adds the last words of what didn't come up.
func printLast(ctx context.Context, j *job, runner ops.Runner, project, container string, admin priv.Caller) {
	name, lines := lastWordsOf(ctx, runner, project, container, admin)
	if len(lines) > 0 {
		j.print("The last that " + name + " wrote:")
	}
	for _, l := range lines {
		j.print(l)
	}
}

// checkStep sees that a container or app works after it's started: every
// container that should run does, and is healthy if it says; the tunnel,
// if it is one, is connected; and its sites answer.
func (m *Model) checkStep(project, container string) *jobStep {
	admin := m.caller()
	runner := m.runner()
	up := map[string]bool{}
	for _, c := range m.facts.Containers {
		if (project != "" && c.Project == project && c.State == "running") || (container != "" && c.Name == container) {
			if c.Service != "" && project != "" {
				up[c.Service] = true
			}
		}
	}
	tunnel := m.tunnelIn(project, container)
	urls := m.sitesBehind(project, container)
	about := "running"
	if tunnel != "" {
		about += ", tunnel connected"
	}
	if len(urls) > 0 {
		about += ", " + human.Plural(len(urls), "site answers", "sites answer")
	}
	return &jobStep{name: "See that it works", about: about, up: true, check: true, do: func(ctx context.Context, j *job) error {
		var found []string
		// Running, and healthy if it has a check.
		if project != "" && len(up) > 0 {
			if err := waitUp(ctx, admin, project, up, j.finds()); err != nil {
				printLast(ctx, j, runner, project, container, admin)
				return err
			}
		} else if container != "" {
			if err := waitContainer(ctx, admin, container, j.finds()); err != nil {
				printLast(ctx, j, runner, "", container, admin)
				return err
			}
		}
		j.mu.Lock()
		j.upAt = time.Now()
		j.mu.Unlock()
		found = append(found, "running")
		if tunnel != "" {
			n, err := waitTunnel(ctx, admin, tunnel, j.finds())
			if err != nil {
				return err
			}
			if n > 0 {
				found = append(found, human.Plural(n, "connection", "connections")+" to Cloudflare")
			}
		}
		if len(urls) > 0 {
			ok, bad, err := waitSites(ctx, urls, j.finds())
			if err != nil {
				return err
			}
			if len(bad) > 0 {
				return fmt.Errorf("it's running, but %d of %d sites don't answer: %s", len(bad), len(urls), strings.Join(bad, "; "))
			}
			switch len(urls) {
			case 1:
				found = append(found, "its site answers")
			default:
				found = append(found, fmt.Sprintf("%d of %d sites answer", ok, len(urls)))
			}
		}
		j.works(strings.Join(found, " · "))
		return nil
	}}
}

// stoppedStep sees that what was stopped did stop.
func (m *Model) stoppedStep(project, container string) *jobStep {
	admin := m.caller()
	return &jobStep{name: "See that it stopped", check: true, do: func(ctx context.Context, j *job) error {
		var list []priv.Container
		if err := admin.Call(ctx, "docker.list", nil, &list); err != nil {
			return err
		}
		for _, c := range list {
			if c.State == "running" && ((project != "" && c.Project == project) || (container != "" && c.Name == container)) {
				return errors.New(c.Name + " is still running")
			}
		}
		j.works("stopped")
		return nil
	}}
}

// unitStep sees that a service runs after it's started, or that what only
// runs once did.
func unitStep(unit string) *jobStep {
	return &jobStep{name: "See that it runs", about: "systemctl is-active " + unit, up: true, check: true, do: func(ctx context.Context, j *job) error {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		say, state := j.finds(), ""
		for {
			out, _ := exec.CommandContext(ctx, "systemctl", "show", "-p", "Type,Result,ActiveState", "--", unit).Output()
			ran := false
			state, ran = unitState(string(out))
			if state != "" {
				say(unit + " is " + state)
			}
			switch {
			case state == "active":
				j.works("running")
				return nil
			case ran:
				j.works("it ran, and is done")
				return nil
			case state == "failed":
				return errors.New(unit + " failed to start. Its log usually says why")
			}
			select {
			case <-ctx.Done():
				return errors.New(unit + " is " + cmp.Or(state, "not running"))
			case <-time.After(time.Second):
			}
		}
	}}
}

// unitState reads how a unit is from systemctl show. ran is one that does its
// work and ends, and has: it isn't active any more.
func unitState(show string) (state string, ran bool) {
	is := map[string]string{}
	for _, l := range strings.Split(show, "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		is[k] = v
	}
	state = is["ActiveState"]
	return state, is["Type"] == "oneshot" && state == "inactive" && is["Result"] == "success"
}

// waitContainer waits for a container to be running, and healthy when it
// has a check.
func waitContainer(ctx context.Context, admin priv.Caller, name string, say func(string)) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	last := name + " didn't start"
	for {
		var list []priv.Container
		if err := admin.Call(ctx, "docker.list", nil, &list); err == nil {
			last = name + " has no container"
			for _, c := range list {
				if c.Name != name {
					continue
				}
				switch {
				case c.State != "running":
					last = name + " isn't running"
				case c.Health != "" && c.Health != "healthy":
					last = name + " is " + c.Health
				default:
					say(name + " is " + cmp.Or(c.Health, "running"))
					return nil
				}
			}
			say(last)
		}
		select {
		case <-ctx.Done():
			return errors.New(last + ". Its log usually says why")
		case <-time.After(2 * time.Second):
		}
	}
}

// waitTunnel waits for a tunnel connector to be connected to Cloudflare,
// and says on how many connections.
func waitTunnel(ctx context.Context, admin priv.Caller, name string, say func(string)) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for {
		var list []priv.Tunnel
		if err := admin.Call(ctx, "tunnel.status", nil, &list); err == nil {
			for _, t := range list {
				if t.Name != name {
					continue
				}
				if !t.HaveReady {
					// Its status page isn't open: running is all there is to see.
					return 0, nil
				}
				if t.Ready > 0 {
					say(name + " has " + human.Plural(t.Ready, "connection", "connections") + " to Cloudflare")
					return t.Ready, nil
				}
				say(name + " isn't connected to Cloudflare yet")
			}
		}
		select {
		case <-ctx.Done():
			return 0, errors.New("it's running, but the tunnel didn't connect to Cloudflare")
		case <-time.After(2 * time.Second):
		}
	}
}

// waitSites visits each address until they all answer, or a minute is
// up, and says how many did and what's wrong with the rest.
func waitSites(ctx context.Context, urls []string, say func(string)) (ok int, bad []string, err error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	targets := make([]sites.Target, len(urls))
	for i, u := range urls {
		targets[i] = sites.Target{URL: u, Route: true}
	}
	for {
		results := sites.Check(ctx, targets, sites.Options{})
		ok, bad = 0, nil
		for _, r := range results {
			if r.Up() {
				ok++
			} else {
				bad = append(bad, r.Host+" ("+r.Problem()+")")
			}
		}
		if len(bad) == 0 {
			if len(urls) == 1 {
				say(hostOf(urls[0]) + " answers")
			} else {
				say(fmt.Sprintf("all %d sites answer", ok))
			}
			return ok, nil, nil
		}
		say("no answer yet: " + strings.Join(bad, ", "))
		select {
		case <-ctx.Done():
			return ok, bad, nil
		case <-time.After(3 * time.Second):
		}
	}
}

// lastWordsOf is the last few lines a container that didn't come up
// wrote, or the first of an app's that isn't running, and which it is.
func lastWordsOf(ctx context.Context, runner ops.Runner, project, container string, admin priv.Caller) (name string, lines []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	name = container
	if name == "" {
		var list []priv.Container
		if admin.Call(ctx, "docker.list", nil, &list) == nil {
			for _, c := range list {
				if c.Project == project && (c.State != "running" || (c.Health != "" && c.Health != "healthy")) {
					name = c.Name
					break
				}
			}
		}
	}
	if name == "" {
		return "", nil
	}
	var text string
	if err := runner.Run(ctx, "docker.logs", map[string]string{"container": name, "tail": "20"}, &text); err != nil {
		return name, nil
	}
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return name, lines[max(len(lines)-8, 0):]
}

// covers reports whether an action's line in the audit log is part of this
// run.
func (r runRecord) covers(at time.Time) bool {
	return !at.Before(r.Started.Add(-2*time.Second)) && !at.After(r.Ended.Add(2*time.Second))
}
