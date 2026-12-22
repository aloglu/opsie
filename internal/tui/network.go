package tui

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/speedtest"
)

// The Network page: traffic, who uses it, the sites, and how the
// server is reached.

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
	// What it was started from shows how it goes.
	m.net.test, m.net.started, m.net.err = test, time.Now(), ""
	if m.modal != nil && m.modal.direct {
		m.modal = &modal{key: "speedtest"}
	}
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

func (m *Model) networkCharts() []design.Chart {
	n := m.snap.Net
	if !n.Ready {
		return nil
	}
	var out []design.Chart
	for i, r := range m.netFlows() {
		total, ok := m.carried(r.pick)
		switch {
		case ok:
			r.note = human.Bytes(total) + " in 24 hours"
		case i == 0:
			r.note = human.Bytes(n.RxTotal) + " since boot"
		default:
			r.note = human.Bytes(n.TxTotal) + " since boot"
		}
		out = append(out, m.chart(r, m.graphSpan()))
	}
	return out
}

// carried is how much a rate came to over the last day, from what's
// recorded of it.
func (m *Model) carried(pick func(history.Sample) (float64, bool)) (uint64, bool) {
	if !m.haveDay() {
		return 0, false
	}
	from, _ := m.window(daySpan)
	total := 0.0
	var last time.Time
	for _, s := range m.hist.samples {
		if s.At.Before(from) {
			continue
		}
		if v, ok := pick(s); ok && !last.IsZero() {
			// A stretch without samples isn't counted.
			total += v * min(s.At.Sub(last), 5*time.Minute).Seconds()
		}
		last = s.At
	}
	return uint64(total), true
}

// networkTables are who uses the network, the sites, what's open, and how
// the server is reached.
func (m *Model) networkTables() []design.Table {
	var out []design.Table
	if t := m.usersTable(); len(t.Rows) > 0 || t.Empty != "" {
		out = append(out, t)
	}
	if t := m.sitesTable(); len(t.Rows) > 0 {
		out = append(out, t)
	}
	return append(out, m.wayIn())
}

// usersShown is how many of the containers that use the network are listed.
const usersShown = 6

