package daemon

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
	"github.com/aloglu/opsie/internal/sites"
)

const updatesFile = "updates.json"

const (
	// patience is how long an updated app gets to work again. Nobody's waiting,
	// and going back in the middle of a migration would do harm.
	patience = 10 * time.Minute
	// stays is how long it must keep working then. One that can't read its
	// data often only falls over after a moment.
	stays = time.Minute
)

// updatesState is what the scheduled updates last did.
type updatesState struct {
	// Day is the last day they ran, and Busy is set while they do.
	Day  string             `json:"day"`
	Busy bool               `json:"busy,omitempty"`
	Runs []health.UpdateRun `json:"runs"`
	// News is what's still to be told.
	News []health.UpdateRun `json:"news,omitempty"`
	// Under is the update that's under way, to see through after a restart.
	Under *under `json:"under,omitempty"`
}

// under is an update that began: what has to work after it, and what to go
// back to if that doesn't.
type under struct {
	Run    health.UpdateRun `json:"run"`
	Up     []string         `json:"up"`
	Tunnel string           `json:"tunnel,omitempty"`
	Sites  []string         `json:"sites,omitempty"`
	Back   []string         `json:"back"` // "ref=id" pairs
	Left   []string         `json:"left"` // "ref=digest" pairs
}

// ReadUpdates reads what the scheduled updates last did.
func ReadUpdates(dir string) []health.UpdateRun {
	var s updatesState
	readJSON(filepath.Join(dir, updatesFile), &s)
	return s.Runs
}

// updates bring the chosen apps up to date at their time. Each is backed up,
// updated, and watched until it works; one that doesn't goes back to what it
// ran before.
type updates struct {
	dir   string
	logf  func(string, ...any)
	audit string
	// What it does it with; tests replace them.
	admin   priv.Caller
	look    func(context.Context) facts.Facts
	ask     func(context.Context, []priv.ImageInfo) []registry.Check
	answers func(context.Context, []string) []string
	backup  func(context.Context, config.Config, string) health.BackupRun
	note    func(project string, since time.Time, over bool) error

	patience, stays time.Duration

	mu sync.Mutex // on the file
}

func newUpdates(opt Options, n *nightly, logf func(string, ...any)) *updates {
	home := "/root"
	if u, err := user.Lookup(opt.User); err == nil {
		home = u.HomeDir
	}
	return &updates{dir: opt.StateDir, logf: logf, audit: app.NewPathsForHome(home, opt.Dev).AuditLog(),
		admin:   priv.Local{},
		look:    func(ctx context.Context) facts.Facts { return facts.GatherFor(ctx, priv.Local{}, nil, opt.User) },
		ask:     registry.Checks,
		answers: answering,
		backup:  n.backup,
		note:    priv.Updating, patience: patience, stays: stays}
}

// answering are the sites that answer.
func answering(ctx context.Context, urls []string) []string {
	if len(urls) == 0 {
		return nil
	}
	targets := make([]sites.Target, len(urls))
	for i, u := range urls {
		targets[i] = sites.Target{URL: u, Route: true}
	}
	var out []string
	for _, r := range sites.Check(ctx, targets, sites.Options{}) {
		if r.Up() {
			out = append(out, r.URL)
		}
	}
	return out
}

// change reads the state, has it changed, and saves it.
func (u *updates) change(how func(*updatesState)) updatesState {
	u.mu.Lock()
	defer u.mu.Unlock()
	path := filepath.Join(u.dir, updatesFile)
	var s updatesState
	readJSON(path, &s)
	was, _ := json.Marshal(s)
	how(&s)
	if is, _ := json.Marshal(s); string(is) != string(was) {
		saveJSON(path, s, 0o644)
	}
	return s
}

func (u *updates) state() updatesState { return u.change(func(*updatesState) {}) }

// step updates the apps if it's their time.
func (u *updates) step(ctx context.Context, cfg config.Config, now time.Time) {
	if len(cfg.Updates.Apps) == 0 {
		return
	}
	day, ok := dueDay(now, cfg.Updates.At, u.state().Day, 1)
	if !ok {
		return
	}
	// Once a night, even if it's cut short.
	u.change(func(s *updatesState) { s.Day, s.Busy = day, true })
	for _, name := range cfg.Updates.Apps {
		run := u.update(ctx, cfg, name)
		if ctx.Err() != nil {
			return // resume sees to it
		}
		u.done(run)
	}
	u.change(func(s *updatesState) { s.Busy = false })
}

// resume sees an update through that was under way when the service stopped,
// as when the server restarted.
func (u *updates) resume(ctx context.Context) {
	s := u.state()
	if s.Under != nil {
		u.logf("the update of %s was cut short", s.Under.Run.Project)
		run := u.finish(ctx, *s.Under, nil)
		if ctx.Err() != nil {
			return
		}
		if run.How == health.UpdateNone {
			run.How, run.Why = health.UpdateSkipped, "it was cut short"
		}
		u.done(run)
	}
	if s.Busy {
		u.change(func(s *updatesState) { s.Busy = false })
	}
}

