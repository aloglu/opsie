package tui

import (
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
// that fails holds the ones after it. Leaving a job's detail leaves it
// running: the header says what it's doing on every page, and keeps how
// it went until it's been seen. Each finished job is kept as a run, which
// What happened opens.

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
	// last is what it printed last; out, the rest of it.
	last string
	out  []string
	// lastWords are the thing's own last log lines, when it didn't come up.
	lastWords []string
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
	// back is what going back to the images before an update needs:
	// "ref=id" pairs; backTo names them ("2025.11.1").
	back, backTo string
	// raw is what the helper answered, for the result's wording.
	raw json.RawMessage
	// live says what a step that reports on its own is on now.
	live func() string
	// after runs on the model when the job ends, however it ends.
	after func(m *Model, j *job) tea.Cmd
}

const jobOutLines = 400

// print takes a line the job's commands printed.
func (j *job) print(line string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.last = line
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
	// The question it was the answer to is closed.
	if m.modal != nil && m.modal.stage != stageView && !j.left {
		m.modal.stage, m.modal.err, m.modal.arrived, m.modal.scroll = stageView, "", false, 0
		if m.modal.direct {
			m.closeModal()
		}
	}
	return m.runNext()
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
			j.last = ""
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
	var down time.Time
	for _, s := range j.steps {
		if s.down && !s.started.IsZero() {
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
	// The detail view it ran in is what's open: it's been seen if so.
	if m.modal != nil && j.belongs(m.modal.key) {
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
		}
		return nil, true
	case "retry":
		if j := find(); j != nil {
			again := m.jobFor(j.fix, j.keys)
			again.answer = true
			return m.startJob(again), true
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
		return m.runNext(), true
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
	return label + " " + name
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
		j.done = j.title + ": done"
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
		s := m.opStep(f.Name(), "every container, keeping the volumes", f.Op, f.Args)
		s.down = f.Op == "compose.update"
		j.steps = []*jobStep{s, m.checkStep(project, "")}
	case f.Op == "docker.restart" || f.Op == "docker.start":
		s := m.opStep(f.Name(), "docker "+strings.TrimPrefix(f.Op, "docker.")+" "+container, f.Op, f.Args)
		s.down = f.Op == "docker.restart"
		j.steps = []*jobStep{s, m.checkStep("", container)}
	case f.Op == "docker.project" && (f.Args["action"] == "restart" || f.Args["action"] == "start"):
		s := m.opStep(f.Name(), "docker "+f.Args["action"]+" every container of "+project, f.Op, f.Args)
		s.down = f.Args["action"] == "restart"
		j.steps = []*jobStep{s, m.checkStep(project, "")}
	case f.Op == "docker.project" && f.Args["action"] == "stop", f.Op == "docker.stop":
		s := m.opStep(f.Name(), "", f.Op, f.Args)
		j.steps = []*jobStep{s, m.stoppedStep(project, container)}
		m.meanOut(j, project, container, "Stopping it takes it out of service")
	case (f.Op == "unit.restart" || f.Op == "unit.start" || f.Op == "unit.reload") && f.Args["unit"] != "":
		s := m.opStep(f.Name(), "systemctl "+strings.TrimPrefix(f.Op, "unit.")+" "+f.Args["unit"], f.Op, f.Args)
		j.steps = []*jobStep{s, unitStep(f.Args["unit"])}
		if f.Args["unit"] == priv.MCPServiceUnit {
			j.meaning = "AI agents connected over MCP lose their connection for a moment and connect again."
		}
	default:
		j.steps = []*jobStep{m.opStep(f.Name(), f.Confirm, f.Op, f.Args)}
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
func (m *Model) funcJob(f health.Fix, keys []string, step string, live func() string, work func() (tea.Msg, error), then func(m *Model, msg tea.Msg) tea.Cmd) *job {
	j := &job{fix: f, title: f.Label, done: f.Done, keys: slices.Clone(keys), live: live}
	if j.done == "" {
		j.done = j.title + ": done"
	}
	var msg tea.Msg
	j.steps = []*jobStep{{name: step, do: func(context.Context, *job) error {
		var err error
		msg, err = work()
		return err
	}}}
	j.after = func(m *Model, j *job) tea.Cmd {
		if then != nil {
			return then(m, msg)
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
	stop := ""
	var back []string
	var was string
	for _, c := range m.facts.Containers {
		if c.Project != project {
			continue
		}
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
	steps, _ := m.stepsOf(f)
	about := func(name string) string {
		for _, s := range steps {
			if s.name == name {
				return s.about
			}
		}
		return ""
	}
	if f.Args[withBackup] != "" {
		copyArgs := m.backupArgs(project, stop)
		s := m.opStep("Back up", about("Back up"), "backup.create", copyArgs)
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
	fetchName := "Download"
	if f.Args["mode"] == "build" {
		fetchName = "Build"
	}
	j.steps = append(j.steps, m.opStep(fetchName, about(fetchName), "compose.update", fetch))
	recreate := m.opStep("Recreate", "stop the old containers, start new ones on the new images", "compose.update", start)
	recreate.down = true
	j.steps = append(j.steps, recreate, m.checkStep(project, ""))
	m.meanOut(j, project, "", "Recreating stops it for a few seconds")
}

// rollbackJob goes back to the images a failed update replaced.
func (m *Model) rollbackJob(failed *job) *job {
	project := failed.fix.Args["project"]
	label := "Roll back"
	if failed.backTo != "" {
		label = "Roll back to " + failed.backTo
	}
	f := health.Fix{Label: label, Op: "compose.rollback", Args: map[string]string{"project": project, "images": failed.back},
		Done: "Went back to the images " + project + " ran before"}
	j := m.jobFor(f, failed.keys)
	j.title = label + " · " + project
	return j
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
			if err := waitUp(ctx, admin, project, up); err != nil {
				j.mu.Lock()
				j.lastWords = lastWordsOf(ctx, runner, project, container, admin)
				j.mu.Unlock()
				return err
			}
		} else if container != "" {
			if err := waitContainer(ctx, admin, container); err != nil {
				j.mu.Lock()
				j.lastWords = lastWordsOf(ctx, runner, "", container, admin)
				j.mu.Unlock()
				return err
			}
		}
		j.mu.Lock()
		j.upAt = time.Now()
		j.mu.Unlock()
		found = append(found, "running")
		if tunnel != "" {
			n, err := waitTunnel(ctx, admin, tunnel)
			if err != nil {
				return err
			}
			found = append(found, human.Plural(n, "connection", "connections")+" to Cloudflare")
		}
		if len(urls) > 0 {
			ok, bad, err := waitSites(ctx, urls)
			if err != nil {
				return err
			}
			if len(bad) > 0 {
				return fmt.Errorf("it's running, but %d of %d sites don't answer: %s", len(bad), len(urls), strings.Join(bad, "; "))
			}
			found = append(found, fmt.Sprintf("%d of %d sites answer", ok, len(urls)))
		}
		j.mu.Lock()
		j.result = strings.Join(found, " · ")
		j.mu.Unlock()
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
		j.mu.Lock()
		j.result = "stopped"
		j.mu.Unlock()
		return nil
	}}
}

// unitStep sees that a service runs after it's started.
func unitStep(unit string) *jobStep {
	return &jobStep{name: "See that it runs", about: "systemctl is-active " + unit, up: true, check: true, do: func(ctx context.Context, j *job) error {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		state := ""
		for {
			out, _ := exec.CommandContext(ctx, "systemctl", "is-active", "--", unit).Output()
			state = strings.TrimSpace(string(out))
			if state == "active" {
				j.mu.Lock()
				j.result = "running"
				j.mu.Unlock()
				return nil
			}
			if state == "failed" {
				return errors.New(unit + " failed to start. Its log usually says why")
			}
			select {
			case <-ctx.Done():
				if state == "" {
					state = "not running"
				}
				return errors.New(unit + " is " + state)
			case <-time.After(time.Second):
			}
		}
	}}
}

// waitContainer waits for a container to be running, and healthy when it
// has a check.
func waitContainer(ctx context.Context, admin priv.Caller, name string) error {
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
					return nil
				}
			}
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
func waitTunnel(ctx context.Context, admin priv.Caller, name string) (int, error) {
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
					return t.Ready, nil
				}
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
func waitSites(ctx context.Context, urls []string) (ok int, bad []string, err error) {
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
			return ok, nil, nil
		}
		select {
		case <-ctx.Done():
			return ok, bad, nil
		case <-time.After(3 * time.Second):
		}
	}
}

// lastWordsOf is the last few lines a container that didn't come up
// wrote, or the first of an app's that isn't running.
func lastWordsOf(ctx context.Context, runner ops.Runner, project, container string, admin priv.Caller) []string {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	name := container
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
		return nil
	}
	var text string
	if err := runner.Run(ctx, "docker.logs", map[string]string{"container": name, "tail": "5"}, &text); err != nil {
		return nil
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines[max(len(lines)-3, 0):]
}

// covers reports whether an action's line in the audit log is part of this
// run.
func (r runRecord) covers(at time.Time) bool {
	return !at.Before(r.Started.Add(-2*time.Second)) && !at.After(r.Ended.Add(2*time.Second))
}
