package tui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
)

// dockerEvery is how often the containers are listed while they're shown.
// What they use is read as often as the server's own use, which costs the
// helper next to nothing.
const (
	dockerEvery = 5 * time.Second
	// dockerWarm is how often while they aren't.
	dockerWarm = 15 * time.Second
)

type dockerState struct {
	stats map[string]priv.Stats
	// net turns each container's network counts into speeds.
	net  map[string]netRate
	df   []priv.DiskUsage
	dfAt time.Time
	// unused are the images no container uses, as measured with df.
	unused []priv.UnusedImage

	// The list, what the containers use and the room Docker takes are read
	// apart, so none waits for a slower one.
	busy, statsBusy, dfBusy bool
	statsAt                 time.Time
	gen, statsGen           int

	preflight map[string]preflightState

	// apps are the folders in the apps directory with a compose file.
	apps []appFolder
	// dirs are where folders really are: see realDir.
	dirs map[string]string
}

type preflightState struct {
	loading bool
	p       priv.Preflight
	err     string
}

type (
	dockerMsg struct {
		containers []priv.Container
		listErr    error
		apps       []appFolder
	}
	dockerDueMsg int
	statsMsg     struct {
		list []priv.Stats
		err  error
	}
	statsDueMsg int
	dfMsg       struct {
		df     []priv.DiskUsage
		unused []priv.UnusedImage
		err    error
	}
	preflightMsg struct {
		project string
		p       priv.Preflight
		err     error
	}
)

// wantsDocker reports whether what's on the screen shows what containers
// use.
func (m *Model) wantsDocker() bool {
	return m.tab == tabServices || m.tab == tabNetwork || m.tab == tabStorage ||
		(m.modal != nil && (strings.HasPrefix(m.modal.key, "proj:") || strings.HasPrefix(m.modal.key, "ctr:")))
}

// pollDocker reads everything about Docker now.
func (m *Model) pollDocker() tea.Cmd {
	return tea.Batch(m.pollContainers(), m.pollStats(), m.pollDF())
}

// noDocker is whether Docker can't be asked now.
func (m *Model) noDocker() bool {
	return m.admin == nil || !m.admin.Alive() || m.facts.NoDocker
}

func (m *Model) pollContainers() tea.Cmd {
	if m.dock.busy || m.noDocker() {
		return nil
	}
	m.dock.busy = true
	admin, appsDir := m.admin, m.appsDir()
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var msg dockerMsg
		msg.listErr = admin.Call(ctx, "docker.list", nil, &msg.containers)
		msg.apps, _ = readApps(appsDir)
		return msg
	}
}

func (m *Model) pollStats() tea.Cmd {
	if m.dock.statsBusy || m.noDocker() {
		return nil
	}
	if !m.dock.statsAt.IsZero() && time.Since(m.dock.statsAt) < m.refreshEvery()/2 {
		return m.statsLater(m.nextReading(m.wantsDocker()))
	}
	m.dock.statsBusy = true
	admin := m.admin
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		var msg statsMsg
		msg.err = admin.Call(ctx, "docker.stats", nil, &msg.list)
		return msg
	}
}

// pollDF measures the room Docker takes, at most once a minute: it's slow.
func (m *Model) pollDF() tea.Cmd {
	if m.dock.dfBusy || time.Since(m.dock.dfAt) < time.Minute || m.noDocker() {
		return nil
	}
	m.dock.dfBusy = true
	admin := m.admin
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var msg dfMsg
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); msg.err = admin.Call(ctx, "docker.df", nil, &msg.df) }()
		go func() { defer wg.Done(); _ = admin.Call(ctx, "docker.unused", nil, &msg.unused) }()
		wg.Wait()
		return msg
	}
}

func (m *Model) dockerUpdated(msg dockerMsg) tea.Cmd {
	d := &m.dock
	d.busy = false
	if msg.listErr == nil {
		m.facts.Containers, m.facts.DockerErr = msg.containers, ""
	}
	d.apps, d.dirs = msg.apps, nil
	m.evaluate()
	every := dockerEvery
	if !m.wantsDocker() {
		every = dockerWarm
	}
	d.gen++
	gen := d.gen
	return tea.Tick(every, func(time.Time) tea.Msg { return dockerDueMsg(gen) })
}

