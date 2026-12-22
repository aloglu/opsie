// Package tui is opsie's terminal interface.
package tui

import (
	"context"
	"encoding/json"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/update"
	"github.com/aloglu/opsie/internal/watch"
)

// historyLen is how many samples the charts remember; wider than any
// terminal so charts fill on big screens.
const historyLen = 300

type series []float64

func (s *series) push(v float64) {
	*s = append(*s, v)
	if len(*s) > historyLen {
		*s = append((*s)[:0], (*s)[len(*s)-historyLen:]...)
	}
}

// add is a reading that n beats went by for, or if that's none, a later one of
// the last beat.
func (s *series) add(v float64, n int) {
	if n < 1 && len(*s) > 0 {
		(*s)[len(*s)-1] = v
		return
	}
	for range max(n, 1) {
		s.push(v)
	}
}

// beats counts the times readings are due: every live chart has one column for
// each, so that a second is as wide in all of them, also when readings came
// late or, while the window isn't looked at, less often.
type beats struct {
	every time.Duration
	last  int64
}

// pass takes in that there's a reading, and returns how many beats went by
// since the one before.
func (b *beats) pass(now time.Time, every time.Duration) int {
	if every <= 0 {
		every = time.Second
	}
	at := now.UnixNano() / int64(every)
	n := at - b.last
	if b.last == 0 || b.every != every || n < 0 {
		n = 1
	}
	b.every, b.last = every, at
	return int(min(n, historyLen))
}

// Model is the dashboard.
type Model struct {
	env *app.Env
	th  theme
	// du and clean are disk measurements, made when asked for.
	du    map[string]duEntry
	clean cleanState
	// hist is what the background checks recorded.
	hist histState
	// bar is when the scroll bar is there.
	bar scrollBar
	// pressedAt is when a key or the mouse was pressed last, and calm whether
	// nothing had been right before that: see calmAfter.
	pressedAt time.Time
	calm      bool
	// cron is what the crontabs hold, read with the Services page.
	cron cronState
	// bk is what's in the backup folder.
	bk backupsState
	// appSizes is how much each app has to back up, by project.
	appSizes map[string]appSize
	// move is the last run of Back up everything or Restore from backups.
	mv *moveState
	// tails are the last lines of the logs that details showed.
	tails map[string]tailEntry
	// valued are the settings, as last worked out.
	valued valuesRead
	// passkeyLink is the link that adds a passkey, while it works.
	passkeyLink passkeyLink
	// audit is the action log, as last read.
	audit auditCache
	// net is the interfaces and speed tests; agents the AI agents' usage.
	net    netState
	agents agentsState

	width, height int
	now           time.Time

	collector *metrics.Collector
	started   time.Time
	snap      metrics.Snapshot
	haveSnap  bool
	cpu, mem  series
	swap      series
	rx, tx    series
	// rd and wr are what the disks read and wrote.
	rd, wr series

	facts     facts.Facts
	haveFacts bool
	gathering bool
	// checkingOnline is set while the second step of the checks runs.
	checkingOnline bool
	// oldFacts is set while what's shown is what the last launch found;
	// oldFlash is the note that says so.
	oldFacts bool
	oldFlash int
	// asked is what needed you when you asked for everything to be
	// checked again, so the answer can say what changed; nil when the
	// checks run on their own.
	asked map[string]health.Result
	// askedOnline is set once an online pass has started since you
	// asked, so one already under way doesn't answer for it; onlineAgain
	// starts another when one was under way.
	askedOnline, onlineAgain bool
	nextFacts                time.Time

	admin *priv.Client
	// fakeAdmin stands in for the helper in tests.
	fakeAdmin priv.Caller
	// leftAsked is whether the helper was asked what the last opsie left to
	// finish.
	leftAsked bool
	adminErr  error

	results []health.Result

	watcher     health.Watcher
	haveWatcher bool
	history     []watch.Event
	past        pastState

	tab   tabID
	lists [tabCount]list
	// when is the time that's shown: the page's, or once you moved through
	// time in what's open over it, that. page then is the page's own.
	when
	page *when
	// menu is set while a phone's menu is open, and menuPage is the page
	// selected in it.
	menu     bool
	menuPage string
	// from is where you were before something was opened on another page.
	from *origin

	dock  dockerState
	svc   svcState
	procs procState
	logs  logState

	modal *modal
	// find is the Find box, when it's open.
	find *finder
	// snooze is the warnings put off until later.
	snooze snoozes
	// steps is what an update is on right now.
	// jobs are this session's actions, waiting, running and done; runs
	// are the finished ones kept on disk, read once.
	jobs     []*job
	runs     []runRecord
	runsRead bool

	flash flash

	updateVersion string
	// Reexec is set when opsie updated itself and should restart.
	Reexec bool

	motion motion
	// sampleGen invalidates superseded sampleDueMsg ticks (e.g. when focus
	// returns early from a blurred 10s interval).
	sampleGen int
	// blurred is set while the terminal window/tab does not have focus,
	// letting opsie throttle live polling and skip animations until focus
	// returns.
	blurred bool
	// painter draws on the terminal. Without one the view is text.
	painter *design.Painter
	// made is what was worked out for the frame that's being drawn: see once.
	made map[madeKey]any
	// targets are what can be tapped, as last drawn.
	targets []design.Target
	// beats counts the server's own readings, and tapes are what each app and
	// service used at each of them.
	beats beats
	tapes map[string]*tape
	// held is the chart that's being dragged along: what's under the pointer
	// then is of no matter.
	held *grip
}

