package tui

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
)

// procsFew is how many processes a list has until it's asked for all.
const procsFew = 20

type procState struct {
	sampler *metrics.ProcSampler
	list    []metrics.Proc
	at      time.Time
	loaded  bool
	all     bool
	busy    bool
	gen     int
	// rank is what they're in order by: see steady.
	rank map[int]float64
}

type (
	procsMsg    []metrics.Proc
	procsDueMsg int
)

func (m *Model) pollProcs() tea.Cmd {
	p := &m.procs
	if p.busy {
		return nil
	}
	if p.sampler == nil {
		p.sampler = metrics.NewProcSampler()
		p.sampler.NoKernel = true
	}
	if p.loaded && time.Since(p.at) < m.refreshEvery()/2 {
		return m.procsLater() // too soon to tell what each uses
	}
	p.busy = true
	sampler := p.sampler
	again := time.Since(p.at) > 3*max(warmEvery, m.refreshEvery())
	return func() tea.Msg {
		if again {
			// CPU use is what was used between two readings. At the start, or
			// after the server slept, take the first of two now.
			sampler.Sample()
			time.Sleep(firstGap)
		}
		return procsMsg(sampler.Sample())
	}
}

func (m *Model) procsUpdated(msg procsMsg) tea.Cmd {
	p := &m.procs
	p.busy, p.loaded, p.list, p.at = false, true, []metrics.Proc(msg), time.Now()
	cpu := make(map[int]float64, len(p.list))
	for _, x := range p.list {
		cpu[x.PID] = x.CPU
	}
	p.rank = steady(p.rank, cpu)
	m.syncLists()
	return m.procsLater()
}

// procsLater reads them again in a while.
func (m *Model) procsLater() tea.Cmd {
	p := &m.procs
	p.gen++
	gen := p.gen
	return tea.Tick(m.nextReading(m.wantsProcs()), func(time.Time) tea.Msg { return procsDueMsg(gen) })
}

// steady is what things are put in order by: what they use, except that one
// whose use hardly changed stays where it was. With a reading a second, rows
// would otherwise trade places all the time for next to nothing.
func steady[K comparable](was, is map[K]float64) map[K]float64 {
	out := make(map[K]float64, len(is))
	for k, v := range is {
		if w, ok := was[k]; ok && math.Abs(v-w) <= max(.5, w/4) && (v > 0) == (w > 0) {
			v = w
		}
		out[k] = v
	}
	return out
}

// wantsProcs reports whether what's on the screen shows processes.
func (m *Model) wantsProcs() bool { return m.tab == tabCPU || m.tab == tabMemory }

// shownProcs is the list in display order: user processes only, the ones
// that use the most first. The rest are the ones it leaves out.
func (m *Model) shownProcs(byMem bool) (shown, rest []metrics.Proc) {
	for _, p := range m.procs.list {
		if !p.Kernel {
			shown = append(shown, p)
		}
	}
	use := func(p metrics.Proc) float64 {
		if v, ok := m.procs.rank[p.PID]; ok {
			return v
		}
		return p.CPU
	}
	sort.SliceStable(shown, func(i, j int) bool {
		a, b := shown[i], shown[j]
		if byMem && a.RSS != b.RSS {
			return a.RSS > b.RSS
		}
		// CPU rounded to a tenth, so the order doesn't flicker over noise.
		ca, cb := int(use(a)*10), int(use(b)*10)
		if ca != cb {
			return ca > cb
		}
		if a.RSS != b.RSS {
			return a.RSS > b.RSS
		}
		return a.PID < b.PID
	})
	if !m.procs.all && len(shown) > procsFew {
		return shown[:procsFew], shown[procsFew:]
	}
	return shown, nil
}

func (m *Model) proc(pid int) (metrics.Proc, bool) {
	for _, p := range m.procs.list {
		if p.PID == pid {
			return p, true
		}
	}
	return metrics.Proc{}, false
}

