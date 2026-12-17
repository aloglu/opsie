package tui

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/speedtest"
)

// The Network tab: traffic, the sites and how a visit reaches them, a
// speed test and the server's addresses.

type netState struct {
	ifaces []metrics.Interface
	// results are the speed tests so far, newest first.
	results []speedtest.Result
	loaded  bool
	// test is the one running now.
	test    *speedtest.Test
	started time.Time
	err     string
}

type (
	netMsg struct {
		ifaces  []metrics.Interface
		results []speedtest.Result
	}
	speedMsg struct {
		results []speedtest.Result
		err     error
	}
)

func (m *Model) speedFile() string { return filepath.Join(m.env.Paths.State, "speedtest.json") }

// networkPoll reads the interfaces and the remembered speed tests.
func (m *Model) networkPoll() tea.Cmd {
	path := m.speedFile()
	return func() tea.Msg {
		return netMsg{ifaces: metrics.Interfaces(), results: speedtest.Load(path)}
	}
}

func (m *Model) netUpdated(msg netMsg) {
	m.net.ifaces, m.net.loaded = msg.ifaces, true
	if m.net.test == nil {
		m.net.results = msg.results
	}
}

// runSpeedTest starts a test; the page shows its progress as it goes.
func (m *Model) runSpeedTest() tea.Cmd {
	if m.net.test != nil {
		return nil
	}
	test := &speedtest.Test{}
	m.net.test, m.net.started, m.net.err = test, time.Now(), ""
	m.modal = nil
	path := m.speedFile()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		res, err := test.Run(ctx)
		if err != nil {
			return speedMsg{results: speedtest.Load(path), err: err}
		}
		list, _ := speedtest.Save(path, res)
		return speedMsg{results: list}
	}
}

func (m *Model) speedDone(msg speedMsg) tea.Cmd {
	m.net.test, m.net.results = nil, msg.results
	if msg.err != nil {
		m.net.err = msg.err.Error()
		return m.setFlash("Speed test: "+msg.err.Error(), flashError, 6*time.Second)
	}
	if len(msg.results) > 0 {
		r := msg.results[0]
		return m.setFlash(fmt.Sprintf("↓ %s  ↑ %s  %s", bitRate(r.Down), bitRate(r.Up), human.Seconds(r.Ping)), flashOK, 6*time.Second)
	}
	return nil
}

// bitRate writes a speed the way connections are sold: in bits.
func bitRate(bps float64) string {
	switch {
	case bps >= 1e9:
		return fmt.Sprintf("%.2f Gbps", bps/1e9)
	case bps >= 1e8:
		return fmt.Sprintf("%.0f Mbps", bps/1e6)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f Mbps", bps/1e6)
	}
	return fmt.Sprintf("%.0f kbps", bps/1e3)
}

func ms(d time.Duration) string {
	if d < 10*time.Millisecond {
		return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
	}
	return fmt.Sprintf("%.0f ms", float64(d)/float64(time.Millisecond))
}

func (m *Model) networkSections(inner int) []section {
	out := []section{m.trafficSection(inner)}
	if s, ok := m.siteSpeeds(inner); ok {
		out = append(out, s)
	}
	// How the server is reached from outside belongs with the network,
	// whether or not the tunnel happens to run in a container.
	for _, tn := range m.facts.Tunnels {
		out = append(out, m.pathSection(tn, inner))
	}
	return append(out, m.speedSection(inner), m.addrSection(inner))
}

// siteSpeeds is every public address, the tunnel's and the ones added in
// Settings, with the app it leads to and how fast it answered.
func (m *Model) siteSpeeds(inner int) (section, bool) {
	t := m.th
	s := section{title: "Sites"}
	down := 0
	for _, tn := range m.facts.Tunnels {
		if !tn.Remote {
			s.outro = append(s.outro, wrap(t.dim.Render("The hostnames of "+tn.Name+" are set in a local config file, which opsie doesn't read."), inner)...)
			continue
		}
		for _, r := range tn.Routes {
			icon, right := t.okText.Render("●"), ""
			// A route counts once however many ways it's down.
			isDown := false
			if c, ok := m.routeContainer(r); ok {
				right = t.subtle.Render(appOf(c))
				if c.State != "running" {
					icon, right = t.statusIcon(health.Crit), t.dangerText.Render(appOf(c)+" stopped")
					isDown = true
				}
			} else {
				right = t.subtle.Render(m.serviceName(r.Service))
			}
			if o, ok := m.originError(tn, r.Host); ok && health.OriginDown(o, m.facts.Sites) {
				icon, right = t.statusIcon(health.Warn), t.warnText.Render("can't reach its app")
				isDown = true
			}
			if site, ok := m.site("https://" + r.Host + r.Path); ok {
				switch {
				case !site.Up():
					icon, right = t.statusIcon(health.Crit), t.dangerText.Render("down")
					isDown = true
				default:
					right += "  " + fmt.Sprintf("%6s", ms(site.Took))
				}
			}
			if isDown {
				down++
			}
			s.entries = append(s.entries, entry{id: routeID(r), lines: m.itemRow(icon+" "+r.Host+r.Path, right, inner)})
		}
	}
	for _, r := range m.extraSites() {
		icon, right := t.okText.Render("●"), t.dim.Render(fmt.Sprintf("%d", r.Status))+"  "+fmt.Sprintf("%6s", ms(r.Took))
		if !r.Up() {
			icon, right = t.statusIcon(health.Crit), t.dangerText.Render("down")
			down++
		}
		s.entries = append(s.entries, entry{id: "site:" + r.URL, lines: m.itemRow(icon+" "+r.Host, right, inner)})
	}
	if len(s.entries) == 0 && len(s.outro) == 0 {
		return s, false
	}
	s.badge = t.dim.Render("how fast they answer")
	if down > 0 {
		s.badge = t.dangerText.Render(fmt.Sprintf("%d down", down))
	}
	return s, true
}

