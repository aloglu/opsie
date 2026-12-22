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
	// job is the test that's asked for, test what it measures, and stop ends
	// it. err is why the last one didn't finish, if it didn't.
	job  *job
	test *speedtest.Test
	stop context.CancelFunc
	err  string
	// ended is the popup that a test has ended in, which says so for as long
	// as it's open.
	ended *modal
}

type speedTickMsg struct{}

type netMsg struct {
	ifaces  []metrics.Interface
	results []speedtest.Result
}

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
	if m.speedJob() == nil {
		m.net.results = msg.results
	}
}

const (
	// speedKey is the detail view of the speed test, which shows it running.
	speedKey = "speedtest"
	// speedPart is how long a part of a test may take. They measure for 8
	// seconds.
	speedPart = 30 * time.Second
	// speedTick is how often its figures are drawn while it runs.
	speedTick = 200 * time.Millisecond
)

// runSpeedTest tests the connection. It's an action, so that it takes its turn
// and is in the bar, but it's watched on its own card and not in steps.
func (m *Model) runSpeedTest(f health.Fix) tea.Cmd {
	if j := m.speedJob(); j != nil {
		if m.modal != nil {
			m.showJob(j)
		}
		return nil
	}
	return tea.Batch(m.startJob(m.speedTestJob(f, &speedtest.Test{})), m.tickSpeed())
}

func (m *Model) speedTestJob(f health.Fix, test *speedtest.Test) *job {
	path := m.speedFile()
	run, stop := context.WithCancel(context.Background())
	part := func(name string, measure func(context.Context) error) *jobStep {
		return &jobStep{name: name, do: func(context.Context, *job) error {
			ctx, cancel := context.WithTimeout(run, speedPart)
			defer cancel()
			err := measure(ctx)
			if run.Err() != nil {
				return errStopped
			}
			return err
		}}
	}
	j := &job{fix: f, title: f.Name(), done: did(f.Name()), keys: []string{speedKey},
		steps: []*jobStep{part("Latency", test.Latency), part("Download", test.Download), part("Upload", test.Upload)}}
	j.along = test.Far
	m.net.job, m.net.test, m.net.stop, m.net.err, m.net.ended = j, test, stop, "", nil
	j.after = func(m *Model, j *job) tea.Cmd {
		stop()
		m.net.job, m.net.test, m.net.stop = nil, nil, nil
		j.mu.Lock()
		defer j.mu.Unlock()
		switch j.state {
		case runFailed:
			m.net.err = j.err
		case runDone:
			r, _ := test.Found()
			j.done = "Speed test ↓ " + bitRate(r.Down) + "  ↑ " + bitRate(r.Up) + "  " + ms(r.Ping)
			m.net.results, _ = speedtest.Save(path, r)
			if m.watched(j) {
				m.net.ended = m.modal
			}
		}
		return nil
	}
	return j
}

// stopSpeedTest ends the test that runs, or takes it out of the queue. Right
// after it was started it does nothing: enter on Run, pressed twice, mustn't
// do both.
func (m *Model) stopSpeedTest() tea.Cmd {
	j := m.speedJob()
	if j == nil || time.Since(j.queued) < calmAfter {
		return nil
	}
	m.net.stop()
	j.mu.Lock()
	waits := j.state == runQueued
	j.mu.Unlock()
	if waits {
		m.dropJob(j)
	}
	return nil
}

// tickSpeed draws the figures of a test again while it runs.
func (m *Model) tickSpeed() tea.Cmd {
	if m.speedJob() == nil {
		return nil
	}
	return tea.Tick(speedTick, func(time.Time) tea.Msg { return speedTickMsg{} })
}

// speedJob is the speed test that runs or waits its turn, or nil. It's that
// until what it found is taken in, so that the last result isn't back between.
func (m *Model) speedJob() *job { return m.net.job }