// mine reports whether a process is opsie or one of its ancestors, which
// can't be stopped from here without cutting off this session.
func (m *Model) mine(pid int) bool {
	parent := map[int]int{}
	for _, p := range m.procs.list {
		parent[p.PID] = p.PPID
	}
	for p := os.Getpid(); p > 1; p = parent[p] {
		if p == pid {
			return true
		}
		if _, ok := parent[p]; !ok {
			break
		}
	}
	return false
}

// where names the service or container a process belongs to.
func (m *Model) where(p metrics.Proc) string {
	switch {
	case p.Unit != "":
		return strings.TrimSuffix(p.Unit, ".service")
	case p.Container != "":
		if name := m.containerFor(p); name != "" {
			return name
		}
		return "container"
	}
	return ""
}

func (m *Model) containerFor(p metrics.Proc) string {
	if p.Container == "" {
		return ""
	}
	for _, c := range m.facts.Containers {
		if c.ID != "" && (strings.HasPrefix(c.ID, p.Container) || strings.HasPrefix(p.Container, c.ID)) {
			return c.Name
		}
	}
	return ""
}

// --- pages ---

func (m *Model) cpuCharts() []design.Chart {
	r := m.cpuReading()
	r.page = tabNow
	r.note = fmt.Sprintf("load %.1f of %d", m.snap.Load[0], max(m.snap.Cores, 1))
	if !m.live() {
		r.note = m.averages(r, m.span())
	}
	out := []design.Chart{m.chart(r, m.graphSpan())}
	if len(m.snap.PerCore) > 0 {
		out = append(out, m.coresChart())
	}
	return out
}

// coresShown is how many of the cores have a bar.
const coresShown = 8

// coresChart is how busy each core is, or on a server with many, the
// busiest of them.
func (m *Model) coresChart() design.Chart {
	c := design.Chart{Kind: design.CPU, Name: "Cores"}
	if !m.live() {
		c.Name = "Cores, as they are now"
	}
	type core struct {
		n int
		v float64
	}
	var list []core
	for i, v := range m.snap.PerCore {
		list = append(list, core{i + 1, v})
	}
	bar := func(name string, v float64) design.Part {
		p := design.Part{Name: name, Value: fmt.Sprintf("%.0f%%", v), Part: design.Clamp(v / 100)}
		if v >= 95 {
			p.Level = design.Warn
		}
		return p
	}
	if len(list) <= coresShown {
		for _, x := range list {
			c.Parts = append(c.Parts, bar(strconv.Itoa(x.n), x.v))
		}
		return c
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].v > list[j].v })
	for _, x := range list[:coresShown] {
		c.Parts = append(c.Parts, bar(strconv.Itoa(x.n), x.v))
	}
	rest := list[coresShown:]
	c.Parts = append(c.Parts, bar(fmt.Sprintf("%d more, at most", len(rest)), rest[0].v))
	return c
}

func (m *Model) cpuTables() []design.Table { return []design.Table{m.procsTable(false)} }

func (m *Model) memoryCharts() []design.Chart {
	r := m.memReading()
	r.page = tabNow
	out := []design.Chart{m.chart(r, m.graphSpan())}
	p, total := m.snap.MemParts, float64(m.snap.MemParts.Total)
	if total == 0 {
		return out
	}
	c := design.Chart{Kind: design.Memory, Name: "Where it is"}
	if !m.live() {
		c.Name = "Where it is now"
	}
	add := func(name string, size uint64) {
		c.Parts = append(c.Parts, design.Part{Name: name, Value: human.Bytes(size), Part: float64(size) / total})
	}
	add("processes", p.Programs)
	if p.Files > 0 {
		add("files in memory", p.Files)
	}
	add("kernel", p.Kernel+p.Other)
	add("cache", p.Cache)
	add("free", p.Free)
	if sw := m.snap.Swap; sw.Total > 0 {
		part := design.Part{Name: "swap", Value: human.Bytes(sw.Used), Part: sw.Percent / 100}
		if sw.Percent >= m.env.Config.Thresholds.SwapWarn {
			part.Level = design.Warn
		}
		c.Parts = append(c.Parts, part)
	}
	return append(out, c)
}