// serviceName is what a route that doesn't name a container leads to: the
// app whose name is in its socket's path or its address, as with
// unix:/run/ntfy/ntfy.sock or http://alog-fluxer-proxy:8080, opsie, or the
// address itself, shortened.
func (m *Model) serviceName(service string) string {
	rest := service
	if _, after, ok := strings.Cut(service, "://"); ok {
		rest = after
	}
	rest = strings.TrimPrefix(rest, "unix:")
	words := strings.FieldsFunc(strings.ToLower(rest), func(r rune) bool { return strings.ContainsRune("/:.-_", r) })
	has := map[string]bool{}
	for _, w := range words {
		has[w] = true
	}
	if has["opsie"] {
		return "opsie"
	}
	for _, p := range m.projects() {
		if p.name != "" && has[strings.ToLower(p.name)] {
			return p.name
		}
	}
	if strings.HasPrefix(service, "unix:") {
		return filepath.Base(rest)
	}
	return rest
}

// appOf is the app a container is part of: its project, or itself.
func appOf(c priv.Container) string {
	if c.Project != "" {
		return c.Project
	}
	return c.Name
}

// pathSection draws how a visit gets in: from Cloudflare, over the
// tunnel's connections, to the apps behind it, each step marked with how
// it's doing, so a break shows where it is.
func (m *Model) pathSection(tn priv.Tunnel, inner int) section {
	t := m.th
	title := "Path from the internet"
	if len(m.facts.Tunnels) > 1 {
		title += " · " + tn.Name
	}
	st, word := tunnelLook(tn)
	s := section{title: title, badge: lipgloss.NewStyle().Foreground(t.statusColor(st)).Render(word)}
	if st == health.OK {
		s.badge = t.okText.Render(word)
	}
	node := func(st health.Status, name, right string) []string {
		mark := t.okText.Render("●")
		if st > health.OK && st != health.Info {
			mark = t.statusIcon(st)
		}
		return m.itemRow(mark+" "+t.bold.Render(name), t.dim.Render(right), inner)
	}
	link := func(text string) string {
		return t.borderText.Render("│") + " " + t.subtle.Render(fit(text, inner-2))
	}

	// Cloudflare, and the connections to it.
	cf := health.OK
	if !tn.Running || (tn.HaveReady && tn.Ready == 0) {
		cf = health.Crit
	}
	lines := node(cf, "Cloudflare", strings.Join(tn.Locations, " · "))
	conn := "connections unknown"
	if tn.HaveReady {
		conn = human.Plural(tn.Ready, "connection", "connections")
	}
	if tn.Drops > 0 {
		conn += " · " + human.Plural(tn.Drops, "drop", "drops") + " in 24h"
	}
	lines = append(lines, link(conn))

	// The tunnel itself.
	run := health.OK
	since := ""
	switch {
	case !tn.Running:
		run, since = health.Crit, "stopped"
	case !tn.Since.IsZero():
		since = "up " + human.Duration(m.now.Sub(tn.Since))
	}
	lines = append(lines, node(run, "Tunnel", since)...)

	// What it leads to.
	apps, stopped, opsie := map[string]bool{}, 0, false
	for _, r := range tn.Routes {
		if c, ok := m.routeContainer(r); ok {
			apps[appOf(c)] = true
			if c.State != "running" {
				stopped++
			}
		} else if name := m.serviceName(r.Service); name == "opsie" {
			opsie = true
		} else if name != r.Service {
			apps[name] = true
		}
	}
	if tn.Remote {
		lines = append(lines, link(human.Plural(len(tn.Routes), "public hostname", "public hostnames")))
		name := human.Plural(len(apps), "app", "apps")
		if opsie {
			name += " and opsie"
		}
		end := health.OK
		right := ""
		if stopped > 0 {
			end, right = health.Crit, human.Plural(stopped, "stopped", "stopped")
		}
		lines = append(lines, node(end, name, right)...)
	}
	s.entries = []entry{{id: "tunnel:" + tn.Name, lines: lines, block: true}}
	return s
}

