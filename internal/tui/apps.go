package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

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
}

func (m *Model) useOf(list []priv.Container) appUse {
	var u appUse
	for _, c := range list {
		if st, ok := m.dock.stats[c.Name]; ok {
			u.cpu, u.mem, u.have = u.cpu+st.CPU, u.mem+st.MemUsed, true
		}
	}
	return u
}

// appsTables are the apps that are here, and the folders of ones that
// weren't started.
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
	type app struct {
		id, name string
		list     []priv.Container
	}
	var apps []app
	for _, p := range m.projects() {
		if p.name != "" {
			apps = append(apps, app{"proj:" + p.name, p.name, p.containers})
			continue
		}
		for _, c := range p.containers {
			apps = append(apps, app{"ctr:" + c.Name, c.Name, []priv.Container{c}})
		}
	}
	var cpus, mems []float64
	for _, a := range apps {
		u := m.useOf(a.list)
		cpus, mems = append(cpus, u.cpu), append(mems, float64(u.mem))
	}
	cpu, mem := scaled(cpuFloor, cpus...), scaled(memFloor, mems...)
	// What's down comes first, then what has a new version, then the rest.
	order := map[string]int{}
	down := 0
	for _, a := range apps {
		row := m.appRow(a.id, a.name, a.list)
		u := m.useOf(a.list)
		switch {
		case u.have:
			row.Main, row.Also = cpuAmount(u.cpu, cpu), memAmount(u.mem, mem)
		case countUp(a.list) == 0:
			row.Main, row.Wide = &design.Amount{Kind: design.CPU, Value: "not running", Off: true}, true
		default:
			row.Text = "running"
		}
		switch {
		case row.Level != design.Calm:
			order[row.ID] = 2 - int(row.Level)
			down++
		case row.Tag.Text != "":
			order[row.ID] = 2
		default:
			order[row.ID] = 3
		}
		t.Rows = append(t.Rows, row)
	}
	sort.SliceStable(t.Rows, func(i, j int) bool { return order[t.Rows[i].ID] < order[t.Rows[j].ID] })
	t.Cols = []string{"CPU", "Memory"}
	t.Note = fmt.Sprint(len(apps))
	if down > 0 {
		t.Note += fmt.Sprintf(", %d in trouble", down)
	}
	t.Note = m.asItIsNow(t.Note)
	if len(m.facts.Containers) == 0 {
		// Nothing runs here: a new server, perhaps, with backups to bring
		// its apps back from.
		t.Note, t.Cols = "nothing runs here yet", nil
		t.Rows = append(t.Rows, adding("restoreall", "Restore apps from backups"))
	}
	out := []design.Table{t}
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
			case c.Health == "unhealthy":
				row.Tag.Text = "unhealthy"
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
		row.Tag = design.Note{Text: "new version"}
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
		f.Confirm = f.Label
		if name != "" && !strings.Contains(strings.ToLower(f.Label), strings.ToLower(name)) {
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
		if c.Health == "unhealthy" {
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