type flashKind int

const (
	flashInfo flashKind = iota
	flashOK
	flashWarn
	flashError
)

type flash struct {
	text  string
	kind  flashKind
	id    int
	until time.Time
}

// New builds the dashboard.
func New(env *app.Env) *Model {
	m := &Model{
		env:       env,
		th:        newTheme(),
		now:       time.Now(),
		started:   time.Now(),
		collector: metrics.NewCollector(),
	}
	m.motion.live = true
	m.loadSnoozes()
	for i := range m.lists {
		m.lists[i].follow = true
	}
	if env.ConfigErr != nil {
		m.setFlash("Config has an error, using defaults: "+env.ConfigErr.Error(), flashError, 10*time.Second)
	}
	if !env.Dev {
		if latest, newer := update.Cached(env.Paths.MetaFile(), env.Version); newer {
			m.updateVersion = latest
		}
	}
	return m
}

// Messages.
type (
	clockMsg         time.Time
	initialSampleMsg metrics.Snapshot
	sampleMsg        metrics.Snapshot
	sampleDueMsg     int
	factsDueMsg      time.Time
	factsMsg         facts.Facts
	// onlineMsg is what the slower second step of the checks found: the
	// images the containers run, newer ones out there, and the sites.
	onlineMsg facts.Facts
	adminMsg  struct {
		client *priv.Client
		err    error
	}
	fixDoneMsg struct {
		fix health.Fix
		out json.RawMessage
		err error
		// job is the job it ran as, which shows how it went.
		job *job
	}
	shellDoneMsg struct {
		container string
		action    string
		args      map[string]string
		err       error
	}
	unlockDoneMsg  struct{ err error }
	selfUpdatedMsg struct{ err error }
	updateFoundMsg string
	// versionCheckedMsg is the answer to a check asked for in Settings.
	versionCheckedMsg struct {
		latest string
		err    error
	}
	flashExpiredMsg int
	countdownMsg    int
)

