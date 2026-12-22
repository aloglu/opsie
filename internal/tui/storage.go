package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
)

// The Storage page: how the system's disk filled up, what takes it, what
// can go, and the other disks.

// storagePoll measures what the tab shows: the folders of / and of the
// biggest two in it, and what's safe to remove. They're kept for a while,
// so coming back is free.
func (m *Model) storagePoll() tea.Cmd {
	cmds := []tea.Cmd{m.loadDu("/"), m.loadClean(), m.loadHistory(), m.pollDocker()}
	for _, c := range m.bigFolders() {
		cmds = append(cmds, m.loadDu(m.insidePath(c.Path)))
	}
	return tea.Batch(cmds...)
}

// insidePath is the folder to list for what's inside path: path itself,
// or the folder in it that holds nearly all of it, as /home/debian is of
// /home on a server with one account.
func (m *Model) insidePath(path string) string {
	for range 2 {
		e, ok := m.du[path]
		if !ok || e.waiting() || e.err != "" || len(e.u.Children) == 0 || e.u.Children[0].Size*10 < e.u.Size*9 {
			return path
		}
		path = e.u.Children[0].Path
	}
	return path
}

// bigFolders are the folders of / worth looking inside: the biggest two,
// when each is at least a tenth of it.
func (m *Model) bigFolders() []priv.DirSize {
	e, ok := m.du["/"]
	if !ok || e.waiting() || e.err != "" {
		return nil
	}
	var out []priv.DirSize
	for _, c := range e.u.Children {
		if len(out) == 2 || c.Size*10 < e.u.Size {
			break
		}
		out = append(out, c)
	}
	return out
}

func (m *Model) storageCharts() []design.Chart {
	var out []design.Chart
	if d := mainDisk(m.snap.Disks); d.Mount != "" {
		r := m.diskReading(d)
		r.name = "Used on " + d.Mount
		out = append(out, m.chart(r, m.span()))
	}
	if m.snap.IO.Ready && len(m.snap.IO.Devices) > 0 {
		for _, r := range m.readings() {
			if r.id == "io" {
				r.page, r.name = tabNow, "Activity"
				out = append(out, m.chart(r, m.graphSpan()))
			}
		}
	}
	return out
}

// mainDisk is the disk the system is on, or the first there is.
func mainDisk(disks []metrics.Disk) metrics.Disk {
	for _, d := range disks {
		if d.Mount == "/" {
			return d
		}
	}
	if len(disks) > 0 {
		return disks[0]
	}
	return metrics.Disk{}
}

// diskSoon is how few days a disk can have left before Overview says so.
const diskSoon = 14

// diskDays is how many days a disk lasts at the rate it filled up in the
// last week, when there's enough of a week to tell and it was filling up
// all along: one big download says nothing about the days to come.
func (m *Model) diskDays(mount string, free, total uint64) (days float64, ok bool) {
	g := m.diskGrowth(mount)
	if g.days < 3 {
		return 0, false
	}
	first, second := g.first/100*float64(total), g.second/100*float64(total)
	grew := first + second
	// Each half of the week has to bear it out.
	if grew < 1<<28 || min(first, second) < grew/4 {
		return 0, false
	}
	return float64(free) / (grew / g.days), true
}

// growth is how many days a disk was recorded for, and how much of it, in
// percent, was filled in the first half of them and in the second.
type growth struct {
	days, first, second float64
	// of is the first of the samples it was worked out from, and n how many.
	of *history.Sample
	n  int
}

// diskGrowth goes through the whole week, so it's kept until there's more
// of it.
func (m *Model) diskGrowth(mount string) growth {
	list := m.hist.samples
	if len(list) == 0 {
		return growth{}
	}
	if g, ok := m.hist.grew[mount]; ok && g.of == &list[0] && g.n == len(list) {
		return g
	}
	g := growth{of: &list[0], n: len(list)}
	has := func(s history.Sample) bool { _, ok := s.Disks[mount]; return ok }
	from, to := slices.IndexFunc(list, has), len(list)-1
	for to > from && !has(list[to]) {
		to--
	}
	if from >= 0 && to > from {
		first, last := &list[from], &list[to]
		half := first.At.Add(last.At.Sub(first.At) / 2)
		for i := from; i <= to; i++ {
			if s := &list[i]; !s.At.Before(half) && has(*s) {
				g.days = last.At.Sub(first.At).Hours() / 24
				g.first, g.second = s.Disks[mount]-first.Disks[mount], last.Disks[mount]-s.Disks[mount]
				break
			}
		}
	}
	if m.hist.grew == nil {
		m.hist.grew = map[string]growth{}
	}
	m.hist.grew[mount] = g
	return g
}

// daysLeft writes a number of days as it's read in a sentence.
func daysLeft(days float64) string {
	switch {
	case days > 730:
		return "years"
	case days > 60:
		return fmt.Sprintf("about %.0f months", days/30)
	case days >= 2:
		return fmt.Sprintf("about %.0f days", days)
	}
	return "about a day"
}

