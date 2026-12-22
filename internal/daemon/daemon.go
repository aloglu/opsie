// Package daemon is opsie's background service: it runs the same checks as
// the dashboard on a schedule, keeps a history, and sends alerts.
package daemon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/watch"
)

// Options say where the service reads and writes.
type Options struct {
	ConfigPath string
	User       string // whose server this is, for checks about "you"
	StateDir   string
	Version    string
	Log        io.Writer
	// Dev is a development build, whose backups go in their own folder.
	Dev bool
}

// Status is what the service last did, for the dashboard to show.
type Status struct {
	Version   string    `json:"version"`
	PID       int       `json:"pid"`
	Started   time.Time `json:"started"`
	Checked   time.Time `json:"checked"`
	Every     int       `json:"every"` // seconds between checks
	Crit      int       `json:"crit"`
	Warn      int       `json:"warn"`
	Targets   bool      `json:"targets"`
	Problems  []string  `json:"problems,omitempty"` // config mistakes
	SendError string    `json:"send_error,omitempty"`
	LastSent  time.Time `json:"last_sent,omitzero"`
	// Heartbeat is when the service that alerts when the server is down was
	// last told that it's up, and HeartbeatError why not since.
	Heartbeat      time.Time `json:"heartbeat,omitzero"`
	HeartbeatError string    `json:"heartbeat_error,omitempty"`
	// Issues are the results that need attention, worst first, for the
	// login summary.
	Issues []Issue `json:"issues,omitempty"`
}

// Issue is one result that needs attention.
type Issue struct {
	Status  health.Status `json:"status"`
	Title   string        `json:"title"`
	Summary string        `json:"summary,omitempty"`
}

// Fresh reports whether the status is recent enough to trust: the service
// wrote it within a few of its checks.
func (s Status) Fresh(now time.Time) bool {
	every := time.Duration(max(s.Every, 30)) * time.Second
	return !s.Checked.IsZero() && now.Sub(s.Checked) < 3*every+time.Minute
}

const (
	statusFile  = "status.json"
	stateFile   = "state.json"
	historyFile = "history.jsonl"
	// historyMax is how big the history grows before its older half goes.
	historyMax = 1 << 20
)

// Run checks until ctx ends.
func Run(ctx context.Context, opt Options) error {
	if os.Geteuid() != 0 {
		return errors.New("the background service runs as root; install it from the dashboard, or run it with sudo")
	}
	if err := os.MkdirAll(opt.StateDir, 0o755); err != nil {
		return err
	}
	var logMu sync.Mutex
	logf := func(format string, a ...any) {
		if opt.Log != nil {
			logMu.Lock()
			fmt.Fprintf(opt.Log, format+"\n", a...)
			logMu.Unlock()
		}
	}
	state := loadState(filepath.Join(opt.StateDir, stateFile))
	st := Status{Version: opt.Version, PID: os.Getpid(), Started: time.Now()}
	collector := metrics.NewCollector()
	collector.Collect(ctx) // the first reading gives rates something to compare
	rec := &history.Recorder{Dir: opt.StateDir}
	apps, services, visits := history.Apps(opt.StateDir), history.Services(opt.StateDir), history.Sites(opt.StateDir)
	logf("opsie %s watching, state in %s", opt.Version, opt.StateDir)
	nb := &nightly{opt: opt, call: priv.Local{}.Call, logf: logf}
	nb.updates = newUpdates(opt, nb, logf)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		nb.loop(ctx)
	}()
	hb := newHeartbeat(logf)
	wg.Add(1)
	go func() {
		defer wg.Done()
		hb.loop(ctx)
	}()
	defer wg.Wait()
	sp := &SpendWatch{}
	out := newSender(opt.StateDir, logf)
	var lastStateRaw []byte

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
		cfg, cfgErr := config.Load(opt.ConfigPath)
		st.Problems = cfg.Problems()
		if cfgErr != nil {
			st.Problems = append([]string{cfgErr.Error()}, st.Problems...)
		}
		if cfgErr == nil {
			hb.to(cfg.Notify.HeartbeatURL)
		}
		now := time.Now()
		saved := health.Saved{Last: priv.LastBackups(BackupsDir(cfg, opt.User, opt.Dev)), Skip: cfg.Backup.Skip, Keep: cfg.Backup.Keep}
		results, snap, f := check(ctx, collector, cfg, opt, saved, sp.Read(ctx, cfg.Agents, now))
		if err := rec.Add(history.FromSnapshot(snap)); err != nil {
			logf("couldn't record the history: %v", err)
		}
		if apps.Due(now) {
			if err := apps.Add(now, appUse(f.Containers)); err != nil {
				logf("couldn't record what each app uses: %v", err)
			}
		}
		if services.Due(now) {
			if err := services.Add(now, serviceUse(metrics.ReadServices())); err != nil {
				logf("couldn't record what each service uses: %v", err)
			}
		}
		if err := visits.Add(f.Sites); err != nil {
			logf("couldn't record how the sites answered: %v", err)
		}

		msg, alerts, events := state.Step(results, now, cfg.Notify)
		st.Targets = cfg.Notify.Targets()
		if msg != nil {
			logf("%s", msg.Log())
		}
		for i := range alerts {
			alerts[i].Message.Host = snap.Host.Hostname
		}
		out.flush(ctx, cfg.Notify, now)
		out.alerts(ctx, cfg.Notify, alerts)
		if f.FailuresErr == "" {
			msgs, saveLogins := loginAlerts(opt.StateDir, f, cfg.Notify, snap.Host.Hostname, now)
			for _, m := range msgs {
				logf("%s", m.Log())
				out.tell(ctx, cfg.Notify, m, now)
			}
			saveLogins()
		}
		if m := nb.updates.message(cfg.Notify, snap.Host.Hostname, now); m != nil {
			logf("%s", m.Log())
			out.tell(ctx, cfg.Notify, *m, now)
		}
		appendHistory(filepath.Join(opt.StateDir, historyFile), events)
		if st.Targets && cfg.Notify.Weekly != "" {
			weeklyStep(opt.StateDir, cfg.Notify.Weekly, now, func() notify.Message {
				samples, _ := history.Read(opt.StateDir, now.Add(-7*24*time.Hour))
				return Weekly(snap.Host.Hostname, now, snap, results, ReadHistory(opt.StateDir, 500), samples, cfg.Backup.Nightly, ReadBackups(opt.StateDir))
			}, func(m notify.Message) { out.tell(ctx, cfg.Notify, m, now) })
		}
		out.round(&st, now)
		hb.say(&st)
		if raw, err := json.MarshalIndent(state, "", "  "); err == nil && !bytes.Equal(raw, lastStateRaw) {
			writeAtomic(filepath.Join(opt.StateDir, stateFile), raw, 0o600)
			lastStateRaw = raw
		}
		st.Checked, st.Every = now, cfg.CheckSeconds
		st.Crit, st.Warn = health.Issues(results)
		st.Issues = nil
		for _, r := range results {
			if r.Status >= health.Warn {
				st.Issues = append(st.Issues, Issue{Status: r.Status, Title: r.Title, Summary: r.Summary})
			}
		}
		saveJSON(filepath.Join(opt.StateDir, statusFile), st, 0o644)

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(cfg.CheckSeconds)*time.Second - time.Second):
		}
	}
}