func (m *Model) Init() tea.Cmd {
	// Start the admin helper immediately in the background so sudo/helper
	// startup overlaps with the initial history load.
	adminCh := make(chan tea.Msg, 1)
	go func() { adminCh <- startAdmin()() }()
	// Frame 1 waits only for instant readings (history sidecars + non-blocking
	// host/memory/disk snapshot) so the screen appears in ~15-25 ms; the
	// settled 50 ms CPU/net/IO rate glides in right after.
	first := m.early(200*time.Millisecond, m.loadHistory(), m.sampleInstant())
	return tea.Batch(
		first,
		m.sampleNow(),
		func() tea.Msg { return <-adminCh },
		clockTick(),
		m.checkUpdate(),
		// Every page's own readings start now, so each is full by the time
		// it's opened. The ones that need admin access start with it.
		// Agents' multi-GB session logs are loaded lazily when opening Agents
		// or the phone menu so startup stays fast and lean.
		m.pollServices(),
		m.pollProcs(),
		m.networkPoll(),
	)
}

// early runs commands now and takes in what they find, for at most so
// long; what isn't back by then comes in later as usual.
func (m *Model) early(most time.Duration, cmds ...tea.Cmd) tea.Cmd {
	last := m.loadLastSeen()
	got := make([]chan tea.Msg, 0, len(cmds))
	for _, cmd := range cmds {
		if cmd == nil {
			continue
		}
		c := make(chan tea.Msg, 1)
		go func() { c <- cmd() }()
		got = append(got, c)
	}
	then := []tea.Cmd{last}
	enough := time.After(most)
	late := false
	for _, c := range got {
		if !late {
			select {
			case msg := <-c:
				_, cmd := m.update(msg)
				then = append(then, cmd)
				continue
			case <-enough:
				late = true
			}
		}
		then = append(then, func() tea.Msg { return <-c })
	}
	return tea.Batch(then...)
}

func clockTick() tea.Cmd {
	now := time.Now()
	return tea.Tick(now.Truncate(time.Second).Add(time.Second).Sub(now), func(t time.Time) tea.Msg { return clockMsg(t) })
}

func (m *Model) refreshEvery() time.Duration {
	d := time.Duration(m.env.Config.RefreshSeconds * float64(time.Second))
	if m.blurred {
		return max(d, 10*time.Second)
	}
	return d
}

// beatEvery is how much time a column of a live chart is.
func (m *Model) beatEvery() time.Duration {
	return time.Duration(m.env.Config.RefreshSeconds * float64(time.Second))
}

// beat is how long until everything that's live is read next. It's the same
// moment for all of it, so the screen changes once and not bit by bit.
func (m *Model) beat() time.Duration {
	every := m.refreshEvery()
	now := time.Now()
	wait := now.Truncate(every).Add(every).Sub(now)
	if wait < every/4 {
		wait += every // it has only just been read
	}
	return wait
}

// warmEvery is how often what isn't on the screen is read, so that a page
// is full and current when it's opened, instead of filling in then. Both
// what processes and what containers use is cheap to read.
const warmEvery = 5 * time.Second

// nextReading is how long until something that's on the screen, or isn't,
// is read again.
func (m *Model) nextReading(shown bool) time.Duration {
	if shown {
		return m.beat()
	}
	return max(warmEvery, m.refreshEvery())
}

// settled is how long the server's own use is watched before it's shown.
const settled = 50 * time.Millisecond

// firstGap is between the first two readings of something that needs two.
const firstGap = 300 * time.Millisecond

func (m *Model) sampleInstant() tea.Cmd {
	c := m.collector
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return initialSampleMsg(c.CollectInstant(ctx))
	}
}

func (m *Model) sampleNow() tea.Cmd {
	c, started := m.collector, m.started
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Not right after the reading the collector started with: what was
		// used in a few milliseconds says little.
		time.Sleep(time.Until(started.Add(settled)))
		return sampleMsg(c.Collect(ctx))
	}
}

func (m *Model) sampleLater() tea.Cmd {
	m.sampleGen++
	gen := m.sampleGen
	return tea.Tick(m.beat(), func(time.Time) tea.Msg {
		return sampleDueMsg(gen)
	})
}