// fullWord says when a disk is full at this pace, if it's filling up, and
// whether that's near.
func (m *Model) fullWord(d metrics.Disk) (say string, near bool) {
	left, ok := m.diskDays(d.Mount, d.Free, d.Total)
	switch {
	case !ok:
		return "", false
	case left > 1 && left < 7:
		say = d.Mount + " is full on " + m.now.Add(time.Duration(left*24)*time.Hour).Format("Monday") + " at this pace"
	default:
		say = human.Capitalize(daysLeft(left)) + " until " + d.Mount + " is full at this pace"
	}
	return say, left <= diskSoon
}

// storageNote says when the main disk is full at this pace, if it's
// filling up, and how much is safe to free.
func (m *Model) storageNote() design.Note {
	var parts []string
	n := design.Note{}
	if d := mainDisk(m.snap.Disks); d.Mount != "" {
		if say, near := m.fullWord(d); say != "" {
			parts = append(parts, say)
			if near {
				n.Level = design.Warn
			}
		}
	}
	if size := m.safeToFree(); size > 0 {
		parts = append(parts, human.Bytes(size)+" is safe to free")
	}
	n.Text = strings.Join(parts, ", ")
	return n
}

// freeable is something that can go without losing anything of yours.
type freeable struct {
	id, name string
	size     uint64
	// worth is set when there's enough of it to bother.
	worth bool
	note  string
}

func (m *Model) freeables() []freeable {
	c := m.clean
	if c.err != "" || c.at.IsZero() {
		return nil
	}
	out := []freeable{
		{id: "clean", name: "System log", size: c.c.Journal, worth: c.c.Journal > 600<<20},
		{id: "clean:apt", name: "apt downloads", size: c.c.AptCache, worth: c.c.AptCache > 10<<20},
	}
	if n := len(c.c.Autoremove); n > 0 {
		out = append(out, freeable{id: "clean:unneeded", name: "Unneeded packages", size: c.c.AutoremoveSize, worth: true, note: human.Plural(n, "package", "packages")})
	}
	for _, u := range m.dock.df {
		if u.Type != "Images" {
			continue
		}
		if size := priv.ParseSize(strings.Fields(u.Reclaimable + " 0")[0]); size > 0 {
			out = append(out, freeable{id: "prune:unused", name: "Unused images", size: size, worth: size > 100<<20})
		}
	}
	return out
}

func (m *Model) safeToFree() uint64 {
	var total uint64
	for _, f := range m.freeables() {
		if f.worth {
			total += f.size
		}
	}
	return total
}

// storageTables are what takes the space, what can go, the other disks,
// and the drive itself.
func (m *Model) storageTables() []design.Table {
	if !m.haveSnap {
		return []design.Table{{Title: "Storage", Empty: "Measuring…"}}
	}
	main := mainDisk(m.snap.Disks)
	out := append([]design.Table{m.foldersTable(), m.freeTable()}, m.dockerTables()...)
	others := design.Table{Title: "Other disks", Cols: []string{"Used"}}
	for _, d := range m.snap.Disks {
		if d.Mount != main.Mount {
			others.Rows = append(others.Rows, m.diskRow(d, d.Mount))
		}
	}
	if len(others.Rows) > 0 {
		out = append(out, others)
	}
	drive := design.Table{Title: "Drive"}
	if main.Mount != "" {
		drive.Rows = append(drive.Rows, m.diskRow(main, "Space on "+main.Mount))
	}
	if io := m.snap.IO; io.Ready && len(io.Devices) > 0 {
		drive.Rows = append(drive.Rows, design.Line{ID: "history:io", Name: "Activity", Text: fmt.Sprintf("read %s, written %s", human.Rate(io.ReadRate), human.Rate(io.WriteRate)), Side: fmt.Sprintf("busy %.0f%%", io.Busy)})
	}
	return append(out, drive)
}

func (m *Model) diskRow(d metrics.Disk, name string) design.Line {
	th := m.env.Config.Thresholds
	row := design.Line{ID: "vol:" + d.Mount, Name: name, Main: diskAmount(d.Used, d.Percent/100), Wide: true, Side: human.Bytes(d.Free) + " free"}
	row.Main.Value = fmt.Sprintf("%s of %s", human.Bytes(d.Used), human.Bytes(d.Total))
	switch {
	case d.Percent >= th.DiskCrit:
		row.Level = design.Bad
	case d.Percent >= th.DiskWarn:
		row.Level = design.Warn
	}
	return row
}

