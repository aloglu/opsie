package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/priv"
)

// duFresh is how long a folder's measurement is reused.
const duFresh = 10 * time.Minute

type duEntry struct {
	loading bool
	u       priv.DirUsage
	err     string
	at      time.Time
}

// waiting is whether there's nothing to show yet; while a folder is
// measured again, the last measurement stays.
func (e duEntry) waiting() bool { return e.loading && e.at.IsZero() }

type cleanState struct {
	loading bool
	c       priv.Cleanable
	err     string
	at      time.Time
}

type (
	duMsg struct {
		path string
		u    priv.DirUsage
		err  error
	}
	cleanMsg struct {
		c   priv.Cleanable
		err error
	}
)

// explore opens the folder sizes of path, or measures them again.
func (m *Model) explore(path string, again bool) tea.Cmd {
	if again {
		delete(m.du, path)
		return m.loadDu(path)
	}
	return m.openLink("du:" + path)
}

func (m *Model) loadDu(path string) tea.Cmd {
	if m.du == nil {
		m.du = map[string]duEntry{}
	}
	if e, ok := m.du[path]; ok && (e.loading || time.Since(e.at) < duFresh) {
		return nil
	}
	if m.admin == nil || !m.admin.Alive() {
		if !m.du[path].at.IsZero() {
			return nil // the last measurement still says more
		}
		m.du[path] = duEntry{err: "Measuring every folder needs admin access, which is locked.", at: time.Now()}
		return nil
	}
	e := duEntry{loading: true}
	if was := m.du[path]; was.err == "" {
		e.u, e.at = was.u, was.at
	}
	m.du[path] = e
	admin := m.admin
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		var u priv.DirUsage
		err := admin.Call(ctx, "disk.usage", map[string]string{"path": path}, &u)
		return duMsg{path: path, u: u, err: err}
	}
}

func (m *Model) duUpdated(msg duMsg) {
	e := duEntry{u: msg.u, at: time.Now()}
	if msg.err != nil {
		e.err = msg.err.Error()
	}
	if m.du == nil {
		// Forgotten while this was being measured.
		m.du = map[string]duEntry{}
	}
	m.du[msg.path] = e
}

func (m *Model) loadClean() tea.Cmd {
	if m.clean.loading || (!m.clean.at.IsZero() && time.Since(m.clean.at) < time.Minute) {
		return nil
	}
	if m.admin == nil || !m.admin.Alive() {
		m.clean = cleanState{err: "Finding what can be cleaned needs admin access, which is locked.", at: time.Now()}
		return nil
	}
	m.clean.loading = true
	admin := m.admin
	return tea.Batch(m.pollDocker(), func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var c priv.Cleanable
		err := admin.Call(ctx, "disk.cleanable", nil, &c)
		return cleanMsg{c: c, err: err}
	})
}

func (m *Model) cleanUpdated(msg cleanMsg) {
	m.clean = cleanState{c: msg.c, at: time.Now()}
	if msg.err != nil {
		m.clean.err = msg.err.Error()
	}
}

// forgetDisk drops measurements after something freed space.
func (m *Model) forgetDisk() {
	m.du = nil
	m.clean = cleanState{}
}

// duNote explains folders that are better cleaned another way.
func duNote(path string) (string, *health.Fix) {
	switch {
	case path == "/var/lib/docker" || strings.HasPrefix(path, "/var/lib/docker/"):
		return "Docker's images, containers and volumes. Don't delete files here; Docker's own clean-up is safe.", &health.Fix{Label: "Clean Docker", Say: "what Docker can do without", Special: "open:prune"}
	case path == "/var/lib/containerd" || strings.HasPrefix(path, "/var/lib/containerd/"):
		return "Container images that containerd keeps for Docker. Docker's own clean-up frees them.", &health.Fix{Label: "Clean Docker", Say: "what Docker can do without", Special: "open:prune"}
	case strings.HasPrefix(path, "/var/log/journal"), path == "/var/log":
		return "Logs. The system log can be trimmed safely.", &health.Fix{Label: "Clean up", Special: "clean"}
	case strings.HasPrefix(path, "/var/cache/apt"):
		return "Packages apt downloaded to install. They can be cleared safely.", &health.Fix{Label: "Clean up", Special: "clean"}
	case path == "/proc" || path == "/sys" || path == "/dev" || path == "/run":
		return "Not files on the disk: the system shows these in memory.", nil
	}
	return "", nil
}