func (m *Model) statsUpdated(msg statsMsg) tea.Cmd {
	d := &m.dock
	d.statsBusy = false
	if msg.err == nil {
		// Only the ones running now: the rest stopped since.
		d.stats = map[string]priv.Stats{}
		for _, s := range msg.list {
			d.stats[s.Name] = s
		}
		d.statsAt = time.Now()
		d.trackNet(msg.list, d.statsAt)
		m.recordApps()
	}
	every := m.nextReading(m.wantsDocker())
	for _, s := range msg.list {
		if n, ok := d.net[s.Name]; ok && !n.ready {
			every = min(every, time.Second) // speeds need a second reading
		}
	}
	return m.statsLater(every)
}

// statsLater reads what containers use again in a while.
func (m *Model) statsLater(every time.Duration) tea.Cmd {
	d := &m.dock
	d.statsGen++
	gen := d.statsGen
	return tea.Tick(every, func(time.Time) tea.Msg { return statsDueMsg(gen) })
}

func (m *Model) dfUpdated(msg dfMsg) {
	d := &m.dock
	d.dfBusy = false
	d.dfAt = time.Now() // one that failed waits its turn as well
	if msg.err == nil {
		d.df, d.unused = msg.df, msg.unused
		m.evaluate()
	}
}

func (m *Model) preflight(project string) tea.Cmd {
	if m.admin == nil || !m.admin.Alive() {
		return nil
	}
	if m.dock.preflight == nil {
		m.dock.preflight = map[string]preflightState{}
	}
	m.dock.preflight[project] = preflightState{loading: true}
	admin := m.admin
	w, _ := m.wayBackOf(project)
	args := map[string]string{"project": project, "images": strings.Join(w.ids(), " ")}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var p priv.Preflight
		err := admin.Call(ctx, "docker.preflight", args, &p)
		return preflightMsg{project: project, p: p, err: err}
	}
}

// --- grouping ---

type project struct {
	name       string
	containers []priv.Container
}

// projects groups containers by Compose project, with containers that
// don't belong to one last under an empty name.
func (m *Model) projects() []project {
	byName := map[string][]priv.Container{}
	for _, c := range m.facts.Containers {
		byName[c.Project] = append(byName[c.Project], c)
	}
	var out []project
	for name, list := range byName {
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		out = append(out, project{name: name, containers: list})
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].name == "") != (out[j].name == "") {
			return out[j].name == ""
		}
		return out[i].name < out[j].name
	})
	return out
}

// single reports whether a project has just one container, in which case
// the project and its container are one item, with both their actions.
func (p project) single() bool { return p.name != "" && len(p.containers) == 1 }

func (m *Model) container(name string) (priv.Container, bool) {
	for _, c := range m.facts.Containers {
		if c.Name == name {
			return c, true
		}
	}
	return priv.Container{}, false
}

// containerLook is a container's status icon and its color.
func (m *Model) containerLook(c priv.Container) (health.Status, string) {
	t := m.th
	switch {
	case c.State == "running" && c.Health == "unhealthy", c.State == "restarting", c.State == "dead":
		return health.Crit, t.dangerText.Bold(true).Render("✗")
	case c.Crashed():
		return health.Warn, t.warnText.Bold(true).Render("▲")
	case c.State == "running" && c.Restarts >= 3:
		return health.Warn, t.warnText.Render("●")
	case c.State == "running" && c.Health == "starting":
		return health.Info, t.warnText.Render("◌")
	case c.State == "running":
		return health.OK, t.okText.Render("●")
	case c.State == "paused":
		return health.Info, t.infoText.Render("‖")
	}
	return health.Info, t.dim.Render("○")
}

// netRate is a container's network speed, from two readings of its counts.
type netRate struct {
	rx, tx         uint64
	at             time.Time
	rxRate, txRate float64
	ready          bool
}