// bitRate writes a speed the way connections are sold: in bits.
func bitRate(bps float64) string {
	n, unit := bps/1e3, "kbps"
	for _, next := range []string{"Mbps", "Gbps"} {
		if n < 999.5 {
			break
		}
		n, unit = n/1e3, next
	}
	places := 2 // three digits, so that it fits as a big figure on a phone
	switch {
	case n >= 99.95 || unit == "kbps":
		places = 0
	case n >= 9.995 || unit == "Mbps":
		places = 1
	}
	return fmt.Sprintf("%.*f %s", places, n, unit)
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
	t := design.Table{Title: "Containers", Note: m.asItIsNow("busiest first"), Cols: []string{"In", "Out"}}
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
	t := design.Table{Title: "Apps", Note: "busiest first", Cols: []string{"In", "Out"}, Empty: m.nothingThen()}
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
	n, unknown, off := 0, 0, 0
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
			if then == nil && m.facts.RouteOff(r) {
				// You stopped it, so nothing's wrong.
				off++
				row.Wide, row.Main = true, &design.Amount{Kind: design.Network, Value: "app stopped", Off: true}
				t.Rows = append(t.Rows, row)
				continue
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
			if o, ok := m.originError(tn, r.Host); ok && health.OriginDown(o, tn, m.facts) {
				fail(&row, design.Warn, "can't reach its app")
			}
			if found && c.State != "running" {
				fail(&row, design.Bad, notRunning(c))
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
	switch n -= off; {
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
	if off > 0 {
		t.Note = strings.TrimPrefix(t.Note+fmt.Sprintf(" · %d stopped", off), " · ")
	}
	return t
}

// notRunning is what's wrong with a site's app that ended by itself.
func notRunning(c priv.Container) string {
	if c.Crashed() {
		return "app crashed"
	}
	return "app isn't running"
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
	t := design.Table{Title: "Connection"}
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
	row := design.Line{ID: speedKey, Name: "Speed test"}
	switch {
	case m.speedJob() != nil:
		row.Text = m.speedWord()
		if r, part := m.net.test.Found(); part == speedtest.Download && r.Down > 0 {
			row.Text += "  " + bitRate(r.Down)
		} else if part == speedtest.Upload && r.Up > 0 {
			row.Text += "  " + bitRate(r.Up)
		}
		row.Tag = design.Note{Text: "running"}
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

// speedWord is what the speed test that's asked for is doing.
func (m *Model) speedWord() string {
	j := m.speedJob()
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.state == runQueued {
		return "waits its turn"
	}
	_, part := m.net.test.Found()
	return [...]string{"measuring latency", "downloading", "uploading", "uploading"}[part]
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

// speedFix runs a speed test.
var speedFix = health.Fix{Label: "Run", Full: "Run speed test", Special: "speedtest:run"}

// speedReadings puts what a test found, or has found so far, in big figures
// that go up as it measures, in the order it does. What it hasn't come to yet
// has its place already.
func speedReadings(b *detailBuilder, r speedtest.Result) {
	speed := func(name string, bps float64) {
		c := design.Chart{Kind: design.Network, Name: name, Figure: "–"}
		if bps > 0 {
			c.Figure, c.Unit = figure(bitRate(bps))
		}
		b.chart(c)
	}
	latency := design.Chart{Kind: design.Network, Name: "Latency", Figure: "–"}
	if r.Ping > 0 {
		latency.Figure, latency.Unit = figure(ms(r.Ping))
	}
	b.chart(latency)
	speed("Download", r.Down)
	speed("Upload", r.Up)
	b.kv("Server", strings.TrimSpace("Cloudflare "+r.Server))
}

// speedDetail is the speed test: the one that runs, or the last one, and the
// ones before. It's the same card before, during and after a test.
func (m *Model) speedDetail(b *detailBuilder) detail {
	t := m.th
	d := detail{title: "Speed test", headline: state{status: health.Info, text: "not run yet"}, whole: true}
	before := m.net.results
	switch going := m.speedJob() != nil; {
	case going:
		r, _ := m.net.test.Found()
		speedReadings(b, r)
		d.headline.text = m.speedWord()
		d.stage, d.part = design.Going, m.net.test.Far()
		d.fixes = []health.Fix{{Label: "Stop", Special: "speedtest:stop"}}
	case m.net.err != "":
		b.text(human.Capitalize(m.net.err)+".", t.dangerText)
		d.headline = headline(t, health.Crit, "didn't finish", "")
		d.fixes = []health.Fix{speedFix}
	default:
		d.fixes = []health.Fix{speedFix}
		if len(before) > 0 {
			speedReadings(b, before[0])
			d.headline.text = human.Duration(m.now.Sub(before[0].At)) + " ago"
			before = before[1:]
			if m.modal != nil && m.modal == m.net.ended {
				d.stage, d.headline.text = design.Over, "finished"
			}
		}
	}
	if len(before) > 0 {
		b.heading("History")
	}
	for _, r := range before[:min(len(before), speedsBefore)] {
		when, line := "_2 Jan 15:04", "   ↓ %-9s   ↑ %-9s   %s"
		if m.phone() {
			when, line = "_2 Jan", "  ↓ %-9s  ↑ %-9s  %s" // a row each
		}
		b.row(t.subtle.Render(r.At.Local().Format(when)) + fmt.Sprintf(line, bitRate(r.Down), bitRate(r.Up), ms(r.Ping)))
	}
	d.body = b.body
	return d
}

// speedsBefore is how many tests before the one shown are listed.
const speedsBefore = 5
