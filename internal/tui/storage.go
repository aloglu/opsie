package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
)

// The Storage tab: what fills the system's disk, what can go, the other
// disks, and how the system's disk has filled over eight days.

// storagePoll measures what the tab shows: the folders of / and of the
// biggest two in it, and what's safe to remove. They're kept for a while,
// so coming back is free.
func (m *Model) storagePoll() tea.Cmd {
	cmds := []tea.Cmd{m.loadDu("/"), m.loadClean(), m.loadHistory()}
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
		if !ok || e.loading || e.err != "" || len(e.u.Children) == 0 || e.u.Children[0].Size*10 < e.u.Size*9 {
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
	if !ok || e.loading || e.err != "" {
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

func (m *Model) storageSections(inner int) []section {
	t := m.th
	if !m.haveSnap {
		return []section{{title: "Storage", intro: []string{t.dim.Render("Measuring…")}}}
	}
	if len(m.snap.Disks) == 0 {
		return []section{{title: "Storage", intro: []string{t.dim.Render("No disks found")}}}
	}
	main := mainDisk(m.snap.Disks)
	out := []section{m.diskSection(main, inner), m.foldersSection(inner), m.cleanSection(inner)}
	if s, ok := m.otherDisks(main, inner); ok {
		out = append(out, s)
	}
	if !m.facts.NoDocker && len(m.dock.df) > 0 {
		out = append(out, m.dockerDiskSection(inner))
	}
	if s, ok := m.eightDays(main, inner); ok {
		out = append(out, s)
	}
	if m.snap.IO.Ready && len(m.snap.IO.Devices) > 0 {
		out = append(out, m.activitySection(inner))
	}
	return out
}

func (m *Model) diskLevel(pct float64) colorT {
	th := m.env.Config.Thresholds
	return m.th.levelColor(pct, th.DiskWarn, th.DiskCrit)
}

// diskSection is the system's disk: one bar of what fills it, the
// biggest folders first, then everything else and what's free.
func (m *Model) diskSection(d metrics.Disk, inner int) section {
	t := m.th
	c := m.diskLevel(d.Percent)
	s := section{title: d.Mount, badge: lipgloss.NewStyle().Foreground(c).Bold(true).Render(fmt.Sprintf("%.0f%%", d.Percent))}
	var lines []string
	if bar, legend, ok := m.fillBar(d, inner); ok {
		lines = append(lines, bar)
		lines = append(lines, legend...)
	} else {
		lines = append(lines, m.diskGauge(d.Percent, inner))
	}
	used := t.bold.Render(human.Bytes(d.Used)) + t.subtle.Render(" used of "+human.Bytes(d.Total))
	free := t.bold.Render(human.Bytes(d.Free)) + t.subtle.Render(" free")
	if pace := m.diskPace(d.Mount, d.Free, d.Total); pace != "" {
		free += t.subtle.Render(", " + pace)
	}
	lines = append(lines, m.itemRow(used, free, inner)...)
	var about []string
	if d.FSType != "" {
		about = append(about, d.FSType)
	}
	if d.Device != "" {
		about = append(about, d.Device)
	}
	if d.InodePercent >= 1 {
		about = append(about, fmt.Sprintf("%.0f%% of its file slots", d.InodePercent))
	}
	if len(about) > 0 {
		lines = append(lines, t.dim.Render(fit(strings.Join(about, " · "), inner)))
	}
	s.entries = []entry{{id: "vol:" + d.Mount, lines: lines, block: true}}
	return s
}

// fillBar is the system's disk as one bar: its biggest folders, each a
// part of the whole, then the rest of what's used, then what's free. It
// needs the folders measured.
func (m *Model) fillBar(d metrics.Disk, inner int) (bar string, legend []string, ok bool) {
	t := m.th
	if d.Mount != "/" || d.Total == 0 || inner < 20 {
		return "", nil, false
	}
	big := m.bigFolders()
	if len(big) == 0 {
		return "", nil, false
	}
	var parts []barPart
	var named uint64
	for i, f := range big {
		parts = append(parts, barPart{name: tildePath(f.Path), size: f.Size, c: t.part(i)})
		named += f.Size
	}
	if d.Used > named {
		parts = append(parts, barPart{name: "other", size: d.Used - named, c: t.muted, other: true})
	}
	parts = append(parts, barPart{name: "free", size: d.Free, free: true})
	bar, legend = t.stackBar(parts, inner)
	return bar, legend, true
}

// otherDisks are the disks besides the system's, a line each.
func (m *Model) otherDisks(main metrics.Disk, inner int) (section, bool) {
	t := m.th
	s := section{title: "Other disks"}
	for _, d := range m.snap.Disks {
		if d.Mount == main.Mount {
			continue
		}
		c := m.diskLevel(d.Percent)
		right := t.bold.Render(human.Bytes(d.Free)) + t.subtle.Render(" free of "+human.Bytes(d.Total)) + "  " + lipgloss.NewStyle().Foreground(c).Render(fmt.Sprintf("%3.0f%%", d.Percent))
		s.entries = append(s.entries, entry{id: "vol:" + d.Mount, lines: m.itemRow(d.Mount, right, inner)})
	}
	return s, len(s.entries) > 0
}

// eightDays is how full the system's disk has been over the history the
// background checks keep, a column for each stretch of time, with the
// days under it.
func (m *Model) eightDays(d metrics.Disk, inner int) (section, bool) {
	t := m.th
	pick := func(s history.Sample) (float64, bool) {
		v, ok := s.Disks[d.Mount]
		return v, ok
	}
	from := m.now.Add(-history.Keep)
	low, _, high, n := history.Stats(m.hist.samples, from, pick)
	if n < 2 || inner < 24 {
		return section{}, false
	}
	var first, last float64
	for _, s := range m.hist.samples {
		if v, ok := pick(s); ok && !s.At.Before(from) {
			if first == 0 {
				first = v
			}
			last = v
		}
	}
	grew := (last - first) / 100 * float64(d.Total)
	badge := "steady"
	switch {
	case grew >= 1<<28:
		badge = "up " + human.Bytes(uint64(grew))
	case grew <= -(1 << 28):
		badge = "down " + human.Bytes(uint64(-grew))
	}
	s := section{title: "Used on " + d.Mount + ", eight days", badge: t.subtle.Render(badge)}
	style := m.chartStyle("disk")
	buckets := history.Buckets(m.hist.samples, from, m.now, inner*perColumn(style), pick)
	base, top := zoom(low, high)
	values := make([]float64, len(buckets))
	for i, b := range buckets {
		if b.N > 0 {
			values[i] = max(b.Avg-base, 0.01)
		}
	}
	th := m.env.Config.Thresholds
	lines := t.plot(style, values, inner, 4, top-base, func(v float64) colorT {
		return t.rangeColor(v+base, th.DiskWarn, th.DiskCrit)
	})
	lines = append(lines, t.dim.Render(dayAxis(from, m.now, inner)))
	if base > 0 || top < 100 {
		lines = append(lines, t.dim.Render(fit(fmt.Sprintf("%.0f–%.0f%% of %s", base, top, human.Bytes(d.Total)), inner)))
	}
	s.entries = []entry{{id: "chart:disk:" + d.Mount, lines: lines, block: true}}
	return s, true
}

// dayAxis names each day under where it starts, for a chart w wide from
// from to to, leaving out names that would run into the one before.
func dayAxis(from, to time.Time, w int) string {
	span := to.Sub(from)
	if span <= 0 || w <= 0 {
		return ""
	}
	line := []rune(strings.Repeat(" ", w))
	end := -1
	day := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	for ; day.Before(to); day = day.AddDate(0, 0, 1) {
		at := day
		if at.Before(from) {
			at = from
		}
		x := int(float64(at.Sub(from)) / float64(span) * float64(w))
		name := day.Format("Mon")
		if x <= end+1 || x+len(name) > w {
			continue
		}
		copy(line[x:], []rune(name))
		end = x + len(name)
	}
	return string(line)
}

// activitySection is what the disks are reading and writing now, on a
// line; its charts are in its details.
func (m *Model) activitySection(inner int) section {
	t := m.th
	io := m.snap.IO
	parts := []string{
		t.subtle.Render("Reading ") + human.Rate(io.ReadRate),
		t.subtle.Render("Writing ") + human.Rate(io.WriteRate),
		t.subtle.Render("Busy ") + fmt.Sprintf("%.0f%%", io.Busy),
		t.dim.Render("since boot " + human.Bytes(io.ReadTotal) + " read, " + human.Bytes(io.WriteTotal) + " written"),
	}
	var lines []string
	line := ""
	for _, p := range parts {
		switch {
		case line == "":
			line = p
		case lipgloss.Width(line)+4+lipgloss.Width(p) <= inner:
			line += "    " + p
		default:
			lines = append(lines, line)
			line = p
		}
	}
	lines = append(lines, line)
	return section{title: "Disk activity", badge: t.dim.Render(strings.Join(io.Devices, " ")), entries: []entry{{id: "history:io", lines: lines}}}
}

// foldersSection is what fills the system's disk: its biggest folders,
// with what's in the biggest two under them.
func (m *Model) foldersSection(inner int) section {
	t := m.th
	s := section{title: "What takes the space"}
	e, ok := m.du["/"]
	switch {
	case !ok || e.loading:
		s.intro = wrap("Measuring every folder… this can take a minute.", inner)
		for i := range s.intro {
			s.intro[i] = t.dim.Render(s.intro[i])
		}
		return s
	case e.err != "":
		s.intro = wrap(e.err, inner)
		if m.admin == nil || !m.admin.Alive() {
			s.entries = append(s.entries, entry{id: "admin", lines: m.action("Unlock admin access", inner)})
		}
		return s
	}
	u := e.u
	s.badge = t.dim.Render("measured " + human.Duration(m.now.Sub(e.at)) + " ago")
	// The folders that are parts of the disk's bar have its colors here,
	// so the bar and the list read as one; the rest are the bar's "other".
	big := map[string]colorT{}
	for i, c := range m.bigFolders() {
		big[c.Path] = t.part(i)
	}
	barW := min(max(inner/5, 6), 16)
	row := func(swatch, name string, size uint64, quiet bool, frac float64, c colorT) []string {
		n := fmt.Sprintf("%5s", human.Bytes(size))
		if quiet {
			n = t.subtle.Render(n)
		}
		return m.itemRow(swatch+name, t.gauge(frac*100, barW, c)+" "+n, inner)
	}
	const most = 6
	shown := 0
	for _, c := range u.Children {
		if shown == most || c.Size < 1<<20 {
			break
		}
		shown++
		col, part := big[c.Path]
		swatch := lipgloss.NewStyle().Foreground(col).Render("■") + " "
		if !part {
			col = t.muted
			swatch = t.subtle.Render("▒") + " "
		}
		s.entries = append(s.entries, entry{id: "du:" + c.Path, lines: row(swatch, t.bold.Render(tildePath(c.Path)), c.Size, false, share(c.Size, u.Size), col)})
		inside := m.insidePath(c.Path)
		in, ok := m.du[inside]
		if !part || !ok || in.loading || in.err != "" {
			continue
		}
		// What's inside is a step down: quieter, and measured against
		// the folder it's in.
		inner := blend(col, t.track, 0.45)
		for i, g := range in.u.Children {
			if i == 4 || g.Size*20 < c.Size {
				break
			}
			name := filepath.Base(g.Path)
			if inside != c.Path {
				name = tildePath(g.Path)
			}
			s.entries = append(s.entries, entry{id: "du:" + g.Path, lines: row("    ", t.subtle.Render(name), g.Size, true, share(g.Size, c.Size), inner)})
		}
	}
	if shown == 0 {
		s.intro = []string{t.dim.Render("Nothing over a megabyte.")}
	}
	return s
}

// cleanSection is what's safe to remove, and how much each would free.
func (m *Model) cleanSection(inner int) section {
	t := m.th
	s := section{title: "Safe to free"}
	c := m.clean
	switch {
	case c.err != "":
		s.intro = wrap(c.err, inner)
		return s
	case c.at.IsZero() || c.loading:
		s.intro = []string{t.dim.Render("Looking for what can go…")}
		return s
	}
	var total uint64
	row := func(id, label string, size uint64, worth bool, note string) {
		right := t.subtle.Render(human.Bytes(size))
		if worth {
			right = t.warnText.Render(human.Bytes(size))
			total += size
		}
		if note != "" {
			right = t.dim.Render(note+" · ") + right
		}
		s.entries = append(s.entries, entry{id: id, lines: m.itemRow(label, right, inner)})
	}
	row("clean", "System log", c.c.Journal, c.c.Journal > 600<<20, "")
	row("clean:apt", "Downloaded packages", c.c.AptCache, c.c.AptCache > 10<<20, "")
	if n := len(c.c.Autoremove); n > 0 {
		row("clean:unneeded", "Unneeded packages", c.c.AutoremoveSize, true, fmt.Sprint(n))
	}
	for _, u := range m.dock.df {
		if u.Type != "Images" {
			continue
		}
		if size := priv.ParseSize(strings.Fields(u.Reclaimable + " 0")[0]); size > 0 {
			row("prune:unused", "Docker images not in use", size, size > 100<<20, "")
		}
	}
	if total > 0 {
		// Freeing it is in each row's details, and on c: a page has no
		// buttons of its own.
		s.badge = t.warnText.Render("about " + human.Bytes(total))
	} else {
		s.badge = t.okText.Render("nothing to do")
	}
	return s
}

// dockerDiskSection is where Docker's share of the disk goes.
func (m *Model) dockerDiskSection(inner int) section {
	t := m.th
	s := section{title: "Docker"}
	var lines []string
	var total uint64
	for _, u := range m.dock.df {
		label := map[string]string{"Images": "Images", "Containers": "Containers", "Local Volumes": "Volumes", "Build Cache": "Build cache"}[u.Type]
		if label == "" {
			label = u.Type
		}
		total += priv.ParseSize(u.Size)
		lines = append(lines, m.itemRow(t.subtle.Render(label), dockerSize(u.Size), inner)...)
	}
	s.badge = t.subtle.Render(human.Bytes(total))
	s.entries = []entry{{id: "prune", lines: lines, block: true}}
	return s
}

// shareRow draws something's size as its share of a whole: its name, the
// size, the percentage, and a bar that long.
func (m *Model) shareRow(name string, size, whole uint64, inner int) string {
	t := m.th
	pct := 0.0
	if whole > 0 {
		pct = float64(size) / float64(whole) * 100
	}
	nums := fmt.Sprintf("%7s %4.0f%%", human.Bytes(size), pct)
	if pct > 0 && pct < 0.5 {
		// The bar still shows a sliver, so the number shouldn't say nothing.
		nums = fmt.Sprintf("%7s   <1%%", human.Bytes(size))
	}
	barW := min(max(inner/3, 6), 28)
	nameW := inner - len(nums) - 1 - barW
	if nameW < 8 {
		// No room for a bar: the numbers have to do.
		line, _ := spread(name, t.subtle.Render(strings.TrimSpace(nums)), inner)
		return line
	}
	return fit(name, nameW) + t.subtle.Render(nums) + " " + m.diskGauge(pct, barW)
}

// diskGauge is how full a disk is, as a bar.
func (m *Model) diskGauge(pct float64, w int) string {
	th := m.env.Config.Thresholds
	return m.th.rangeGauge(pct, w, th.DiskWarn, th.DiskCrit)
}

// shareRange is share for an amount with a warning and a problem line,
// colored along the range like every such bar.
func (b *detailBuilder) shareRange(label string, pct, warn, crit float64, text string) {
	b.shareBar(label, func(w int) string { return b.t.rangeGauge(pct, w, warn, crit) }, text)
}

// share adds a line to a popup that draws an amount as its share of a
// whole, with the bar first so a column of them lines up.
func (b *detailBuilder) share(label string, pct float64, c colorT, text string) {
	b.shareBar(label, func(w int) string { return b.t.gauge(pct, w, c) }, text)
}

func (b *detailBuilder) shareBar(label string, bar func(w int) string, text string) {
	if b.para || len(b.body) == 0 {
		if len(b.body) > 0 {
			b.body = append(b.body, "")
		}
		b.para = false
	}
	const keyW = 12
	barW := min(max((b.inner-keyW)/3, 6), 20)
	b.body = append(b.body, b.t.subtle.Render(fit(label, keyW-1))+" "+bar(barW)+" "+fit(text, b.inner-keyW-barW-1))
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
		b.body = append(b.body, m.diskGauge(d.Percent, b.inner))
		used := t.bold.Render(human.Bytes(d.Used)) + t.subtle.Render(" used of "+human.Bytes(d.Total))
		line, _ := spread(used, t.bold.Render(human.Bytes(d.Free))+t.subtle.Render(" free"), b.inner)
		b.body = append(b.body, line)
		b.para = true
		if d.FSType != "" {
			b.kv("Filesystem", d.FSType)
		}
		if d.Device != "" {
			b.kv("Device", d.Device)
		}
		if d.InodePercent > 0 {
			b.shareRange("File slots", d.InodePercent, th.DiskWarn, th.DiskCrit, fmt.Sprintf("%.0f%% used", d.InodePercent))
			b.text("File slots are inodes: a disk can run out of them before it runs out of space.", t.dim)
		}
		b.text(fmt.Sprintf("A warning from %.0f%%, a problem from %.0f%%.", th.DiskWarn, th.DiskCrit), t.subtle)
		more := m.historyCharts("disk:"+mount, b)
		return detail{title: "Disk " + mount, headline: headline(t, st, word, fmt.Sprintf("%.0f%% used · %s free", d.Percent, human.Bytes(d.Free))), body: b.body,
			fixes: append([]health.Fix{
				{Label: "What's using the space", Special: "explore:" + mount},
				{Label: "Free up space", Special: "clean"},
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