// trackNet works out each container's speed since the last reading.
func (d *dockerState) trackNet(list []priv.Stats, now time.Time) {
	if d.net == nil {
		d.net = map[string]netRate{}
	}
	seen := map[string]bool{}
	for _, s := range list {
		if !s.HaveNet {
			continue
		}
		seen[s.Name] = true
		next := netRate{rx: s.NetRx, tx: s.NetTx, at: now}
		if prev, ok := d.net[s.Name]; ok && s.NetRx >= prev.rx && s.NetTx >= prev.tx {
			if dt := now.Sub(prev.at).Seconds(); dt >= 1 {
				next.rxRate = float64(s.NetRx-prev.rx) / dt
				next.txRate = float64(s.NetTx-prev.tx) / dt
				next.ready = true
			} else {
				next = prev // too soon to tell
			}
		}
		d.net[s.Name] = next
	}
	for name := range d.net {
		if !seen[name] {
			delete(d.net, name)
		}
	}
}

// --- details ---

func (m *Model) containerDetail(name string, b *detailBuilder) detail {
	t := m.th
	c, ok := m.container(name)
	if !ok {
		b.text("This container doesn't exist anymore.", t.subtle)
		return detail{title: name, headline: headline(t, health.Info, "gone", ""), body: b.body}
	}
	word, summary := m.containerInfo(c, b)
	m.publicAt(m.routesTo("", c.Name), b)
	if n, ok := m.newImage(c.Name); ok {
		b.text("A newer "+n.Ref+" is out. Update on its app installs it.", t.infoText)
	}
	var ranges []health.Fix
	if c.Project == "" {
		ranges = m.usedCharts(appTape, m.hist.apps, c.Name, b)
	}
	m.usedNow([]priv.Container{c}, b)
	m.tail("ctr:"+c.Name, b)
	lvl, _ := m.containerLook(c)
	fixes := append(containerFixes(c), ranges...)
	return detail{title: c.Name, headline: headline(t, lvl, word, summary), body: b.body, fixes: fixes}
}

// containerInfo writes a container's facts and returns its state for the
// headline.
func (m *Model) containerInfo(c priv.Container, b *detailBuilder) (word, summary string) {
	t := m.th
	word, summary = c.State, health.ContainerStatus(c, m.now)
	if c.State == "exited" {
		word = health.Ended(c)
		summary = strings.TrimSpace(strings.TrimPrefix(summary, word))
	}
	if c.State == "running" && c.Health != "" {
		summary += " · " + c.Health
	}

	if c.OOM {
		b.text("Docker killed this container for using too much memory.", t.warnText)
	}
	if c.Error != "" {
		b.text(c.Error, t.dangerText)
	}
	b.kv("Image", c.Image)
	if c.Project != "" {
		b.opens("App", c.Project, "proj:"+c.Project)
		b.kv("Service", orDash(c.Service))
	}
	restarts := fmt.Sprintf("%d", c.Restarts)
	if c.Policy != "" && c.Policy != "no" {
		restarts += t.dim.Render(" · policy " + c.Policy)
	}
	b.kv("Restarts", restarts)
	if c.State == "exited" {
		b.kv("Exit code", strconv.Itoa(c.Exit))
	}
	if len(c.Ports) > 0 {
		b.kv("Ports", strings.Join(c.Ports, ", "))
	}
	b.kv("Created", c.Created.Local().Format("2 Jan 2006 15:04"))
	if c.LogPath != "" {
		log := human.Bytes(c.LogSize)
		if c.LogUnlimited() {
			log += t.dim.Render(" · no limit")
		} else if c.LogMaxSize != "" {
			log += t.dim.Render(" · trimmed at " + c.LogMaxSize)
		}
		b.kv("Log", log)
	}
	if st, ok := m.dock.stats[c.Name]; ok {
		cores := float64(max(m.snap.Cores, 1))
		b.share("CPU", st.CPU/cores, 80, 95, fmt.Sprintf("%.1f%% of %s", st.CPU, human.Plural(m.snap.Cores, "core", "cores")))
		if st.MemLimit > 0 {
			th := m.env.Config.Thresholds
			b.share("Memory", st.MemPct, th.MemoryWarn, th.MemoryCrit, human.Bytes(st.MemUsed)+" of "+human.Bytes(st.MemLimit))
		} else {
			b.kv("Memory", human.Bytes(st.MemUsed))
		}
		switch {
		case st.HostNet:
			b.kv("Network", "the server's own"+t.dim.Render(" · counted with the server"))
		case st.HaveNet:
			if n := m.dock.net[c.Name]; n.ready {
				b.kv("Network", "↓ "+human.Rate(n.rxRate)+"  ↑ "+human.Rate(n.txRate))
			}
			b.kv("Since start", "↓ "+human.Bytes(st.NetRx)+"  ↑ "+human.Bytes(st.NetTx))
		default:
			b.kv("Network", st.NetIO+t.dim.Render(" in / out"))
		}
		b.kv("Disk I/O", st.BlockIO+t.dim.Render(" read / written"))
		b.kv("Processes", fmt.Sprintf("%d", st.PIDs))
	}
	return word, summary
}