// memoryTables are the processes, what was killed for running out, and the
// folders that are kept in memory: they count, and no process holds them.
func (m *Model) memoryTables() []design.Table {
	out := []design.Table{m.procsTable(true)}
	if t := m.killsTable(); len(t.Rows) > 0 {
		out = append(out, t)
	}
	var biggest uint64
	for _, f := range m.snap.MemParts.InMemory {
		biggest = max(biggest, f.Used)
	}
	t := design.Table{Title: "Folders kept in memory", Note: m.asItIsNow("until they're emptied, or a restart"), Cols: []string{"Memory"}}
	for _, f := range m.snap.MemParts.InMemory {
		if f.Used >= 1<<20 {
			t.Rows = append(t.Rows, design.Line{ID: "du:" + f.Mount, Name: f.Mount, Wide: true, Main: memAmount(f.Used, scaled(memFloor, float64(biggest)))})
		}
	}
	if len(t.Rows) > 0 {
		out = append(out, t)
	}
	return out
}

// procsTable is the processes that use the most CPU, or memory.
func (m *Model) procsTable(byMem bool) design.Table {
	t := design.Table{Title: "Processes", Note: m.asItIsNow("busiest first"), Cols: []string{"CPU", "Memory", "Part of"}, Empty: "Measuring…"}
	if byMem {
		t.Note, t.Cols = m.asItIsNow("biggest first"), []string{"Memory", "CPU", "Part of"}
	}
	if !m.procs.loaded {
		return t
	}
	shown, rest := m.shownProcs(byMem)
	var cpus, mems []float64
	for _, p := range shown {
		cpus, mems = append(cpus, p.CPU), append(mems, float64(p.RSS))
	}
	cpu, mem := scaled(cpuFloor, cpus...), scaled(memFloor, mems...)
	for _, p := range shown {
		row := design.Line{ID: "pid:" + strconv.Itoa(p.PID), Name: p.Name, Main: cpuAmount(p.CPU, cpu), Also: memAmount(p.RSS, mem), Side: m.where(p), Sub: p.Cmd}
		if byMem {
			row.Main, row.Also = row.Also, row.Main
		}
		t.Rows = append(t.Rows, row)
	}
	switch {
	case m.procs.all && len(shown) > procsFew:
		t.Rows = append(t.Rows, design.Line{ID: "procs:all", Name: "Show fewer"})
	case len(rest) > 0:
		// What isn't shown still counts, so the list adds up.
		var size uint64
		for _, p := range rest {
			size += p.RSS
		}
		t.Rows = append(t.Rows, design.Line{ID: "procs:all", Name: fmt.Sprintf("%d more", len(rest)), Text: human.Bytes(size) + " between them"})
	}
	return t
}

// --- details ---