func check(ctx context.Context, c *metrics.Collector, cfg config.Config, opt Options, saved health.Saved, spend health.Spending) ([]health.Result, metrics.Snapshot, facts.Facts) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	snap := c.Collect(ctx)
	f := facts.GatherFor(ctx, priv.Local{}, nil, opt.User)
	f.CheckOnline(ctx, cfg)
	return health.Evaluate(health.Readings{Snap: snap, HaveSnap: true, Facts: f, HaveFacts: true, Thresholds: cfg.Thresholds, Sites: cfg.Sites, PublicPorts: cfg.Docker.PublicPorts,
		Nightly: health.Nightly{Apps: cfg.Backup.Nightly, At: cfg.Backup.At, Every: cfg.Backup.EveryDays, Runs: ReadBackups(opt.StateDir), Running: true}, HaveNightly: true,
		Updates: health.Updates{Apps: cfg.Updates.Apps, At: cfg.Updates.At, Runs: ReadUpdates(opt.StateDir), Running: true},
		Saved:   saved, HaveSaved: true, Spending: spend}), snap, f
}

// appUse is what each running container has used, by ID, with the app it's
// part of: its Compose project, or itself. On version 1 of control groups
// only the CPU can be had this way.
func appUse(list []priv.Container) map[string]history.Use {
	out := map[string]history.Use{}
	for _, c := range list {
		if c.State != "running" || c.ID == "" {
			continue
		}
		use := history.Use{App: c.Project}
		if use.App == "" {
			use.App = c.Name
		}
		if u, ok := metrics.ReadContainer(c.ID); ok {
			use.Usec, use.Mem, use.HaveMem = u.CPU, u.Mem, true
			if u.PID > 0 {
				use.Rx, use.Tx, use.HaveNet = priv.ContainerNet(u.PID)
			}
		} else if use.Usec, ok = metrics.ContainerCPU(c.ID); !ok {
			continue
		}
		out[c.ID] = use
	}
	return out
}

// serviceUse is the same for the system's services.
func serviceUse(list map[string]metrics.ServiceUse) map[string]history.Use {
	out := map[string]history.Use{}
	for name, u := range list {
		out[name] = history.Use{App: name, Usec: u.CPU, Mem: u.Mem, HaveMem: true}
	}
	return out
}

func loadState(path string) *watch.Watch {
	s := &watch.Watch{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, s)
	}
	return s
}

func saveJSON(path string, v any, mode os.FileMode) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return
	}
	writeAtomic(path, data, mode)
}

func writeAtomic(path string, data []byte, mode os.FileMode) {
	tmp := path + ".tmp"
	if os.WriteFile(tmp, data, mode) == nil {
		_ = os.Chmod(tmp, mode)
		_ = os.Rename(tmp, path)
	}
}

func appendHistory(path string, events []watch.Event) {
	if len(events) == 0 {
		return
	}
	if info, err := os.Stat(path); err == nil && info.Size() > historyMax {
		trimHistory(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, e := range events {
		_ = enc.Encode(e)
	}
}

// trimHistory keeps the newer half of the history.
func trimHistory(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	half := data[len(data)/2:]
	if i := strings.IndexByte(string(half), '\n'); i >= 0 {
		half = half[i+1:]
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(half); err != nil {
		tmp.Close()
		return
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return
	}
	if tmp.Close() == nil {
		_ = os.Rename(tmp.Name(), path)
	}
}

// ReadStatus reads what the service in dir last did.
func ReadStatus(dir string) (Status, error) {
	var s Status
	data, err := os.ReadFile(filepath.Join(dir, statusFile))
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(data, &s)
}

// ReadHistory returns up to n of the newest events, newest first.
func ReadHistory(dir string, n int) []watch.Event {
	if n <= 0 {
		return nil
	}
	f, err := os.Open(filepath.Join(dir, historyFile))
	if err != nil {
		return nil
	}
	defer f.Close()
	var all []watch.Event
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e watch.Event
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			all = append(all, e)
		}
	}
	out := make([]watch.Event, 0, n)
	for i := len(all) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, all[i])
	}
	return out
}

func readJSON(path string, v any) {
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, v)
	}
}