func containerFixes(c priv.Container) []health.Fix {
	args := map[string]string{"container": c.Name}
	logs := health.Fix{Label: "Logs", Special: "logs", Args: args}
	var fixes []health.Fix
	if c.State == "running" || c.State == "restarting" {
		stopNote := "It stays stopped until you start it again."
		if c.Policy == "always" || c.Policy == "unless-stopped" {
			stopNote = "Docker won't restart it on its own, until you start it again."
		}
		fixes = []health.Fix{
			logs,
			{Label: "Shell", Special: "shell", Args: args},
			{Label: "Restart", Op: "docker.restart", Args: args, Done: "Restarted " + c.Name},
			{Label: "Stop", Op: "docker.stop", Args: args, Danger: true, Confirm: "Stop " + c.Name + "? " + stopNote, Done: "Stopped " + c.Name},
		}
	} else {
		fixes = []health.Fix{
			{Label: "Start", Op: "docker.start", Args: args, Done: "Started " + c.Name},
			logs,
			{Label: "Remove", Op: "docker.remove", Args: args, Danger: true, Done: "Removed " + c.Name,
				Confirm: "Remove the container " + c.Name + "? Its image and named volumes stay, but anything written inside the container itself is gone. Compose makes a new one on its next up."},
		}
	}
	return fixes
}

