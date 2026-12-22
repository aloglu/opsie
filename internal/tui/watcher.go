package tui

import (
	"context"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/motd"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/past"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/update"
	"github.com/aloglu/opsie/internal/watch"
)

// checksKept is how much of what the checks found is read: a bad week's.
const checksKept = 500

type watcherMsg struct {
	w       health.Watcher
	history []watch.Event
	past    pastState
	cfg     config.Config
	cfgErr  error
}

// readWatcher looks at the background service without needing root: its
// unit file and status are readable by everyone. It also rereads the
// settings, so edits to config.toml show up without restarting.
func (m *Model) readWatcher() tea.Cmd {
	env, before := m.env, m.past
	return func() tea.Msg {
		cfg, cfgErr := config.Load(env.Paths.ConfigFile())
		w := health.Watcher{Dev: env.Dev, Mine: env.Version, ConfigPath: env.Paths.ConfigFile(), Notify: cfg.Notify}
		if !env.Dev {
			if home, err := os.UserHomeDir(); err == nil {
				w.Motd = motd.Installed(home, os.Getenv("SHELL"))
			}
		}
		w.Installed = priv.ServiceInstalled()
		if st, err := daemon.ReadStatus(env.Paths.Service); err == nil {
			w.HaveStatus = true
			w.Version, w.Checked, w.Every = st.Version, st.Checked, st.Every
			w.SendError, w.Problems, w.LastSent = st.SendError, st.Problems, st.LastSent
			w.Heartbeat, w.HeartbeatError = st.Heartbeat, st.HeartbeatError
		}
		w.Backups, w.Updates = daemon.ReadBackups(env.Paths.Service), daemon.ReadUpdates(env.Paths.Service)
		// The server doesn't start again while this runs.
		if before.boots == nil {
			before.boots, _ = past.Boots(context.Background())
		}
		before.installs = past.Installs(time.Now().Add(-weekSpan.d))
		return watcherMsg{w: w, history: daemon.ReadHistory(env.Paths.Service, checksKept), past: before, cfg: cfg, cfgErr: cfgErr}
	}
}

func (m *Model) watcherUpdated(msg watcherMsg) {
	m.watcher, m.haveWatcher, m.history, m.past = msg.w, true, msg.history, msg.past
	m.env.ConfigErr = msg.cfgErr
	if msg.cfgErr == nil {
		m.env.Config = msg.cfg
	}
	m.evaluate()
}

// testAlert sends a test message with the current settings.
func (m *Model) testAlert(f health.Fix) tea.Cmd {
	n := m.env.Config.Notify
	host := m.snap.Host.Hostname
	f.Done = "Test alert sent"
	return m.startJob(m.funcJob(f, m.modalKeys(), nil, func(*job) (tea.Msg, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := notify.Send(ctx, n, notify.Test(host))
		return nil, err
	}, nil))
}

// heartbeatKey is the setting for the service that alerts when the server is
// down.
const heartbeatKey = "notify.heartbeat_url"

// testPing asks for the address of the service that alerts when the server is
// down once, now.
func (m *Model) testPing(f health.Fix) tea.Cmd {
	url := m.env.Config.Notify.HeartbeatURL
	f.Done = "The ping got through"
	return m.startJob(m.funcJob(f, m.modalKeys(), nil, func(*job) (tea.Msg, error) {
		return nil, notify.Ping(context.Background(), url)
	}, nil))
}

// heartbeatSays is how it goes with that service, and what would keep it from
// alerting.
func (m *Model) heartbeatSays(b *detailBuilder) {
	t := m.th
	u, err := url.Parse(m.env.Config.Notify.HeartbeatURL)
	if err != nil {
		return
	}
	w := m.watcher
	switch {
	case w.Running(m.now) && w.HeartbeatError != "":
		b.kv("Last ping", t.warnText.Render(w.HeartbeatError))
	case w.Running(m.now) && !w.Heartbeat.IsZero():
		b.kv("Last ping", human.Duration(m.now.Sub(w.Heartbeat))+" ago")
	case w.Running(m.now):
		b.kv("Last ping", "none yet")
	default:
		b.text("The background checks send the pings, and they're off.", t.warnText)
	}
	if m.isHere(u.Hostname()) {
		b.text(u.Hostname()+" is on this server, so it goes down with it. Use a service that's somewhere else.", t.warnText)
	}
}

// isHere reports whether a host is this server, as far as opsie can tell: its
// own addresses, and the names its tunnels lead to.
func (m *Model) isHere(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || slices.ContainsFunc(m.net.ifaces, func(i metrics.Interface) bool { return slices.Contains(i.Addrs, ip.String()) })
	}
	return host == "localhost" || slices.ContainsFunc(m.facts.Tunnels, func(t priv.Tunnel) bool {
		return slices.ContainsFunc(t.Routes, func(r priv.Route) bool { return strings.EqualFold(r.Host, host) })
	})
}

// sendWeekly sends this week's summary now, built from what the
// background checks recorded.
func (m *Model) sendWeekly(f health.Fix) tea.Cmd {
	n := m.env.Config.Notify
	dir := m.env.Paths.Service
	snap, results, now := m.snap, m.results, m.now
	nightly, runs := m.env.Config.Backup.Nightly, m.watcher.Backups
	f.Done = "Sent this week's summary"
	return m.startJob(m.funcJob(f, m.modalKeys(), nil, func(*job) (tea.Msg, error) {
		samples, _ := history.Read(dir, now.Add(-7*24*time.Hour))
		msg := daemon.Weekly(snap.Host.Hostname, now, snap, results, daemon.ReadHistory(dir, 500), samples, nightly, runs)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return nil, notify.Send(ctx, n, msg)
	}, nil))
}

// historyLines are the recent events for the background checks' detail.
func (m *Model) historyLines(b *detailBuilder) {
	t := m.th
	if len(m.history) == 0 {
		return
	}
	b.heading("Recent")
	for _, e := range m.history[:min(len(m.history), 15)] {
		when := human.Duration(m.now.Sub(e.At)) + " ago"
		if m.now.Sub(e.At) > 24*time.Hour {
			when = e.At.Local().Format("2 Jan 15:04")
		}
		b.row(t.dim.Render(fit(when, 10)) + " " + e.Line())
	}
}

// loginSummary adds or removes `opsie motd` in your login file. It runs
// as you and only touches the lines opsie added.
func (m *Model) loginSummary(on bool) tea.Cmd {
	if m.modal != nil {
		m.modal.stage = stageView // as after any setting
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return m.setFlash(err.Error(), flashError, 5*time.Second)
	}
	shell := os.Getenv("SHELL")
	if on {
		exe, err := update.Executable()
		if err == nil {
			var path string
			path, err = motd.Install(home, shell, exe)
			if err == nil {
				return tea.Batch(m.setFlash("The summary shows when you log in (in "+tildePath(path)+")", flashOK, 6*time.Second), m.readWatcher())
			}
		}
		return m.setFlash("Couldn't set it up: "+err.Error(), flashError, 6*time.Second)
	}
	if _, _, err := motd.Remove(home, shell); err != nil {
		return m.setFlash("Couldn't remove it: "+err.Error(), flashError, 6*time.Second)
	}
	return tea.Batch(m.setFlash("The summary won't show at login anymore", flashOK, 5*time.Second), m.readWatcher())
}