func (m *Model) duDetail(path string, b *detailBuilder) detail {
	t := m.th
	title := "Space in " + tildePath(path)
	e, ok := m.du[path]
	var fixes []health.Fix
	if note, fix := duNote(path); note != "" {
		b.text(note, t.subtle)
		if fix != nil {
			fixes = append(fixes, *fix)
		}
	}
	switch {
	case !ok || e.waiting():
		b.text("Measuring every folder… this can take a minute.", t.dim)
		return detail{title: title, headline: headline(t, health.Info, "measuring", ""), body: b.body, fixes: append(fixes, m.upFix(path)...), list: true}
	case e.err != "":
		b.text(e.err, t.dangerText)
		return detail{title: title, body: b.body, fixes: append(fixes, m.upFix(path)...), list: true}
	}
	u := e.u
	// Folders under a megabyte only make the list longer.
	var big []priv.DirSize
	small, smallSize := u.More, u.MoreSize
	for _, c := range u.Children {
		if c.Size < 1<<20 {
			small++
			smallSize += c.Size
		} else {
			big = append(big, c)
		}
	}
	// Everything here as its share of the folder: the folders, which open,
	// the files beside them, and the small folders together.
	of := func(size uint64) string {
		return fmt.Sprintf("%s · %.0f%%", human.Bytes(size), share(size, u.Size)*100)
	}
	var links []link
	for _, c := range big {
		links = append(links, link{key: "du:" + c.Path, name: filepath.Base(c.Path) + "/", say: of(c.Size)})
	}
	if u.Files > 0 {
		b.kv("Files here", of(u.Files))
	}
	if small > 0 {
		b.kv(fmt.Sprintf("%d smaller", small), of(smallSize))
	}
	if len(u.Children) == 0 {
		b.text("No folders inside, only files.", t.subtle)
	}
	b.text("Measured "+human.Duration(m.now.Sub(e.at))+" ago. Disks mounted inside this one aren't counted.", t.dim)
	fixes = append(fixes, m.upFix(path)...)
	fixes = append(fixes, health.Fix{Label: "Measure again", Special: "explore!:" + path})
	return detail{title: title, headline: headline(t, health.Info, human.Bytes(u.Size), ""), body: b.body, fixes: fixes, links: links, linksTitle: "Folders in it", list: true}
}

func (m *Model) upFix(path string) []health.Fix {
	if path == "/" {
		return nil
	}
	parent := filepath.Dir(path)
	return []health.Fix{{Label: "Up to " + tildePath(parent), Say: "the folder this one is in", Special: "explore:" + parent}}
}

func (m *Model) cleanDetail(b *detailBuilder) detail {
	t := m.th
	plain := tea.NewStyle()
	c := m.clean
	if c.err != "" {
		b.text(c.err, t.dangerText)
		return detail{title: "Free up space", body: b.body}
	}
	if c.at.IsZero() {
		b.text("Looking for what can go…", t.dim)
		return detail{title: "Free up space", body: b.body}
	}
	b.text("Only what's safe to remove: none of it is your data.", plain)
	var fixes []health.Fix
	var total uint64

	journal := human.Bytes(c.c.Journal)
	b.kv("System log", journal)
	if c.c.Journal > 600<<20 {
		total += c.c.Journal - 500<<20
		fixes = append(fixes, health.Fix{Label: "Trim logs", Say: "the oldest go, 500 MB stay", Full: "Trim the system log", Op: "journal.vacuum", Done: "Trimmed the system log",
			Danger: true, Confirm: "Delete the oldest system log entries until the log is 500 MB? Older history from journalctl is gone after this."})
	}
	b.kv("Downloads", human.Bytes(c.c.AptCache)+t.dim.Render(" · packages apt already installed"))
	if c.c.AptCache > 10<<20 {
		total += c.c.AptCache
		fixes = append(fixes, health.Fix{Label: "Clear cache", Say: "frees " + human.Bytes(c.c.AptCache) + " of old downloads", Full: "Clear downloaded packages", Op: "apt.clean", Done: "Cleared downloaded packages"})
	}
	if n := len(c.c.Autoremove); n > 0 {
		b.kv("Unneeded", human.Plural(n, "package", "packages")+t.dim.Render(" · "+human.Bytes(c.c.AutoremoveSize)))
		b.text(strings.Join(c.c.Autoremove, ", "), t.subtle)
		total += c.c.AutoremoveSize
		fixes = append(fixes, health.Fix{Label: "Remove unused", Say: human.Plural(n, "package", "packages") + " nothing needs", Full: "Remove " + human.Plural(n, "unneeded package", "unneeded packages"), Op: "apt.autoremove",
			Args: map[string]string{"expect": strings.Join(c.c.Autoremove, " ")}, Danger: true, Done: "Removed unneeded packages",
			Confirm: "Remove these packages, which were installed only for something that's gone now: " + strings.Join(c.c.Autoremove, ", ") + "? Old kernels are among them when there are any; the one running now is never removed."})
	} else {
		b.kv("Unneeded", "no packages")
	}
	var docker uint64
	for _, u := range m.dock.df {
		if u.Type == "Images" || u.Type == "Build Cache" {
			docker += priv.ParseSize(strings.Fields(u.Reclaimable + " 0")[0])
		}
	}
	if docker > 0 {
		b.kv("Docker", human.Bytes(docker)+t.dim.Render(" in unused images and build cache"))
		fixes = append(fixes, health.Fix{Label: "Clean Docker", Say: "what Docker can do without", Special: "open:prune"})
	}
	if len(fixes) == 0 {
		b.text("Nothing worth removing now.", t.subtle)
	} else if total > 0 {
		b.text("About "+human.Bytes(total)+" can go, not counting Docker.", t.subtle)
	}
	fixes = append(fixes, health.Fix{Label: "Explore", Special: "explore:/"})
	return detail{title: "Free up space", body: b.body, fixes: fixes}
}