// addrSection is where the server can be reached: its public addresses,
// its interfaces, and Tailscale's when it's there.
func (m *Model) addrSection(inner int) section {
	t := m.th
	s := section{title: "Addresses"}
	if !m.net.loaded {
		s.intro = []string{t.dim.Render("Reading…")}
		return s
	}
	var public []string
	virtual := 0
	var rows []string
	for _, f := range m.net.ifaces {
		if strings.HasPrefix(f.Name, "tailscale") {
			addrs := strings.Join(f.Addrs, ", ")
			if addrs == "" {
				addrs = "no address"
			}
			rows = append(rows, m.fact("Tailscale", addrs, inner)...)
			continue
		}
		if f.Virtual {
			virtual++
			continue
		}
		for _, a := range f.Addrs {
			ip := net.ParseIP(strings.Split(a, "/")[0])
			if ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() {
				public = append(public, a)
			}
		}
		state := t.okText.Render("up")
		if !f.Up {
			state = t.subtle.Render("down")
		}
		rows = append(rows, m.fact("Interface", f.Name+", "+state, inner)...)
		rows = append(rows, t.dim.Render(fit(fmt.Sprintf("  since boot ↓ %s  ↑ %s", human.Bytes(f.RxBytes), human.Bytes(f.TxBytes)), inner)))
	}
	for i, a := range public {
		label := ""
		if i == 0 {
			label = "Public"
		}
		s.intro = append(s.intro, m.fact(label, a, inner)...)
	}
	s.intro = append(s.intro, rows...)
	if virtual > 0 {
		s.intro = append(s.intro, t.dim.Render(fit("and "+human.Plural(virtual, "more for containers", "more for containers"), inner)))
	}
	if len(s.intro) == 0 {
		s.intro = []string{t.dim.Render("None found")}
	}
	return s
}

// trafficSection is the traffic as an item. networkPage draws it, as
// charts of the last day.
func (m *Model) trafficSection(int) section {
	return section{title: "Traffic", entries: []entry{{id: "history:net"}}}
}

func (m *Model) speedSection(inner int) section {
	t := m.th
	s := section{title: "Speed test"}
	paint := func(c colorT, text string) string { return lipgloss.NewStyle().Foreground(c).Bold(true).Render(text) }
	if test := m.net.test; test != nil {
		phase, bps := test.Progress()
		s.badge = t.infoText.Render("running")
		line := "Starting…"
		switch phase {
		case "ping":
			line = "Timing the round trip…"
		case "download":
			line = paint(t.primary, "↓") + " Downloading  " + t.bold.Render(bitRate(bps))
		case "upload":
			line = paint(t.secondary, "↑") + " Uploading  " + t.bold.Render(bitRate(bps))
		}
		// How far along, of the twenty seconds or so it takes.
		pct := min(m.now.Sub(m.net.started).Seconds()/20*100, 100)
		s.intro = []string{fit(line, inner), t.gauge(pct, inner, t.info)}
		return s
	}
	if m.net.err != "" {
		for _, line := range wrap("The last one didn't finish: "+m.net.err, inner) {
			s.intro = append(s.intro, t.warnText.Render(line))
		}
	}
	if len(m.net.results) > 0 {
		r := m.net.results[0]
		s.badge = t.subtle.Render(human.Duration(m.now.Sub(r.At)) + " ago")
		lines := m.itemRow(paint(t.primary, "↓")+" Download", t.bold.Render(bitRate(r.Down)), inner)
		lines = append(lines, m.itemRow(paint(t.secondary, "↑")+" Upload", t.bold.Render(bitRate(r.Up)), inner)...)
		about := ms(r.Ping) + t.dim.Render(" · varies by "+ms(r.Jitter))
		lines = append(lines, m.itemRow(t.subtle.Render("  Round trip"), about, inner)...)
		// Running another is in its popup.
		s.entries = append(s.entries, entry{id: "speedtest", lines: lines, block: true})
		return s
	}
	if m.net.loaded {
		s.intro = append(s.intro, wrap("How fast this server's connection is, measured against Cloudflare.", inner)...)
	}
	s.entries = append(s.entries, entry{id: "do:speedtest", lines: m.action("Run a speed test", inner)})
	return s
}

func (m *Model) speedDetail(b *detailBuilder) detail {
	t := m.th
	plain := lipgloss.NewStyle()
	b.text("Measures the connection to the nearest Cloudflare data center: latency, download and upload.", plain)
	b.text("Uses up to 750 MB of traffic.", t.subtle)
	head := ""
	for i, r := range m.net.results {
		if i == 0 {
			head = headline(t, health.Info, "↓ "+bitRate(r.Down)+"  ↑ "+bitRate(r.Up), ms(r.Ping))
			b.para = true
		}
		if i == 8 {
			break
		}
		via := ""
		if r.Server != "" {
			via = t.dim.Render(" · " + r.Server)
		}
		b.row(t.subtle.Render(r.At.Local().Format("2 Jan 15:04")) + fmt.Sprintf("  ↓ %s  ↑ %s  %s", bitRate(r.Down), bitRate(r.Up), ms(r.Ping)) + via)
	}
	if len(m.net.results) > 0 {
		b.text("The letters are the data center's nearest airport. This is the server's speed, not a visitor's.", t.dim)
	}
	return detail{title: "Speed test", headline: head, body: b.body, fixes: []health.Fix{{Label: "Run a speed test", Special: "speedtest:run"}}}
}