// done notes down how an app's update went.
func (u *updates) done(run health.UpdateRun) {
	u.logf("scheduled update: %s %s", run.Project, run.Say())
	u.change(func(s *updatesState) {
		before, _ := health.Updates{Runs: s.Runs}.Last(run.Project)
		s.Runs = append([]health.UpdateRun{run}, slices.DeleteFunc(s.Runs, func(r health.UpdateRun) bool { return r.Project == run.Project })...)
		if s.Under = nil; run.News(before) {
			s.News = append(s.News, run)
		}
	})
}

// update brings one app up to date, if there's something new.
func (u *updates) update(ctx context.Context, cfg config.Config, name string) health.UpdateRun {
	run := health.UpdateRun{Project: name, At: time.Now()}
	skip := func(why string) health.UpdateRun {
		run.How, run.Why = health.UpdateSkipped, why
		return run
	}
	f := u.look(ctx)
	if f.DockerErr != "" {
		return skip("Docker couldn't be asked (" + f.DockerErr + ")")
	}
	var mine []priv.Container
	up := map[string]bool{}
	for _, c := range f.Containers {
		if c.Project != name {
			continue
		}
		mine = append(mine, c)
		if c.State == "running" || c.State == "restarting" {
			up[c.Service] = true
		}
		run.From = cmp.Or(run.From, c.Version)
	}
	switch {
	case len(mine) == 0:
		return skip("there's no app with this name")
	case mine[0].ConfigFiles == "" || mine[0].WorkingDir == "":
		return skip("opsie can't find its Compose file")
	case len(up) == 0:
		return skip("it isn't running")
	}

	// Is there anything new?
	images := slices.DeleteFunc(slices.Clone(f.Images), func(i priv.ImageInfo) bool {
		return !slices.ContainsFunc(mine, func(c priv.Container) bool { return c.Name == i.Container })
	})
	left := audit.Left(audit.Read(u.audit, 1000))[name]
	var newest []string
	newer, unknown := false, ""
	for _, c := range u.ask(ctx, images) {
		pair := c.Ref + "=" + c.Remote
		switch {
		case c.Err != "":
			unknown = c.Ref + ": " + c.Err
			continue
		case c.Newer && !slices.Contains(left, pair):
			newer = true
		}
		if !slices.Contains(newest, pair) {
			newest = append(newest, pair)
		}
	}
	switch {
	case !newer && unknown != "":
		return skip("the registry couldn't be asked about " + unknown)
	case !newer:
		run.How = health.UpdateNone
		return run
	}

	// One that's in trouble already couldn't be told from one that doesn't
	// take the update.
	if what := ops.NotUp(mine, name, up); what != "" {
		return skip(what + " as it is")
	}
	var p priv.Preflight
	if err := u.admin.Call(ctx, "docker.preflight", map[string]string{"project": name}, &p); err != nil {
		return skip("the free space couldn't be read (" + err.Error() + ")")
	}
	if blocked, _ := ops.Room(p, false); blocked != "" {
		return skip("there isn't enough free space")
	}
	a := under{Run: run, Tunnel: f.TunnelIn(name, ""), Sites: u.answers(ctx, f.SitesBehind(name, "")), Left: newest}
	for s := range up {
		a.Up = append(a.Up, s)
	}
	slices.Sort(a.Up)
	for _, i := range ops.ImagesOf(f.Containers, name) {
		a.Back = append(a.Back, i.Ref+"="+i.ID)
	}
	b := u.backup(ctx, cfg, name)
	if !b.OK {
		return skip("its backup didn't work (" + b.Err + ")")
	}
	a.Run.Backup = b.Path

	u.change(func(s *updatesState) { s.Under = &a })
	return u.finish(ctx, a, u.run(ctx, "compose.update", map[string]string{"project": name, "mode": "pull"}))
}

// run does something to the server, and writes it in the log of what was done.
func (u *updates) run(ctx context.Context, op string, args map[string]string) error {
	r := ops.Runner{Caller: u.admin, AuditLog: u.audit, Policy: ops.Policy{AllowMutate: true}, By: audit.Schedule}
	return r.Run(ctx, op, args, nil)
}

// finish sees that an app works after its update, which err is what was wrong
// with. If it doesn't work, it goes back.
func (u *updates) finish(ctx context.Context, a under, err error) health.UpdateRun {
	run, name := a.Run, a.Run.Project
	_ = u.note(name, run.At, false)
	defer func() {
		if ctx.Err() == nil {
			_ = u.note(name, run.At, true)
		}
	}()
	if err == nil {
		err = u.works(ctx, a)
	}
	if ctx.Err() != nil {
		return run
	}
	other, to := u.changed(ctx, a)
	switch {
	case err == nil && other:
		run.How, run.To = health.UpdateDone, to
		return run
	case err == nil:
		// What's new was for another kind of processor.
		run.How = health.UpdateNone
		return run
	case !other && u.works(ctx, a) == nil:
		run.How, run.Why = health.UpdateSkipped, reason(err)
		return run // it runs what it ran
	case ctx.Err() != nil:
		return run
	}
	run.Why = reason(err)
	u.logf("%s doesn't work after its update, going back: %s", name, run.Why)
	err = u.run(ctx, "compose.rollback", map[string]string{"project": name, "images": strings.Join(a.Back, " "), "left": strings.Join(a.Left, " ")})
	if err == nil {
		err = u.works(ctx, a)
	}
	run.How = health.UpdateBack
	if err != nil {
		run.How, run.Why = health.UpdateBroken, reason(err)
	}
	return run
}

