package tui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/priv"
)

// Preview renders one frame of the dashboard at a given size with live
// data, for checking layouts without resizing a terminal. It backs the
// hidden `opsie preview WxH` command.
func Preview(env *app.Env, width, height int, screen string) string {
	m := New(env)
	// A preview can't ask a terminal about its background, so it's told.
	switch os.Getenv("OPSIE_GROUND") {
	case "dark":
		m.ground = groundDark
	case "light":
		m.ground = groundLight
	}
	m.applyTheme()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	m.Update(sampleMsg(m.collector.Collect(ctx)))
	admin, err := priv.Start(ctx)
	if admin != nil {
		defer admin.Close()
	}
	m.admin, m.adminErr = admin, err
	// A second sample gives CPU and network rates something to compare.
	time.Sleep(time.Second)
	m.Update(sampleMsg(m.collector.Collect(ctx)))
	f := facts.Gather(ctx, admin, err)
	f.CheckOnline(ctx, env.Config)
	m.Update(factsMsg(f))
	m.Update(onlineMsg(f))
	m.Update(m.readWatcher()())
	// OPSIE_DESIGN draws it in a design without choosing it. It comes after
	// the config has been read again.
	if name := os.Getenv("OPSIE_DESIGN"); name != "" {
		m.env.Config.Design = name
	}
	m.width, m.height = width, height
	m.hist = histState{}
	if msg := m.loadHistory(); msg != nil {
		m.Update(msg())
	}

	// run executes a command and feeds its message back, like the program
	// loop would.
	run := func(cmd func() tea.Cmd) {
		if c := cmd(); c != nil {
			if msg := c(); msg != nil {
				m.Update(msg)
			}
		}
	}
	// runAll is run for commands that batch others.
	var runAll func(c tea.Cmd)
	runAll = func(c tea.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				runAll(c)
			}
		case nil:
		default:
			m.Update(msg)
		}
	}
	name, arg, _ := strings.Cut(screen, ":")
	switch name {
	case "", "now":
		// now:21:45 is the page at that time, in a design.
		if at, err := time.ParseInLocation("15:04", arg, m.now.Location()); err == nil {
			y, mo, d := m.now.Date()
			if at = at.AddDate(y, int(mo)-1, d-1); at.After(m.now) {
				at = at.AddDate(0, 0, -1)
			}
			m.travel(m.stepOf(at))
		}
	case "menu":
		m.toggleMenu()
	case "explore":
		if arg == "" {
			arg = "/"
		}
		runAll(m.explore(arg, false))
	case "clean":
		runAll(m.runFix(health.Fix{Special: "clean"}))
	case "help":
		m.openKeys()
	case "detail":
		if arg != "" {
			m.openItem(tabNow, arg)
		} else {
			m.openSelected()
		}
	case "find":
		runAll(m.pollServices())
		m.openFind()
		m.find.input.SetValue(arg)
	case "security", "updates", "services", "procs", "system", "settings", "storage", "network", "agents":
		if name == "procs" {
			name = "processes"
		}
		m.tab, _ = tabNamed(name)
		runAll(m.tabPoll())
		if m.tab == tabStorage {
			// Measuring / asked for the biggest folders in it, in a command
			// nothing here ran: ask again.
			for path, e := range m.du {
				if e.loading {
					delete(m.du, path)
				}
			}
			for range 3 {
				runAll(m.storagePoll())
				for path, e := range m.du {
					if e.loading {
						delete(m.du, path)
					}
				}
			}
		}
		if arg != "" && strings.HasPrefix(arg, "unit:") {
			runAll(m.pollServices())
		}
		if strings.HasPrefix(arg, "logs:") {
			run(func() tea.Cmd { return m.openUnitLogs(strings.TrimPrefix(arg, "logs:")) })
		} else if arg != "" {
			m.openItem(m.tab, arg)
		}
	case "backup":
		m.tab = tabApps
		run(m.pollDocker)
		runAll(m.runFix(health.Fix{Special: "backup:" + arg}))
	case "docker", "apps", "container", "project", "prune", "logs":
		m.tab = tabApps
		m.dock.dfAt = time.Time{}
		run(m.pollDocker)
		run(m.pollDocker) // a second reading gives network speeds
		switch name {
		case "container":
			m.openItem(tabApps, "ctr:"+arg)
		case "project":
			m.openItem(tabApps, "proj:"+arg)
			run(func() tea.Cmd { return m.preflight(arg) })
		case "prune":
			m.openItem(tabApps, "prune")
		case "logs":
			run(func() tea.Cmd { return m.openLogs(arg) })
		case "docker", "apps":
			if arg != "" {
				m.openItem(tabApps, arg)
			}
		}
	}
	return m.render()
}