func startAdmin() tea.Cmd {
	return func() tea.Msg {
		client, err := priv.Start(context.Background())
		return adminMsg{client: client, err: err}
	}
}

// gather runs the health checks' slow readings now.
func (m *Model) gather() tea.Cmd {
	if m.gathering {
		return nil
	}
	m.gathering = true
	admin, adminErr := m.admin, m.adminErr
	// What's on the server comes first, so the pages fill in at once; the
	// images and the sites, which wait on Docker and the network, follow
	// in a second step (checkOnline).
	return tea.Batch(func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		return factsMsg(facts.DefaultGatherer.GatherDomains(ctx, admin, adminErr, "", facts.DomainAll&^facts.DomainImages))
	}, m.readWatcher())
}

// checkOnline is the checks' second step: which images the containers
// run and whether newer ones are out, and a visit to every site.
func (m *Model) checkOnline() tea.Cmd {
	if m.checkingOnline {
		return nil
	}
	m.checkingOnline = true
	admin, adminErr, cfg, tunnels := m.admin, m.adminErr, m.env.Config, m.facts.Tunnels
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		f := facts.DefaultGatherer.GatherDomains(ctx, admin, adminErr, "", facts.DomainImages)
		f.Tunnels = tunnels
		f.CheckOnline(ctx, cfg)
		return onlineMsg(f)
	}
}

func (m *Model) scheduleFacts() tea.Cmd {
	at := time.Now().Add(time.Duration(m.env.Config.CheckSeconds) * time.Second)
	m.nextFacts = at
	return tea.Tick(time.Until(at), func(time.Time) tea.Msg { return factsDueMsg(at) })
}