// changed reports whether an app runs other images than before its update, and
// which version.
func (u *updates) changed(ctx context.Context, a under) (other bool, version string) {
	var list []priv.Container
	if u.admin.Call(ctx, "docker.list", nil, &list) != nil {
		return true, "" // then it's safer to go back
	}
	for _, c := range list {
		if c.Project == a.Run.Project {
			version = cmp.Or(version, c.Version)
		}
	}
	return slices.ContainsFunc(ops.ImagesOf(list, a.Run.Project), func(i audit.Image) bool {
		return !slices.Contains(a.Back, i.Ref+"="+i.ID)
	}), version
}

// works waits until an app does what it did before its update, and sees that
// it stays that way.
func (u *updates) works(ctx context.Context, a under) error {
	name, say := a.Run.Project, func(string) {}
	up := map[string]bool{}
	for _, s := range a.Up {
		up[s] = true
	}
	if err := ops.WaitUp(ctx, u.admin, name, up, u.patience, say); err != nil {
		return err
	}
	if a.Tunnel != "" {
		if _, err := ops.WaitTunnel(ctx, u.admin, a.Tunnel, say); err != nil {
			return err
		}
	}
	if len(a.Sites) > 0 {
		if _, bad, err := ops.WaitSites(ctx, a.Sites, u.patience, say); err != nil {
			return err
		} else if len(bad) > 0 {
			return errors.New("no answer from " + strings.Join(bad, ", "))
		}
	}
	started, err := u.starts(ctx, name)
	if err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(u.stays):
	}
	again, err := u.starts(ctx, name)
	if err != nil {
		return err
	}
	for c, n := range again {
		if n > started[c]+1 { // some restart once to finish an update
			return errors.New(c + " keeps restarting")
		}
	}
	return ops.WaitUp(ctx, u.admin, name, up, ops.UpWithin, say)
}

// starts are how often each of an app's containers was restarted.
func (u *updates) starts(ctx context.Context, name string) (map[string]int, error) {
	var list []priv.Container
	if err := u.admin.Call(ctx, "docker.list", nil, &list); err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, c := range list {
		if c.Project == name {
			out[c.Name] = c.Restarts
		}
	}
	return out, nil
}

// reason is an error in as few words as it has.
func reason(err error) string {
	var n ops.NotUpError
	if errors.As(err, &n) {
		return n.What
	}
	return err.Error()
}

// message is what there's to tell of the last night, all of it in one, or nil.
// In the quiet hours only an app that's broken is told.
func (u *updates) message(n config.Notify, host string, now time.Time) *notify.Message {
	if s := u.state(); s.Busy || len(s.News) == 0 {
		return nil
	}
	var list []notify.Message
	u.change(func(s *updatesState) {
		worst := notify.LevelOK
		for _, r := range s.News {
			m := updateMessage(r)
			m.Host = host
			worst = max(worst, m.Level)
			if n.Level != "crit" || m.Level == notify.LevelCrit {
				list = append(list, m)
			}
		}
		if worst < notify.LevelCrit && n.Quiet(now) {
			list = nil
			return // later
		}
		s.News = nil
	})
	if len(list) == 0 {
		return nil
	}
	m := notify.Join(list, fmt.Sprintf("%d apps were updated", len(list)))
	return &m
}

// updateMessage is how one app's update went.
func updateMessage(r health.UpdateRun) notify.Message {
	m := notify.Message{About: notify.AboutUpdate, Level: notify.LevelWarn}
	at := r.At.Local().Format("15:04")
	why := strings.TrimSuffix(r.Why, ".") + "."
	switch r.How {
	case health.UpdateBack:
		m.Title = r.Project + "'s update was undone"
		m.Lines = []string{"It didn't work: " + why}
		if r.From != "" {
			m.More = []string{"It's back on " + r.From + ", and works."}
		} else {
			m.More = []string{"It's back on what it ran before, and works."}
		}
	case health.UpdateSkipped:
		m.Title = r.Project + " wasn't updated"
		m.Lines = []string{human.Capitalize(why)}
	case health.UpdateBroken:
		m.Title, m.Level = r.Project+" doesn't work after its update", notify.LevelCrit
		m.Lines = []string{human.Capitalize(why)}
		m.More = []string{"Going back to what it ran before didn't help."}
		if r.Backup != "" {
			m.More = append(m.More, "Its backup from "+at+" has its data from before.")
		}
	default:
		m.Title, m.Level = r.Project+" was updated", notify.LevelOK
		m.Lines = []string{"It has the newest version since " + at + "."}
		if r.From != "" && r.To != "" && r.From != r.To {
			m.Lines = []string{"From " + r.From + " to " + r.To + ", at " + at + "."}
		}
	}
	return m
}