func (m *Model) procDetail(arg string, b *detailBuilder) detail {
	t := m.th
	pid, _ := strconv.Atoi(arg)
	p, ok := m.proc(pid)
	if !ok {
		b.text("This process has exited.", t.subtle)
		return detail{title: "Process " + arg, headline: headline(t, health.OK, "exited", ""), body: b.body}
	}
	b.kv("CPU", fmt.Sprintf("%.1f%% of a core", p.CPU))
	b.kv("Memory", human.Bytes(p.RSS))
	b.kv("User", p.User)
	b.kv("Started", p.Started.Local().Format("Mon 2 Jan 15:04")+" · "+human.Duration(m.now.Sub(p.Started))+" ago")
	b.kv("PID", strconv.Itoa(p.PID)+t.dim.Render(" · parent "+strconv.Itoa(p.PPID)))
	b.kv("State", stateWord(p.State))
	b.kv("Threads", strconv.Itoa(p.Threads))
	b.kv("Priority", niceWord(p.Nice))
	if w := m.where(p); w != "" {
		switch c := m.containerFor(p); {
		case p.Unit != "":
			b.opens("Service", w, "unit:"+p.Unit)
		case c != "":
			b.opens("Container", w, "ctr:"+c)
		default:
			b.kv("Container", w)
		}
	}
	if p.Cmd != "" {
		b.text(p.Cmd, t.subtle)
	}

	var fixes []health.Fix
	args := func(extra ...string) map[string]string {
		a := map[string]string{"pid": strconv.Itoa(p.PID), "start": strconv.FormatUint(p.Start, 10)}
		for i := 0; i+1 < len(extra); i += 2 {
			a[extra[i]] = extra[i+1]
		}
		return a
	}
	switch {
	case p.PID <= 1 || p.Kernel:
		b.text("This is part of the system itself.", t.subtle)
	case m.mine(p.PID):
		b.text("This is part of your own session, so stopping it would end opsie and disconnect you.", t.subtle)
	default:
		note := ""
		if p.Unit != "" {
			note = " It belongs to " + p.Unit + ", which may start it again; stopping the service is usually what you want."
		}
		if c := m.containerFor(p); c != "" {
			note = " It runs in the container " + c + "; stopping the container is usually what you want."
		}
		fixes = append(fixes,
			health.Fix{Label: "Stop", Full: "Stop " + p.Name, Say: "asks it to finish and exit", Op: "proc.signal", Args: args("signal", "TERM"), Danger: true,
				Confirm: "Ask " + p.Name + " (" + strconv.Itoa(p.PID) + ") to stop? Most programs save what they're doing and exit." + note,
				Done:    "Asked " + p.Name + " to stop"},
			health.Fix{Label: "Force stop", Full: "Force stop " + p.Name, Op: "proc.signal", Args: args("signal", "KILL"), Danger: true,
				Confirm: "End " + p.Name + " (" + strconv.Itoa(p.PID) + ") immediately? It gets no chance to save anything." + note,
				Done:    "Ended " + p.Name})
		if p.Nice < 10 {
			fixes = append(fixes, health.Fix{Label: "Lower priority", Full: "Lower the priority of " + p.Name, Op: "proc.renice", Args: args("nice", "10"),
				Done: p.Name + " now yields to everything else"})
		}
		if p.Nice != 0 {
			fixes = append(fixes, health.Fix{Label: "Normal priority", Full: "Give " + p.Name + " its normal priority", Say: "its turn, like the others", Op: "proc.renice", Args: args("nice", "0"), Done: p.Name + " is back to normal priority"})
		}
	}
	return detail{title: p.Name, headline: headline(t, health.Info, stateWord(p.State), fmt.Sprintf("%.1f%% CPU · %s", p.CPU, human.Bytes(p.RSS))), body: b.body, fixes: fixes}
}

func stateWord(s string) string {
	switch s {
	case "R":
		return "running"
	case "S":
		return "sleeping"
	case "D":
		return "waiting on disk"
	case "Z":
		return "zombie"
	case "T", "t":
		return "stopped"
	case "I":
		return "idle"
	}
	return s
}

func niceWord(n int) string {
	switch {
	case n == 0:
		return "normal"
	case n > 0:
		return fmt.Sprintf("low (nice %d)", n)
	}
	return fmt.Sprintf("high (nice %d)", n)
}

// memDetail is where the memory goes: processes hold only part of it, and
// files kept in memory count too, though no process holds them.
func (m *Model) memDetail(b *detailBuilder) {
	p := m.snap.MemParts
	if p.Total == 0 {
		return
	}
	if len(p.InMemory) > 0 {
		b.text("Files kept in memory stay until they're deleted or the server restarts. The cache is given back when something needs it.", m.th.subtle)
	}
	b.kv("Processes", human.Bytes(p.Programs))
	b.kv("Files in memory", human.Bytes(p.Files))
	for _, f := range p.InMemory {
		b.kv("", f.Mount+" "+human.Bytes(f.Used))
	}
	b.kv("Kernel", human.Bytes(p.Kernel))
	if p.Other > 0 {
		b.kv("Other", human.Bytes(p.Other))
	}
	b.kv("Cache", human.Bytes(p.Cache))
	b.kv("Free", human.Bytes(p.Free))
}