func (m *Model) checkUpdate() tea.Cmd {
	if m.env.Dev {
		return nil
	}
	env := m.env
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if latest, newer := update.Daily(ctx, env.Paths.MetaFile(), env.Version); newer {
			return updateFoundMsg(latest)
		}
		return nil
	}
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.made = nil
	waited := m.motion.waiting
	m.motion.still = !m.env.Config.Motion || m.blurred
	if m.motion.before(msg, m.refreshEvery()) {
		if !m.motion.again {
			// Until it's drawn nothing changes.
			m.made = map[madeKey]any{}
			m.syncLists()
		}
		return m, m.motion.next()
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg:
		m.bar.touched = true
		if waited {
			m.syncLists()
		}
	}
	model, cmd := m.update(msg)
	m.uncovered()
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg:
	default:
		if m.motion.waiting {
			break // once for all that comes in, with the frame
		}
		// Whatever came in may have changed what the page lists, and so may
		// another width, which can take more tiles: the selection stays on
		// the same item, not the same place.
		m.syncLists()
	}
	if older := m.olderLogs(); older != nil {
		cmd = tea.Batch(cmd, older)
	}
	if frame := m.motion.next(); frame != nil {
		cmd = tea.Batch(cmd, frame)
	}
	return model, cmd
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		for i := range m.lists {
			m.lists[i].follow = true
		}
		return m, nil

	case tea.ColorProfileMsg:
		if m.painter != nil {
			m.painter.Colors(msg.Profile)
		}
		return m, nil

	case tea.ModeReportMsg:
		if m.painter != nil && msg.Mode == ansi.ModeSynchronizedOutput && msg.Value == ansi.ModeReset {
			m.painter.Synced() // it can, and it's off
		}
		return m, nil

	case tea.BlurMsg:
		m.blurred = true
		return m, nil

	case tea.FocusMsg:
		was := m.blurred
		m.blurred = false
		if was {
			m.sampleGen++
			return m, m.sampleNow()
		}
		return m, nil

	case sampleDueMsg:
		if int(msg) == m.sampleGen {
			return m, m.sampleNow()
		}
		return m, nil

	case clockMsg:
		m.now = time.Time(msg)
		return m, tea.Batch(clockTick(), m.bar.hideLater())

	case initialSampleMsg:
		if !m.haveSnap {
			s := metrics.Snapshot(msg)
			// Seed initial display rates from the newest recorded sample if
			// recent so frame 1 shows realistic figures before the 50 ms live
			// sample arrives.
			if n := len(m.hist.samples); n > 0 {
				if last := m.hist.samples[n-1]; time.Since(last.At) < 5*time.Minute {
					s.CPU = last.CPU
					s.Net.RxRate, s.Net.TxRate, s.Net.Ready = last.Rx, last.Tx, true
					if len(last.IO) == 2 {
						s.IO.ReadRate, s.IO.WriteRate, s.IO.Ready = last.IO[0], last.IO[1], true
					}
				}
			}
			m.snap, m.haveSnap = s, true
			m.evaluate()
		}
		return m, nil

	case sampleMsg:
		s := metrics.Snapshot(msg)
		m.snap, m.haveSnap = s, true
		n := m.beats.pass(time.Now(), m.beatEvery())
		m.cpu.add(s.CPU, n)
		m.mem.add(s.Mem.Percent, n)
		m.swap.add(s.Swap.Percent, n)
		if s.Net.Ready {
			m.rx.add(s.Net.RxRate, n)
			m.tx.add(s.Net.TxRate, n)
		}
		if s.IO.Ready {
			m.rd.add(s.IO.ReadRate, n)
			m.wr.add(s.IO.WriteRate, n)
		}
		m.evaluate()
		return m, m.sampleLater()

	case adminMsg:
		if m.admin != nil {
			m.admin.Close()
		}
		m.admin, m.adminErr = msg.client, msg.err
		if msg.err == nil && m.haveFacts && !m.oldFacts {
			m.setFlash("Admin access unlocked", flashOK, 3*time.Second)
		}
		m.gathering = false
		if msg.err == nil {
			// What was locked until now is read again.
			m.cron = cronState{tab: m.cron.tab}
			if m.bk.err != "" {
				m.bk = backupsState{}
			}
			if m.clean.err != "" {
				m.clean = cleanState{}
			}
		}
		var disk, left tea.Cmd
		if _, ok := m.du["/"]; !ok && msg.err == nil {
			disk = m.loadDu("/") // never measured: it takes a while
		}
		if msg.err == nil {
			left = m.loadLeft()
		}
		return m, tea.Batch(left, m.gather(), m.tabPoll(), m.pollDocker(), m.loadCron(), m.loadBackups(false), m.fetchLogs(), disk)

	case factsDueMsg:
		if time.Time(msg).Equal(m.nextFacts) {
			if m.admin != nil && !m.admin.Alive() {
				m.admin, m.adminErr = nil, priv.ErrHelperGone
			}
			return m, m.gather()
		}
		return m, nil

	case watcherMsg:
		m.watcherUpdated(msg)
		return m, nil

	case factsMsg:
		// The second step's findings stay until it brings new ones, so
		// nothing goes missing in between.
		was := m.facts
		m.facts, m.haveFacts, m.gathering = facts.Facts(msg), true, false
		m.facts.Images, m.facts.Sites, m.facts.ImageChecks = was.Images, was.Sites, was.ImageChecks
		m.evaluate()
		online := m.checkOnline()
		if m.asked != nil {
			if online != nil {
				m.askedOnline = true
			} else if !m.askedOnline {
				m.onlineAgain = true
			}
		}
		// The tabs that read files rather than poll keep up with the checks.
		var again tea.Cmd
		if m.tab == tabAgents || m.tab == tabNow || m.tab == tabSettings {
			again = m.tabPoll()
		}
		return m, tea.Batch(m.scheduleFacts(), again, m.spendPoll(), online)

	case onlineMsg:
		m.checkingOnline = false
		f := facts.Facts(msg)
		m.facts.Images, m.facts.Sites, m.facts.ImageChecks = f.Images, f.Sites, f.ImageChecks
		m.skipLeft()
		m.freshFacts()
		m.evaluate()
		// A check you asked for says what it found once all of it is in:
		// an online pass from before you asked goes again first.
		var said tea.Cmd
		switch {
		case m.asked != nil && m.askedOnline:
			said = m.sayChecked(m.asked)
			m.asked, m.askedOnline = nil, false
		case m.asked != nil && m.onlineAgain:
			m.onlineAgain, m.askedOnline = false, true
			said = m.checkOnline()
		}
		return m, tea.Batch(said, m.saveLastSeen())

	case histMsg:
		m.histUpdated(msg)
		return m, nil
	case duMsg:
		m.duUpdated(msg)
		if m.tab == tabStorage {
			// Then inside the biggest folders it found, and inside the one
			// folder that holds nearly all of one; what's measured
			// already isn't measured again.
			return m, m.storagePoll()
		}
		return m, nil
	case cleanMsg:
		m.cleanUpdated(msg)
		return m, nil
	case cronMsg:
		m.cronUpdated(msg)
		return m, nil
	case backupsMsg:
		m.backupsUpdated(msg)
		m.evaluate()
		return m, nil
	case tailMsg:
		m.tailRead(msg)
		return m, nil
	case netMsg:
		m.netUpdated(msg)
		return m, nil
	case agentsMsg:
		return m, m.agentsUpdated(msg)
	case agentsDueMsg:
		if int(msg) == m.agents.gen && m.tab == tabAgents {
			return m, m.agentsPoll(false)
		}
		return m, nil
	case limitsMsg:
		m.limitsUpdated(msg)
		return m, nil
	case spendMsg:
		m.agents.asking = false
		m.agents.services, m.agents.servicesAt = []agents.Service(msg), time.Now()
		m.evaluate()
		return m, nil
	case copyDoneMsg:
		return m, m.copyDone(msg)
	case appSizeMsg:
		m.appMeasured(msg)
		return m, nil
	case dockerMsg:
		return m, m.dockerUpdated(msg)

	case dockerDueMsg:
		if int(msg) == m.dock.gen {
			return m, m.pollContainers()
		}
		return m, nil

	case statsMsg:
		return m, m.statsUpdated(msg)

	case statsDueMsg:
		if int(msg) == m.dock.statsGen {
			if !m.wantsDocker() {
				return m, m.pollStats()
			}
			return m, tea.Batch(m.pollStats(), m.pollDF())
		}
		return m, nil

	case dfMsg:
		m.dfUpdated(msg)
		return m, nil

	case preflightMsg:
		st := preflightState{p: msg.p}
		if msg.err != nil {
			st.err = msg.err.Error()
		}
		m.dock.preflight[msg.project] = st
		return m, nil

	case servicesMsg:
		return m, m.servicesUpdated(msg)

	case servicesDueMsg:
		if int(msg) == m.svc.gen {
			return m, m.pollServices()
		}
		return m, nil

	case usesMsg:
		return m, m.usesUpdated(msg)

	case usesDueMsg:
		if int(msg) == m.svc.useGen && m.wantsServices() {
			return m, m.pollUses()
		}
		return m, nil

	case procsMsg:
		return m, m.procsUpdated(msg)

	case procsDueMsg:
		if int(msg) == m.procs.gen {
			return m, m.pollProcs()
		}
		return m, nil

	case logsMsg:
		return m, m.logsUpdated(msg)

	case logsDueMsg:
		if m.tab == tabLogs && int(msg) == m.logs.gen {
			return m, m.fetchLogs()
		}
		return m, nil

	case shellDoneMsg:
		if msg.action != "" {
			e := audit.Entry{Action: msg.action, Args: msg.args, Result: "ok"}
			if msg.err != nil {
				e.Result, e.Error = "failed", msg.err.Error()
			}
			_ = audit.Log(m.env.Paths.AuditLog(), e)
		}
		if msg.err != nil {
			return m, m.setFlash("Shell in "+msg.container+" ended: "+msg.err.Error(), flashError, 6*time.Second)
		}
		return m, nil

	case versionCheckedMsg:
		return m, m.versionChecked(msg)

	case updateFoundMsg:
		m.updateVersion = string(msg)
		m.evaluate()
		return m, nil

	case fixDoneMsg:
		return m, m.fixDone(msg)

	case jobDoneMsg:
		return m, m.jobDone(msg.j)

	case speedTickMsg:
		return m, m.tickSpeed()

	case jobTickMsg:
		return m, m.tickJobs()

	case leftMsg:
		return m, m.takeLeft(msg)

	case unlockDoneMsg:
		if msg.err != nil {
			return m, m.setFlash("Not unlocked: "+msg.err.Error(), flashError, 5*time.Second)
		}
		return m, startAdmin()

	case selfUpdatedMsg:
		if msg.err != nil {
			return m, m.setFlash("Update didn't finish: "+msg.err.Error(), flashError, 8*time.Second)
		}
		m.Reexec = true
		return m, m.leave()

	case countdownMsg:
		return m, m.countdownTick(int(msg))

	case flashExpiredMsg:
		if int(msg) == m.flash.id {
			m.flash = flash{}
		}
		return m, nil

	case tea.KeyPressMsg:
		return m, m.handleKey(msg)

	case tea.MouseMsg:
		return m, m.handleMouse(msg)
	}
	// Anything else may be for the text field: pastes, cursor blinks.
	if m.find != nil {
		var cmd tea.Cmd
		m.find.input, cmd = m.find.input.Update(msg)
		return m, cmd
	}
	if m.tab == tabLogs && m.logs.typing {
		var cmd tea.Cmd
		m.logs.input, cmd = m.logs.input.Update(msg)
		return m, cmd
	}
	if m.modal != nil && m.modal.stage == stageInput {
		var cmd tea.Cmd
		m.modal.input, cmd = m.modal.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

// evaluate reruns the checklist, keeping the same items selected.
func (m *Model) evaluate() {
	m.results = health.Evaluate(m.healthReadings())
	m.syncLists()
}

// healthReadings are what the checklist is made from.
func (m *Model) healthReadings() health.Readings {
	return health.Readings{
		Snap: m.snap, HaveSnap: m.haveSnap,
		Facts: m.facts, HaveFacts: m.haveFacts,
		Thresholds:  m.env.Config.Thresholds,
		Sites:       m.env.Config.Sites,
		PublicPorts: m.env.Config.Docker.PublicPorts,
		Update:      m.updateVersion,
		Watcher:     m.watcher, HaveWatcher: m.haveWatcher,
		Nightly: health.Nightly{
			Apps:    m.env.Config.Backup.Nightly,
			At:      m.env.Config.Backup.At,
			Every:   m.env.Config.Backup.EveryDays,
			Runs:    m.watcher.Backups,
			Running: m.watcher.Running(m.now),
		},
		HaveNightly: m.haveWatcher,
		Updates:     m.appUpdates(),
		Saved:       health.Saved{Last: priv.LastOf(m.bk.b.List), Skip: m.env.Config.Backup.Skip, Keep: m.env.Config.Backup.Keep},
		HaveSaved:   !m.bk.at.IsZero() && m.bk.err == "",
		Spending:    m.spending(),
	}
}

func (m *Model) setFlash(text string, kind flashKind, d time.Duration) tea.Cmd {
	id := m.flash.id + 1
	m.flash = flash{text: text, kind: kind, id: id, until: time.Now().Add(d)}
	return tea.Tick(d, func(time.Time) tea.Msg { return flashExpiredMsg(id) })
}
