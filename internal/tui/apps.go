package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// The apps on the Services page: a row for each Compose project, whatever
// number of containers it has, and for each container that isn't part of
// one.

// newIn are an app's services with a newer image out.
func (m *Model) newIn(project string) []string {
	var out []string
	for _, c := range m.facts.Containers {
		if c.Project != project {
			continue
		}
		if _, ok := m.newImage(c.Name); ok {
			name := c.Service
			if name == "" {
				name = c.Name
			}
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// newImages are the apps, and the containers on their own, with a newer
// image out.
func (m *Model) newImages() []string {
	var out []string
	seen := map[string]bool{}
	for _, c := range m.facts.Containers {
		if _, ok := m.newImage(c.Name); !ok {
			continue
		}
		name := c.Project
		if name == "" {
			name = c.Name
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// projectDir is the folder an app's compose file is in, or "".
func (m *Model) projectDir(name string) string {
	for _, c := range m.facts.Containers {
		if c.Project == name && c.ConfigFiles != "" && c.WorkingDir != "" {
			return c.WorkingDir
		}
	}
	return ""
}

// --- the list ---

// appUse is what an app's containers use between them.
type appUse struct {
	cpu  float64
	mem  uint64
	have bool
	// rx and tx are how fast it receives and sends, once Docker has said it
	// twice.
	rx, tx  float64
	haveNet bool
}

func (m *Model) useOf(list []priv.Container) appUse {
	var u appUse
	for _, c := range list {
		if st, ok := m.dock.stats[c.Name]; ok {
			u.cpu, u.mem, u.have = u.cpu+st.CPU, u.mem+st.MemUsed, true
		}
		if n, ok := m.dock.net[c.Name]; ok && n.ready {
			u.rx, u.tx, u.haveNet = u.rx+n.rxRate, u.tx+n.txRate, true
		}
	}
	return u
}

// barsShown is how many of the biggest have a bar of their own in a chart.
const barsShown = 6

// servicesCharts is what a server without apps has in the place of their
// tiles: the memory of its biggest system services.
func (m *Model) servicesCharts() []design.Chart {
	if len(m.appRows()) > 0 || !m.haveFacts && !m.facts.NoDocker {
		return nil
	}
	mems := map[string]float64{}
	for _, u := range m.svc.units {
		if u.Running() && u.HaveMemory {
			mems[u.Short()] = float64(u.Memory)
		}
	}
	if len(mems) == 0 {
		return nil
	}
	return []design.Chart{biggest(design.Memory, "Memory by service", mems, memFloor, func(v float64) string { return human.Bytes(uint64(v)) })}
}

// tiles are the items a page has side by side: on Services the apps, with
// what each uses now.
func (m *Model) tiles(tab tabID) []design.Tile {
	if tab != tabServices {
		return nil
	}
	return once(m, "tiles", m.listTiles)
}

func (m *Model) listTiles() []design.Tile {
	var out []design.Tile
	days := m.cpuDays("apps", m.hist.apps)
	for _, a := range m.appRows() {
		t := design.Tile{ID: a.row.ID, Name: a.row.Name, Level: a.row.Level, State: a.row.Side}
		if s := a.row.Tag.Text; s != "" {
			t.State = s
		}
		u := m.useOf(a.list)
		switch {
		case u.have:
			useTile(&t, u)
			t.Day, t.Hour = days.own(t.Name, 2*cpuFloor), hourOf(m.now)
		case countUp(a.list) == 0:
			t.Say = "not running"
		default:
			t.Say = "running"
		}
		t.Now = m.tileNow(t.ID, func(name string) bool {
			return slices.ContainsFunc(a.list, func(c priv.Container) bool { return c.Name == name })
		})
		out = append(out, t)
	}
	var cpus, mems []float64
	for _, a := range m.appRows() {
		u := m.useOf(a.list)
		cpus, mems = append(cpus, u.cpu), append(mems, float64(u.mem))
	}
	cpu, mem := scaled(cpuFloor, cpus...), scaled(memFloor, mems...)
	for i := range out {
		if out[i].Figure != "" {
			out[i].Part, out[i].Facts[0].Part = cpu(cpus[i]), mem(mems[i])
		}
	}
	// Every row has as many as the next, so there may have to be more.
	sums := m.sumTiles(len(out))
	return append(out, sums[:design.TileSpares(m.design(), m.width, out, len(sums))]...)
}

// useTile puts what something uses on its tile.
func useTile(t *design.Tile, u appUse) {
	t.Figure, t.Unit = figure(cpuPct(u.cpu))
	t.Of = "CPU"
	t.Facts = []design.Fact{{Name: "Memory", Value: human.Bytes(u.mem)}}
	if u.haveNet {
		t.Facts = append(t.Facts, design.Fact{Value: "↓ " + human.Rate(u.rx)}, design.Fact{Value: "↑ " + human.Rate(u.tx)})
	}
}

// The tiles that sum up others, which join the apps' where their number
// doesn't make equal rows.
const (
	allApps    = "sum:apps"
	restOfThem = "sum:system"
)

// sumTiles are what all apps use together, and what everything else on the
// server does.
func (m *Model) sumTiles(apps int) []design.Tile {
	all := design.Tile{ID: allApps, Name: "All apps", State: fmt.Sprint(apps), Say: "reading…", Sum: true}
	rest := design.Tile{ID: restOfThem, Name: "System", State: "the rest", Say: "reading…", Sum: true}
	u := m.useOf(m.facts.Containers)
	if u.have {
		useTile(&all, u)
	}
	if u.have && m.haveSnap {
		useTile(&rest, appUse{
			cpu: max(m.snap.CPU*float64(m.snap.Cores)-u.cpu, 0),
			mem: m.snap.Mem.Used - min(u.mem, m.snap.Mem.Used),
		})
	}
	return []design.Tile{all, rest}
}

// sumDetail is what such a tile opens to: what it sums up, the most first.
func (m *Model) sumDetail(key string, b *detailBuilder) detail {
	if key == restOfThem {
		b.text("Everything on the server that isn't in a container, such as its own services and what you run yourself. Memory is what's in use less what the apps hold.", m.th.subtle)
		return detail{title: "System", headline: state{text: "what isn't an app"}, body: b.body, tables: m.unitsTables()}
	}
	list := m.appRows()
	use := map[string]appUse{}
	var cpus, mems []float64
	for _, a := range list {
		u := m.useOf(a.list)
		use[a.row.ID] = u
		cpus, mems = append(cpus, u.cpu), append(mems, float64(u.mem))
	}
	sort.SliceStable(list, func(i, j int) bool { return use[list[i].row.ID].cpu > use[list[j].row.ID].cpu })
	cpu, mem := scaled(cpuFloor, cpus...), scaled(memFloor, mems...)
	t := design.Table{Title: "Apps", Note: "busiest first", Cols: []string{"CPU", "Memory"}}
	for _, a := range list {
		if u := use[a.row.ID]; u.have {
			a.row.Main = cpuAmount(u.cpu, cpu)
			a.row.Also = memAmount(u.mem, mem)
		}
		a.row.Sub = ""
		t.Rows = append(t.Rows, a.row)
	}
	return detail{title: "All apps", headline: state{text: human.Plural(len(list), "app", "apps")}, body: b.body, tables: []design.Table{t}}
}

// grid is where a page has tiles among its items: n of them from the item
// from on, and cols beside each other. That's 1 where a design has them as a
// list, which then is like any other.
type grid struct{ from, n, cols int }

func (m *Model) tileGrid() grid {
	if list := m.sectionsOn(m.tab); len(list) > 0 {
		return grid{len(m.needsOn(m.tab)), len(list), len(design.SectionRows(m.design(), m.width, drawn(list))[0])}
	}
	rows := design.TileRows(m.design(), m.width, m.tiles(m.tab))
	if len(rows) == 0 {
		return grid{}
	}
	return grid{0, len(m.tiles(m.tab)), len(rows[0])}
}

// alongTiles selects the next tile, or the one before. It stops at the
// first and the last.
func (m *Model) alongTiles(step int) {
	g := m.tileGrid()
	at := m.lists[m.tab].sel - g.from
	if to := at + step; at >= 0 && at < g.n && to >= 0 && to < g.n {
		m.move(step)
	}
}

// rowOfTiles is how many items ↑ or ↓ goes: among tiles it's to the one
// above or below, and everywhere else to the next.
func (m *Model) rowOfTiles(down bool) int {
	g := m.tileGrid()
	at := m.lists[m.tab].sel - g.from
	if g.n == 0 || at < 0 || at > g.n || at == g.n && down {
		return 1
	}
	switch {
	case down && at+g.cols < g.n:
		return g.cols
	case down && g.from+g.n < len(m.items(m.tab)):
		return g.n - at // past the last row it's the list under them
	case down:
		return 0
	case at < g.cols && g.from > 0:
		return at + 1 // over the first row it's the one above them all
	case at < g.cols:
		return 0
	}
	return g.cols
}

// biggest is a chart with a bar for each of the biggest in a list, and one
// for the rest of them together.
func biggest(k design.Kind, name string, list map[string]float64, least float64, show func(float64) string) design.Chart {
	c := design.Chart{Kind: k, Name: name}
	names := byMost(list)
	var values []float64
	if n := len(names); n > barsShown+1 {
		rest := 0.0
		for _, s := range names[barsShown:] {
			rest += list[s]
		}
		names = append(names[:barsShown:barsShown], fmt.Sprintf("%d more", n-barsShown))
		for _, s := range names[:barsShown] {
			values = append(values, list[s])
		}
		values = append(values, rest)
	} else {
		for _, s := range names {
			values = append(values, list[s])
		}
	}
	part := scaled(least, values...)
	for i, s := range names {
		c.Parts = append(c.Parts, design.Part{Name: s, Value: show(values[i]), Part: part(values[i])})
	}
	return c
}

// anApp is an app's row, and its containers.
type anApp struct {
	row  design.Line
	list []priv.Container
}

// appRows are the apps that are here. What's down comes first, then what
// has a new version, then the rest.
func (m *Model) appRows() []anApp {
	var out []anApp
	for _, p := range m.projects() {
		if p.name != "" {
			out = append(out, anApp{m.appRow("proj:"+p.name, p.name, p.containers), p.containers})
			continue
		}
		for _, c := range p.containers {
			list := []priv.Container{c}
			out = append(out, anApp{m.appRow("ctr:"+c.Name, c.Name, list), list})
		}
	}
	order := func(a anApp) int {
		switch {
		case a.row.Level != design.Calm:
			return 2 - int(a.row.Level)
		case a.row.Tag.Text != "":
			return 2
		}
		return 3
	}
	sort.SliceStable(out, func(i, j int) bool { return order(out[i]) < order(out[j]) })
	return out
}

// appsTables are what there is to say about apps besides their tiles: why
// there are none, and the folders of ones that weren't started.
func (m *Model) appsTables() []design.Table {
	t := design.Table{Title: "Apps"}
	switch {
	case m.facts.NoDocker:
		return nil
	case !m.haveFacts:
		t.Empty = "Looking for containers…"
		return []design.Table{t}
	case m.facts.DockerErr != "" && len(m.facts.Containers) == 0:
		return locked("Apps", "Docker can only be read with admin access")
	}
	var out []design.Table
	if len(m.facts.Containers) == 0 {
		// Nothing runs here: a new server, perhaps, with backups to bring
		// its apps back from.
		t.Note = "nothing runs here yet"
		t.Rows = append(t.Rows, adding("restoreall", "Restore apps"))
		out = append(out, t)
	}
	if idle := m.idleApps(); len(idle) > 0 {
		n := design.Table{Title: "Not started", Note: "in " + tildePath(m.appsDir())}
		for _, a := range idle {
			n.Rows = append(n.Rows, design.Line{ID: "app:" + a.dir, Name: a.name, Text: filepath.Base(a.compose)})
		}
		out = append(out, n)
	}
	return out
}

// appRow is one app: its name, and what's wrong with it or how long it's
// been up.
func (m *Model) appRow(id, name string, list []priv.Container) design.Line {
	row := design.Line{ID: id, Name: name}
	worst := health.OK
	var since time.Time
	isNew := false
	for _, c := range list {
		lvl, _ := m.containerLook(c)
		if lvl > worst && lvl >= health.Warn {
			worst = lvl
			row.Tag.Text = health.ContainerStatus(c, m.now)
			switch {
			case c.State == "running" && c.Health == "unhealthy":
				row.Tag.Text = "unhealthy"
			case c.Crashed():
				row.Tag.Text = "crashed"
			case c.State != "running":
				row.Tag.Text = "down"
			}
		}
		if c.State == "running" && c.Started.After(since) {
			since = c.Started
		}
		if _, ok := m.newImage(c.Name); ok {
			isNew = true
		}
	}
	row.Level = levelOf(worst)
	row.Tag.Level = row.Level
	switch {
	case row.Tag.Text != "":
	case isNew:
		row.Tag = design.Note{Text: "update"}
	case countUp(list) == 0:
		row.Side = "stopped"
	case countUp(list) < len(list):
		row.Side = fmt.Sprintf("%d of %d up", countUp(list), len(list))
	case !since.IsZero():
		row.Side = "up " + human.Duration(m.now.Sub(since))
	}
	if len(list) > 1 {
		row.Sub = fmt.Sprintf("%d of %s up", countUp(list), human.Plural(len(list), "container", "containers"))
	} else {
		row.Sub = list[0].Image
	}
	return row
}

func countUp(list []priv.Container) int {
	n := 0
	for _, c := range list {
		if c.State == "running" {
			n++
		}
	}
	return n
}

// dockerTables is the room Docker takes, by what it's for.
func (m *Model) dockerTables() []design.Table {
	if m.facts.NoDocker || len(m.facts.Containers) == 0 && m.facts.DockerErr != "" {
		return nil
	}
	t := design.Table{Title: "Docker", Cols: []string{"Size"}, Empty: "Measuring…"}
	var total uint64
	var sizes []float64
	for _, u := range m.dock.df {
		size := priv.ParseSize(u.Size)
		total += size
		sizes = append(sizes, float64(size))
	}
	part := scaled(1<<30, sizes...)
	for i, u := range m.dock.df {
		row := design.Line{ID: "prune:" + strings.ToLower(strings.ReplaceAll(dfName(u.Type), " ", "-")), Name: dfName(u.Type), Main: diskAmount(uint64(sizes[i]), part(sizes[i])), Wide: true}
		if r := reclaimable(u); r != "" {
			// Volumes are data, so what's not in use there isn't for
			// clearing.
			row.Side = r + " unused"
		}
		t.Rows = append(t.Rows, row)
	}
	if len(t.Rows) > 0 {
		t.Note = human.Bytes(total)
	}
	return []design.Table{t}
}

// dfName is Docker's name for a kind of thing as opsie writes it.
func dfName(kind string) string {
	switch kind {
	case "Local Volumes":
		return "Volumes"
	case "Build Cache":
		return "Build cache"
	}
	return kind
}

// startFix goes straight to an action of a detail view, asking first if
// it changes the server. name is what it's done to, for the question.
func (m *Model) startFix(key, name string, f health.Fix) tea.Cmd {
	m.modal = &modal{key: key, direct: true}
	return m.chooseFix(askFirst(f, name))
}

// askFirst is f made to ask before it goes ahead, when it changes the
// server and would otherwise just do it. name is what it's done to, for
// the question.
func askFirst(f health.Fix, name string) health.Fix {
	if f.Op == "" || f.Danger || f.Input != nil {
		return f
	}
	f.Danger = true
	if f.Confirm == "" {
		f.Confirm = f.Name()
		if f.Full == "" && name != "" && !strings.Contains(strings.ToLower(f.Label), strings.ToLower(name)) {
			f.Confirm = strings.TrimSuffix(f.Label, " all") + " " + name
		}
		f.Confirm += "?"
	}
	return f
}

// --- in the details ---

// containerLinks are an app's containers, each opening its own details.
func (m *Model) containerLinks(p project) []link {
	var out []link
	for _, c := range p.containers {
		lvl, _ := m.containerLook(c)
		say := health.ContainerStatus(c, m.now)
		if c.State == "running" && c.Health == "unhealthy" { // it stays that once it's stopped
			say = c.Health
		}
		if _, ok := m.newImage(c.Name); ok {
			say = "new image"
		}
		if st, ok := m.dock.stats[c.Name]; ok {
			say += fmt.Sprintf(" · %.1f%% · %s", st.CPU, human.Bytes(st.MemUsed))
		}
		if lvl < health.Warn {
			lvl = health.OK
		}
		out = append(out, link{key: "ctr:" + c.Name, name: c.Name, say: say, status: lvl})
	}
	return out
}

// lastBackup says when an app was backed up last.
func (m *Model) lastBackup(name string, b *detailBuilder) {
	list := m.projectBackups(name)
	if len(list) == 0 {
		return
	}
	say := m.backupWhen(list[0].Created) + " · " + human.Bytes(list[0].Size)
	if len(list) > 1 {
		say += fmt.Sprintf(" · %d kept", len(list))
	}
	b.opens("Backed up", say, "backup:"+name)
}