// usersTable is the containers that use the network the most. Away from now
// it's the apps that did, which is what's recorded.
func (m *Model) usersTable() design.Table {
	t := design.Table{Title: "Who uses it", Note: m.asItIsNow("busiest first"), Cols: []string{"In", "Out"}}
	if !m.live() && measures[netMeasure].recorded(m.hist.apps) {
		return m.usersThen()
	}
	type user struct {
		name string
		n    netRate
	}
	var list []user
	var most float64
	for name, n := range m.dock.net {
		if n.ready {
			list = append(list, user{name, n})
			most = max(most, n.rxRate, n.txRate)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if a, b := list[i].n.rxRate+list[i].n.txRate, list[j].n.rxRate+list[j].n.txRate; a != b {
			return a > b
		}
		return list[i].name < list[j].name
	})
	part := scaled(netFloor, most)
	rate := func(v float64) *design.Amount {
		return &design.Amount{Kind: design.Network, Value: human.Rate(v), Part: part(v)}
	}
	for _, u := range list[:min(len(list), usersShown)] {
		row := design.Line{ID: "ctr:" + u.name, Name: u.name, Main: rate(u.n.rxRate), Also: rate(u.n.txRate)}
		if c, ok := m.container(u.name); ok && c.Project != "" && c.Project != u.name {
			row.Side = c.Project
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// usersThen are the apps that used the network the most at the moment shown,
// each in its busiest minute of it.
func (m *Model) usersThen() design.Table {
	t := design.Table{Title: "Who used it", Note: "busiest first", Cols: []string{"In", "Out"}, Empty: m.nothingThen()}
	ms := measures[netMeasure]
	sum, in, out := map[string]float64{}, map[string]float64{}, map[string]float64{}
	var most float64
	for _, s := range m.usedThen() {
		for app := range ms.of(s) {
			if v, _ := ms.pick(s, app); v >= sum[app] {
				sum[app], in[app], out[app] = v, s.Rx[app], s.Tx[app]
			}
			most = max(most, s.Rx[app], s.Tx[app])
		}
	}
	part := scaled(netFloor, most)
	rate := func(v float64) *design.Amount {
		return &design.Amount{Kind: design.Network, Value: human.Rate(v), Part: part(v)}
	}
	for _, app := range byMost(sum) {
		if id, ok := m.appID(app); ok && len(t.Rows) < usersShown {
			t.Rows = append(t.Rows, design.Line{ID: id, Name: app, Main: rate(in[app]), Also: rate(out[app])})
		}
	}
	return t
}

// sitesTable is every public address, the tunnel's and the ones added in
// Settings, with the app it leads to and how fast it answered.
func (m *Model) sitesTable() design.Table {
	t := design.Table{Title: "Sites", Cols: []string{"Answers in"}}
	// An answer is measured against what Settings calls slow.
	slow := m.env.Config.Sites.Slow()
	// Away from now it's what visits found then, if they're recorded.
	then := map[string]sites.Result(nil)
	if !m.live() && len(m.hist.sites) > 0 {
		then = m.sitesThen()
	}
	visit := func(url string) (sites.Result, bool) {
		if then == nil {
			return m.site(url)
		}
		r, ok := then[url]
		return r, ok
	}
	days := m.siteDays()
	answer := func(row *design.Line, r sites.Result) {
		row.Day = days.in(r.URL, max(days.most, siteFloor))
		row.Main, row.Wide = &design.Amount{Kind: design.Network, Value: answerTime(float64(r.Took) / float64(time.Millisecond)), Part: design.Clamp(float64(r.Took) / float64(time.Second))}, true
		if r.Took >= slow {
			row.Level, row.Tag = design.Warn, design.Note{Text: "slow", Level: design.Warn}
		}
	}
	down := 0
	fail := func(row *design.Line, level design.Level, word string) {
		if row.Level == design.Calm {
			down++
		}
		row.Level, row.Wide, row.Main = max(row.Level, level), true, &design.Amount{Kind: design.Network, Value: word, Off: true}
	}
	n, unknown := 0, 0
	unvisited := func(row *design.Line) {
		if then != nil {
			unknown++
			row.Wide, row.Main = true, &design.Amount{Kind: design.Network, Value: "not visited", Off: true}
		}
	}
	for _, tn := range m.facts.Tunnels {
		if !tn.Remote {
			t.Rows = append(t.Rows, design.Line{ID: "tunnel:" + tn.Name, Name: tn.Name, Text: "its hostnames are in a file opsie doesn't read"})
			continue
		}
		for _, r := range tn.Routes {
			n++
			row := design.Line{ID: routeID(r), Name: r.Host + r.Path, Text: "public"}
			c, found := m.facts.RouteContainer(r)
			if found {
				row.Side = appOf(c)
			} else {
				row.Side = m.serviceName(r.Service)
			}
			if site, ok := visit("https://" + r.Host + r.Path); ok {
				if site.Up() {
					answer(&row, site)
				} else {
					fail(&row, design.Bad, "no answer")
				}
			} else {
				unvisited(&row)
			}
			if then != nil {
				t.Rows = append(t.Rows, row)
				continue // the rest is how it is now
			}
			// A route counts once however many ways it's down.
			if o, ok := m.originError(tn, r.Host); ok && health.OriginDown(o, m.facts.Sites) {
				fail(&row, design.Warn, "can't reach its app")
			}
			if found && c.State != "running" {
				fail(&row, design.Bad, "app stopped")
			}
			t.Rows = append(t.Rows, row)
		}
	}
	for _, r := range m.extraSites() {
		n++
		row := design.Line{ID: "site:" + r.URL, Name: r.Host}
		if was, ok := visit(r.URL); !ok {
			unvisited(&row)
		} else if was.Up() {
			answer(&row, was)
		} else {
			fail(&row, design.Bad, "no answer")
		}
		t.Rows = append(t.Rows, row)
	}
	if then != nil {
		switch n -= unknown; {
		case n == 0:
			t.Note = "not recorded then"
		case down == 0 && n == 1:
			t.Note, t.Fine = "it answered", true
		case down == 0:
			t.Note, t.Fine = fmt.Sprintf("all %d answered", n), true
		default:
			t.Note, t.Level = fmt.Sprintf("%d of %d answered", n-down, n), design.Bad
		}
		return t
	}
	if !m.live() {
		t.Note = m.asItIsNow("")
		return t
	}
	switch {
	case n == 0:
	case len(m.facts.Sites) == 0:
		t.Note = human.Plural(n, "site", "sites")
	case down == 0 && n == 1:
		t.Note, t.Fine = "it answers", true
	case down == 0:
		t.Note, t.Fine = fmt.Sprintf("all %d answer", n), true
	default:
		t.Note, t.Level = fmt.Sprintf("%d of %d answer", n-down, n), design.Bad
	}
	return t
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

// wayIn is how the server is reached: the tunnel, its addresses, and how
// fast its connection is.
func (m *Model) wayIn() design.Table {
	t := design.Table{Title: "The way in"}
	for _, tn := range m.facts.Tunnels {
		st, word := tunnelLook(tn)
		row := design.Line{ID: "tunnel:" + tn.Name, Name: "Tunnel", Level: levelOf(st), Text: word, Fine: st == health.OK}
		if len(m.facts.Tunnels) > 1 {
			row.Name += " " + tn.Name
		}
		if tn.HaveReady && tn.Ready > 0 {
			row.Text += ", " + human.Plural(tn.Ready, "connection", "connections")
		}
		if tn.Running && !tn.Since.IsZero() {
			row.Side = "up " + human.Duration(m.now.Sub(tn.Since))
		}
		row.Sub = strings.Join(tn.Locations, ", ")
		t.Rows = append(t.Rows, row)
	}
	if public, _ := m.addresses(); len(public) > 0 {
		row := design.Line{ID: "addresses", Name: "Addresses", Text: strings.Split(public[0], "/")[0]}
		if len(public) > 1 {
			row.Side = fmt.Sprintf("and %d more", len(public)-1)
		}
		t.Rows = append(t.Rows, row)
	} else if m.net.loaded && len(m.net.ifaces) > 0 {
		t.Rows = append(t.Rows, design.Line{ID: "addresses", Name: "Addresses", Text: "none that's public"})
	}
	return design.Table{Title: t.Title, Rows: append(t.Rows, m.speedRow())}
}

// speedRow is the speed test: how it's going, or what the last one found.
func (m *Model) speedRow() design.Line {
	row := design.Line{ID: "speedtest", Name: "Speed test"}
	switch {
	case m.net.test != nil:
		row.Text, row.Tag = m.speedWord(), design.Note{Text: "running"}
	case m.net.err != "":
		row.Text, row.Sub = "the last one didn't finish", m.net.err
	case len(m.net.results) > 0:
		r := m.net.results[0]
		row.Text, row.Side = "↓ "+bitRate(r.Down)+"  ↑ "+bitRate(r.Up), human.Duration(m.now.Sub(r.At))+" ago"
	default:
		return adding("do:speedtest", "Speed test")
	}
	return row
}

// speedWord is what a speed test is doing.
func (m *Model) speedWord() string {
	phase, bps := m.net.test.Progress()
	switch phase {
	case "ping":
		return "timing the round trip…"
	case "download":
		return "downloading  " + bitRate(bps)
	case "upload":
		return "uploading  " + bitRate(bps)
	}
	return "starting…"
}

// addresses are the server's public addresses, and its interfaces that
// aren't there for containers.
func (m *Model) addresses() (public []string, own []metrics.Interface) {
	for _, f := range m.net.ifaces {
		if strings.HasPrefix(f.Name, "tailscale") {
			own = append(own, f)
			continue
		}
		if f.Virtual {
			continue
		}
		own = append(own, f)
		for _, a := range f.Addrs {
			ip := net.ParseIP(strings.Split(a, "/")[0])
			if ip != nil && ip.IsGlobalUnicast() && !config.PrivateAddr(ip) {
				public = append(public, a)
			}
		}
	}
	return public, own
}

func (m *Model) addressesDetail(b *detailBuilder) detail {
	public, own := m.addresses()
	for i, a := range public {
		b.kv(map[bool]string{true: "Public", false: ""}[i == 0], a)
	}
	for _, f := range own {
		state := "up"
		if !f.Up {
			state = "down"
		}
		b.kv(f.Name, state+b.t.dim.Render(" · since boot ↓ "+human.Bytes(f.RxBytes)+"  ↑ "+human.Bytes(f.TxBytes)))
		for _, a := range f.Addrs {
			if !slices.Contains(public, a) {
				b.kv("", a)
			}
		}
	}
	if n := len(m.net.ifaces) - len(own); n > 0 {
		b.text("And "+human.Plural(n, "more for containers", "more for containers")+".", b.t.dim)
	}
	return detail{title: "Addresses", headline: headline(b.t, health.Info, human.Plural(len(public), "public address", "public addresses"), ""), body: b.body}
}

func (m *Model) speedDetail(b *detailBuilder) detail {
	t := m.th
	plain := tea.NewStyle()
	b.text("Measures the connection to the nearest Cloudflare data center: latency, download and upload.", plain)
	b.text("Uses up to 750 MB of traffic.", t.subtle)
	head := state{status: health.Info, text: "not run yet"}
	if m.net.err != "" {
		b.text("The last one didn't finish: "+m.net.err, t.warnText)
	}
	b.heading("Earlier ones")
	for i, r := range m.net.results {
		if i == 0 {
			head = headline(t, health.Info, "↓ "+bitRate(r.Down)+"  ↑ "+bitRate(r.Up), ms(r.Ping))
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
	d := detail{title: "Speed test", headline: head, within: "the ones before"}
	switch {
	case m.net.test != nil:
		d.headline = state{status: health.Info, text: m.speedWord()}
	default:
		d.fixes = []health.Fix{{Label: "Speed test", Special: "speedtest:run"}}
	}
	if len(m.net.results) > 0 {
		b.text("The letters are the data center's nearest airport. This is the server's speed, not a visitor's.", t.dim)
	} else {
		b.body.more = nil
	}
	d.body = b.body
	return d
}