func (m *Model) projectDetail(name string, b *detailBuilder) detail {
	t := m.th
	var p project
	for _, x := range m.projects() {
		if x.name == name {
			p = x
		}
	}
	if len(p.containers) == 0 {
		b.text("This project has no containers anymore.", t.subtle)
		return detail{title: name, headline: headline(t, health.Info, "gone", ""), body: b.body}
	}
	up, worst := 0, health.OK
	for _, c := range p.containers {
		if c.State == "running" {
			up++
		}
		if lvl, _ := m.containerLook(c); lvl > worst {
			worst = lvl
		}
	}
	first := p.containers[0]
	for _, c := range p.containers {
		if c.ConfigFiles != "" {
			first = c // the compose labels; every container should have them
			break
		}
	}
	if list := m.newIn(name); len(list) > 0 {
		news, it := "New images are", "them"
		if len(list) == 1 {
			news, it = "A new image is", "it"
		}
		b.text(news+" out for "+strings.Join(list, ", ")+". Update installs "+it+".", t.infoText)
	}
	if first.WorkingDir != "" {
		b.kv("Directory", tildePath(first.WorkingDir))
	}
	m.publicAt(m.routesTo(name, ""), b)
	if first.ConfigFiles != "" {
		var files []string
		for _, f := range strings.Split(first.ConfigFiles, ",") {
			files = append(files, tildePath(f))
		}
		b.kv("Compose", strings.Join(files, ", "))
	}
	var word, summary string
	var links []link
	if p.single() {
		word, summary = m.containerInfo(first, b)
		b.body.facts = slices.DeleteFunc(b.body.facts, func(f design.Fact) bool { return f.ID == "proj:"+name }) // that's here
		m.tail("proj:"+name, b)
	}
	ranges := m.usedCharts(appTape, m.hist.apps, name, b)
	m.usedNow(p.containers, b)
	if !p.single() {
		links = m.containerLinks(p)
	}
	m.lastBackup(name, b)
	m.scheduleSays(name, b)

	args := map[string]string{"project": name}
	action := func(a string) map[string]string { return map[string]string{"project": name, "action": a} }
	fixes, last := ranges, []health.Fix(nil)
	if p.single() {
		// The container's own actions, with stopping or removing it last.
		for _, f := range containerFixes(first) {
			if f.Danger {
				last = append(last, f)
			} else {
				fixes = append(fixes, f)
			}
		}
	} else {
		if source, ok := strings.CutPrefix(m.sourceOf("proj:"+name), "ctr:"); ok {
			fixes = append(fixes, health.Fix{Label: "Logs", Say: "what " + source + " wrote", Special: "logs", Args: map[string]string{"container": source}})
		}
		fixes = append(fixes, health.Fix{Label: "Restart all", Op: "docker.project", Args: action("restart"), Done: "Restarted " + name})
	}
	if up < len(p.containers) && !p.single() {
		// Those that are off can be meant to be, unless something's wrong.
		fixes = append(fixes, health.Fix{Label: "Start all", Aside: up > 0 && worst < health.Warn, Op: "docker.project", Args: action("start"), Done: "Started " + name})
	}

	if first.ConfigFiles == "" {
		b.text("opsie can't find this project's compose file, so it can't update it.", t.subtle)
	} else {
		pf := m.dock.preflight[name]
		switch {
		case pf.loading:
			b.text("Checking there's room to update…", t.dim)
		case pf.err != "":
			b.text("Couldn't check free space ("+pf.err+"); updating may run out of room.", t.warnText)
			fixes = append(fixes, m.updateFixes(name, args, "", "")...)
		default:
			pullBlocked, pullWarn := ops.Room(pf.p, false)
			buildBlocked, buildWarn := ops.Room(pf.p, true)
			if pullBlocked != "" {
				b.text(pullBlocked, t.dangerText)
				fixes = append(fixes, health.Fix{Label: "Clean up", Full: "Free up space", Say: "there's no room to update now", Special: "open:prune"})
			} else {
				if pullWarn != "" {
					b.text(pullWarn, t.warnText)
				}
				fixes = append(fixes, m.updateFixes(name, args, pullWarn, buildWarn)...)
				if buildBlocked != "" {
					b.text(buildBlocked, t.warnText)
					fixes = fixes[:len(fixes)-1] // no rebuild
				}
			}
		}
	}
	if back, ok := m.wentBack(name); ok {
		at := back.Time.Local().Format("2 Jan 15:04")
		say := "You rolled it back on " + at + "."
		if back.By == audit.Schedule {
			say = "Its scheduled update on " + at + " didn't work, so opsie rolled it back."
		}
		if len(m.newIn(name)) == 0 {
			say += " opsie suggests the next new image, not the one you left."
		}
		b.text(say, t.subtle)
	}
	if pf := m.dock.preflight[name]; !pf.loading && pf.err == "" && first.ConfigFiles != "" {
		// The images from before are gone after a clean-up.
		if w, _ := m.wayBackOf(name); !slices.ContainsFunc(w.ids(), func(id string) bool { return slices.Contains(pf.p.Missing, id) }) {
			if back := m.rollBackFix(name); back != nil {
				fixes = append(fixes, *back)
			}
		}
	}
	if first.WorkingDir != "" {
		fixes = append(fixes, folderFix(first.WorkingDir), health.Fix{Label: "Backups", Special: "backup:" + name})
		if first.ConfigFiles != "" {
			fixes = append(fixes, m.scheduleUpdates(name, p.containers)...)
		}
	}
	if p.single() {
		return detail{title: name, headline: headline(t, worst, word, summary), body: b.body, fixes: append(fixes, last...)}
	}
	fixes = append(fixes, health.Fix{Label: "Stop all", Op: "docker.project", Args: action("stop"), Danger: true,
		Confirm: "Stop every container in " + name + "? They stay stopped until you start them again.", Done: "Stopped " + name})

	summary = fmt.Sprintf("%d of %d up", up, len(p.containers))
	word = "running"
	if up == 0 {
		word = "stopped"
	}
	return detail{title: name, headline: headline(t, worst, word, summary), body: b.body, fixes: fixes, links: links, linksTitle: "Containers"}
}

