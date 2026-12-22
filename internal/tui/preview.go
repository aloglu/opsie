package tui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/priv"
)

// Preview renders one frame of the dashboard at a given size with live
// data, for checking layouts without resizing a terminal. It backs the
// hidden `opsie preview WxH` command.
func Preview(env *app.Env, width, height int, screen string) string {
	m := New(env)
	m.motion.live = false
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
	if read := m.loadBackups(false); read != nil {
		m.Update(read())
	}
	// OPSIE_DESIGN draws it in a design without choosing it. It comes after
	// the config has been read again.
	if name := os.Getenv("OPSIE_DESIGN"); name != "" {
		m.env.Config.Design = name
	}
	if m.env.Config.Graphs == "live" {
		// There are only two readings yet: the recorded day says more.
		m.env.Config.Graphs = "1h"
	}
	m.width, m.height = width, height
	m.hist = histState{}
	if msg := m.loadHistory(); msg != nil {
		m.Update(msg())
	}

	// runAll executes commands and feeds their messages back, like the
	// program loop would.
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
	case "menu":
		runAll(m.toggleMenu())
	case "help", "keys":
		m.openKeys()
	case "find":
		runAll(m.pollServices())
		runAll(m.pollDocker())
		m.openFind()
		m.find.input.SetValue(arg)
	case "explore":
		if arg == "" {
			arg = "/"
		}
		runAll(m.explore(arg, false))
	case "logs":
		// logs:chat is a container's log, logs:unit:docker.service a service's,
		// and logs:own opsie's.
		source := ""
		if arg == ownLog || strings.HasPrefix(arg, "unit:") {
			source = arg
		} else if arg != "" {
			source = "ctr:" + arg
		}
		runAll(m.openLog(source))
	default:
		if name == "" {
			name = "overview"
		}
		tab, ok := tabNamed(name)
		if !ok {
			return "opsie has no page called " + name + ".\n"
		}
		m.hist = histState{}
		runAll(m.switchTab(tab))
		if tab == tabServices || tab == tabNetwork {
			runAll(m.pollDocker()) // a second reading gives network speeds
		}
		for range 3 * map[bool]int{true: 1}[tab == tabStorage] {
			// Measuring a disk asks for the biggest folders in it, in a
			// command nothing here ran: ask again.
			for path, e := range m.du {
				if e.loading {
					delete(m.du, path)
				}
			}
			runAll(m.storagePoll())
		}
		// services:proj:site:details are the details behind its card.
		arg, deep := strings.CutSuffix(arg, ":details")
		if at, err := time.ParseInLocation("15:04", arg, m.now.Location()); err == nil {
			// overview:21:45 is the page at that time.
			y, mo, d := m.now.Date()
			if at = at.AddDate(y, int(mo)-1, d-1); at.After(m.now) {
				at = at.AddDate(0, 0, -1)
			}
			m.travelTo(at)
		} else if arg != "" {
			runAll(m.openItem(tab, arg))
			if m.modal != nil {
				m.modal.deep = deep
			}
		}
	}
	return m.render()
}