// foldersTable is what fills the system's disk: its biggest folders, with
// what's in the biggest two under them.
func (m *Model) foldersTable() design.Table {
	t := design.Table{Title: "What takes it", Cols: []string{"Size"}}
	e, ok := m.du["/"]
	switch {
	case !ok || e.waiting():
		t.Empty = "Measuring every folder… this can take a minute."
		return t
	case e.err != "":
		if m.admin == nil || !m.admin.Alive() {
			return locked(t.Title, "folders can only be measured with admin access")[0]
		}
		t.Empty = e.err
		return t
	}
	t.Note = m.asItIsNow("measured " + human.Duration(m.now.Sub(e.at)) + " ago")
	t.Empty = "Nothing over a megabyte."
	big := map[string]bool{}
	for _, c := range m.bigFolders() {
		big[c.Path] = true
	}
	const most = 6
	for i, c := range e.u.Children {
		if i == most || c.Size < 1<<20 {
			break
		}
		t.Rows = append(t.Rows, design.Line{ID: "du:" + c.Path, Name: tildePath(c.Path), Main: diskAmount(c.Size, share(c.Size, e.u.Size)), Wide: true, Side: fmt.Sprintf("%.0f%%", share(c.Size, e.u.Size)*100)})
		inside := m.insidePath(c.Path)
		in, ok := m.du[inside]
		if !big[c.Path] || !ok || in.waiting() || in.err != "" {
			continue
		}
		for i, g := range in.u.Children {
			if i == 4 || g.Size*20 < c.Size {
				break
			}
			// Indented, and measured against the same whole, so the bars of
			// the table compare.
			t.Rows = append(t.Rows, design.Line{ID: "du:" + g.Path, Name: "  " + filepath.Base(g.Path), Main: diskAmount(g.Size, share(g.Size, e.u.Size)), Wide: true, Side: fmt.Sprintf("%.0f%%", share(g.Size, e.u.Size)*100)})
		}
	}
	return t
}

// freeTable is what's safe to remove, and how much each would free.
func (m *Model) freeTable() design.Table {
	t := design.Table{Title: "Safe to free", Cols: []string{"Size"}}
	if m.clean.err != "" {
		t.Empty = m.clean.err
		return t
	}
	list := m.freeables()
	if list == nil {
		t.Empty = "Looking for what can go…"
		return t
	}
	var sizes []float64
	for _, f := range list {
		sizes = append(sizes, float64(f.size))
	}
	part := scaled(1<<30, sizes...)
	for _, f := range list {
		row := design.Line{ID: f.id, Name: f.name, Main: diskAmount(f.size, part(float64(f.size))), Wide: true, Side: f.note}
		if f.worth {
			row.Tag = design.Note{Text: "safe to free"}
		}
		t.Rows = append(t.Rows, row)
	}
	t.Note = "nothing worth it"
	if total := m.safeToFree(); total > 0 {
		t.Note = "about " + human.Bytes(total)
	}
	t.Note = m.asItIsNow(t.Note)
	return t
}

// volumeDetail is one disk in full, with its history.
func (m *Model) volumeDetail(mount string, b *detailBuilder) detail {
	t := m.th
	th := m.env.Config.Thresholds
	for _, d := range m.snap.Disks {
		if d.Mount != mount {
			continue
		}
		st, word := health.OK, "ok"
		switch {
		case d.Percent >= th.DiskCrit:
			st, word = health.Crit, "nearly full"
		case d.Percent >= th.DiskWarn:
			st, word = health.Warn, "filling up"
		}
		if left, ok := m.diskDays(d.Mount, d.Free, d.Total); ok {
			b.text(human.Capitalize(daysLeft(left))+" until it's full at this pace.", t.levelText(diskSoon-left, 0.01, 0))
		}
		b.text(fmt.Sprintf("A warning from %.0f%%, a problem from %.0f%%.", th.DiskWarn, th.DiskCrit), t.subtle)
		b.share("Used", d.Percent, th.DiskWarn, th.DiskCrit, human.Bytes(d.Used)+" of "+human.Bytes(d.Total))
		b.kv("Free", human.Bytes(d.Free))
		if d.FSType != "" {
			b.kv("Filesystem", d.FSType)
		}
		if d.Device != "" {
			b.kv("Device", d.Device)
		}
		if d.InodePercent > 0 {
			b.share("File slots", d.InodePercent, th.DiskWarn, th.DiskCrit, fmt.Sprintf("%.0f%% used", d.InodePercent))
			b.text("File slots are inodes: a disk can run out of them before it runs out of space.", t.dim)
		}
		more := m.historyCharts("disk:"+mount, b)
		return detail{title: "Disk " + mount, headline: headline(t, st, word, fmt.Sprintf("%.0f%% used · %s free", d.Percent, human.Bytes(d.Free))), body: b.body,
			fixes: append([]health.Fix{
				{Label: "Explore", Special: "explore:" + mount},
				{Label: "Clean up", Special: "clean"},
			}, more...)}
	}
	b.text("This disk isn't mounted anymore.", t.subtle)
	return detail{title: "Disk " + filepath.Base(mount), body: b.body}
}

// share is part's share of whole, 0–1.
func share(part, whole uint64) float64 {
	if whole == 0 {
		return 0
	}
	return min(float64(part)/float64(whole), 1)
}