// updateFixes are the pull and rebuild actions, with any space warning in
// their confirmation. Both back the app up first when they can.
func (m *Model) updateFixes(name string, args map[string]string, pullWarn, buildWarn string) []health.Fix {
	with := func(mode string) map[string]string {
		out := map[string]string{"mode": mode}
		if m.projectDir(name) != "" {
			out[withBackup] = "1"
		}
		for k, v := range args {
			out[k] = v
		}
		return out
	}
	say := ""
	switch n := len(m.newIn(name)); {
	case n == 1:
		say = "a new image is out"
	case n > 1:
		say = fmt.Sprintf("%d new images are out", n)
	case m.imagesKnown(name):
		say = "no newer image is out"
	}
	return []health.Fix{
		{Label: "Update", Say: say, Op: "compose.update", Args: with("pull"), Danger: true, Wanted: len(m.newIn(name)) > 0, Done: "Updated " + name, Confirm: pullWarn},
		{Label: "Rebuild", Say: "builds its own images again", Op: "compose.update", Args: with("build"), Danger: true, Done: "Rebuilt " + name, Confirm: buildWarn},
	}
}

// dockerSize rewrites Docker's sizes (7.203GB) the way the rest of opsie
// shows them (6.7G).
func dockerSize(s string) string {
	if n := priv.ParseSize(s); n > 0 || strings.HasPrefix(s, "0") {
		return human.Bytes(n)
	}
	return s
}

// reclaimable is the space a prune could free, or "" for none.
func reclaimable(u priv.DiskUsage) string {
	f := strings.Fields(u.Reclaimable)
	if len(f) == 0 || priv.ParseSize(f[0]) == 0 {
		return ""
	}
	return dockerSize(f[0])
}

func (m *Model) pruneDetail(b *detailBuilder) detail {
	t := m.th
	plain := tea.NewStyle()
	if len(m.dock.df) == 0 {
		b.text("Measuring disk use…", t.dim)
	}
	for _, u := range m.dock.df {
		label := dfName(u.Type)
		value := dockerSize(u.Size)
		if u.Type != "Build Cache" {
			value += t.dim.Render(fmt.Sprintf(" · %d, %d in use", u.Total, u.Active))
		}
		if r := reclaimable(u); r != "" {
			value += t.dim.Render(" · ") + t.warnText.Render(r+" not in use")
		}
		b.kv(label, value)
	}

	// What each button would free, so none of them is a surprise.
	var leftover, unused uint64
	var named []string
	for _, img := range m.dock.unused {
		if img.Ref == "" {
			leftover += img.Size
			continue
		}
		unused += img.Size
		named = append(named, img.Ref)
	}
	var cache uint64
	for _, u := range m.dock.df {
		if u.Type == "Build Cache" {
			cache = priv.ParseSize(strings.Fields(u.Reclaimable + " 0")[0])
		}
	}
	var stopped []string
	for _, c := range m.facts.Containers {
		if c.State != "running" && c.State != "restarting" && c.State != "paused" {
			stopped = append(stopped, c.Name)
		}
	}

	b.text("Clean up removes leftover image layers and the build cache, about "+human.Bytes(leftover+cache)+". Always safe.", plain)
	fixes := []health.Fix{{Label: "Clean up", Full: "Clean up Docker", Say: "about " + human.Bytes(leftover+cache) + ", always safe", Op: "docker.prune", Args: map[string]string{"mode": "safe"}, Done: "Cleaned up"}}
	if len(named) > 0 {
		b.text(fmt.Sprintf("Remove images removes the %s no container uses, about %s: old versions, and things no longer set up.", human.Plural(len(named), "image", "images"), human.Bytes(unused)), plain)
		for _, img := range m.dock.unused {
			if img.Ref == "" {
				continue
			}
			b.row(t.subtle.Render(fmt.Sprintf("%6s", human.Bytes(img.Size))) + "  " + img.Ref)
		}
		b.text("One that's needed again is downloaded or built again.", t.subtle)
		confirm := fmt.Sprintf("Remove these %s? ", human.Plural(len(named), "image", "images")) + strings.Join(named, ", ") + ". One that's needed later is downloaded again; one that was built on this server has to be built again."
		fixes = append(fixes, health.Fix{Label: "Remove images", Full: "Remove unused images", Say: "about " + human.Bytes(unused) + " that nothing uses", Op: "docker.prune", Args: map[string]string{"mode": "unused"}, Danger: true, Confirm: confirm, Done: "Cleaned up"})
	}
	deep := "Deep clean also removes stopped containers, unused networks and every unused image."
	deepConfirm := "Remove every unused image, the whole build cache, unused networks and every stopped container?"
	if len(stopped) > 0 {
		deep += " Right now the stopped containers are " + strings.Join(stopped, ", ") + "."
		deepConfirm = "Remove every unused image, the whole build cache, unused networks and these stopped containers: " + strings.Join(stopped, ", ") + "?"
	}
	b.text(deep+" Volumes are never touched.", plain)
	if apps := m.onlyBackBy(m.dock.unused); len(apps) > 0 {
		b.text("Any of these also removes the images from before an update, so you can't roll back anymore: "+strings.Join(apps, ", ")+".", t.warnText)
	}
	fixes = append(fixes, health.Fix{Label: "Deep clean", Full: "Deep clean Docker", Op: "docker.prune", Args: map[string]string{"mode": "all"}, Danger: true, Confirm: deepConfirm, Done: "Cleaned up"})
	return detail{title: "Docker disk space", body: b.body, fixes: fixes, within: "the images, and what each removes"}
}

// publicAt lists the public hostnames that lead to something.
func (m *Model) publicAt(routes []priv.Route, b *detailBuilder) {
	for i, r := range routes {
		label := ""
		if i == 0 {
			label = "Public at"
		}
		b.opens(label, r.Host+r.Path, routeID(r))
	}
}

// imagesKnown reports whether the registries were asked about all of an
// app's images.
func (m *Model) imagesKnown(project string) bool {
	known := false
	for _, c := range m.facts.Containers {
		if c.Project != project {
			continue
		}
		i := slices.IndexFunc(m.facts.ImageChecks, func(k registry.Check) bool { return k.Container == c.Name && k.Err == "" })
		if i < 0 {
			return false
		}
		known = true
	}
	return known
}

// usedNow are the readings on the card of what runs in containers: what they
// use now, with the day of its charts if there's a record. While they're all
// off there's nothing to read.
func (m *Model) usedNow(list []priv.Container, b *detailBuilder) {
	if countUp(list) == 0 {
		b.body.off = true
		return
	}
	u := m.useOf(list)
	if !u.have {
		return
	}
	add := func(ms measure, value float64, level design.Level) {
		c := design.Chart{Kind: ms.kind, Name: ms.name}
		for _, day := range b.body.charts {
			if day.Name == ms.name {
				c = day
			}
		}
		c.Note, c.Level = "", level
		c.Figure, c.Unit = figure(ms.show(value))
		b.body.now = append(b.body.now, c)
	}
	th := m.env.Config.Thresholds
	full := 0.0 // how near one of them is to its limit
	for _, c := range list {
		if st := m.dock.stats[c.Name]; st.MemLimit > 0 {
			full = max(full, st.MemPct)
		}
	}
	add(measures[cpuMeasure], u.cpu, levelAt(u.cpu/float64(max(m.snap.Cores, 1)), 80, 95))
	add(measures[memMeasure], float64(u.mem), levelAt(full, th.MemoryWarn, th.MemoryCrit))
	if u.haveNet {
		add(measures[netMeasure], u.rx+u.tx, design.Calm)
	}
}

// portFacts are what's behind a port that anyone can connect to.
func (m *Model) portFacts(name string, r health.Result, b *detailBuilder) {
	c, ok := m.container(name)
	if !ok {
		return
	}
	b.kv("Port", r.Summary)
	b.kv("Open to", "anyone")
	app, key := c.Name, "ctr:"+c.Name
	if c.Project != "" {
		app, key = c.Project, "proj:"+c.Project
	}
	b.opens("App", app, key)
	b.kv("Image", c.Image)
	b.kv("Up", human.Duration(m.now.Sub(c.Started)))
}

// newImage reports whether a registry has a newer image for a container.
func (m *Model) newImage(container string) (registry.Check, bool) {
	for _, c := range m.facts.ImageChecks {
		if c.Container == container && c.Newer {
			return c, true
		}
	}
	return registry.Check{}, false
}
