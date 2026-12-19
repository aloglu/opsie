// Package tui is opsie's terminal interface.
package tui

import (
	"context"
	"encoding/json"
	"image/color"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/config"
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

// Model is the dashboard.
type Model struct {
	env *app.Env
	th  theme
	// ground is the terminal's background as it answered, dark or light.
	ground ground
	// bg is the background itself, when it answered.
	bg color.Color
	// du and clean are disk measurements, made when asked for.
	du    map[string]duEntry
	clean cleanState
	// hist is what the background checks recorded.
	hist histState
	// cron is what the crontabs hold, read with the System page.
	cron cronState
	// bk is what's in the backup folder.
	bk backupsState
	// appSizes is how much each app has to back up, by project.
	appSizes map[string]appSize
	// move is the last run of Back up everything or Restore from backups.
	mv *moveState
	// audit is the action log, as last read.
	audit auditCache
	// net is the interfaces and speed tests; agents the AI agents' usage.
	net    netState
	agents agentsState

	width, height int
	now           time.Time

	collector *metrics.Collector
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
	adminErr  error

	results []health.Result

	watcher     health.Watcher
	haveWatcher bool
	history     []watch.Event

	tab   tabID
	lists [tabCount]list
	// grow is how many rows the charts gain when the screen has height
	// to spare.
	grow int
	// moment is the time the first page shows in a design, or zero for now.
	moment time.Time
	// menu is set while a phone's menu is open in a design, and menuPage is
	// the page selected in it.
	menu     bool
	menuPage string
	// pad is how many more rows a card's charts take to match a taller
	// card beside it.
	pad int

	dock  dockerState
	svc   svcState
	procs procState
	logs  *logView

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

	hits []hit
	// spots are where the page's items were drawn, in page coordinates,
	// for moving between columns.
	spots []hit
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
		now:       time.Now(),
		collector: metrics.NewCollector(),
	}
	useThemes(env)
	m.applyTheme()
	m.loadSnoozes()
	for i := range m.lists {
		m.lists[i].follow = true
	}
	if name := env.Config.Design; !slices.Contains(designNames(), name) {
		m.setFlash("There's no design called "+name+", so this is "+classic, flashWarn, 8*time.Second)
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
	clockMsg    time.Time
	sampleMsg   metrics.Snapshot
	factsDueMsg time.Time
	factsMsg    facts.Facts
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
	return tea.Batch(
		m.loadLastSeen(),
		tea.RequestBackgroundColor,
		m.sampleNow(),
		startAdmin(),
		clockTick(),
		m.checkUpdate(),
		m.loadHistory(),
	)
}

func clockTick() tea.Cmd {
	now := time.Now()
	return tea.Tick(now.Truncate(time.Second).Add(time.Second).Sub(now), func(t time.Time) tea.Msg { return clockMsg(t) })
}

func (m *Model) refreshEvery() time.Duration {
	return time.Duration(m.env.Config.RefreshSeconds * float64(time.Second))
}

func (m *Model) sampleNow() tea.Cmd {
	c := m.collector
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return sampleMsg(c.Collect(ctx))
	}
}

func (m *Model) sampleLater() tea.Cmd {
	c := m.collector
	return tea.Tick(m.refreshEvery(), func(time.Time) tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return sampleMsg(c.Collect(ctx))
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
	model, cmd := m.update(msg)
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg, tea.WindowSizeMsg:
	default:
		// Whatever came in may have changed what the page lists: the
		// selection stays on the same item, not the same place.
		if m.lists[m.tab].moved {
			m.syncLists()
		}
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

	case tea.BackgroundColorMsg:
		m.ground = groundLight
		if msg.IsDark() {
			m.ground = groundDark
		}
		m.bg = msg.Color
		m.applyTheme()
		return m, nil

	case clockMsg:
		m.now = time.Time(msg)
		return m, clockTick()

	case sampleMsg:
		s := metrics.Snapshot(msg)
		m.snap, m.haveSnap = s, true
		m.cpu.push(s.CPU)
		m.mem.push(s.Mem.Percent)
		m.swap.push(s.Swap.Percent)
		if s.Net.Ready {
			m.rx.push(s.Net.RxRate)
			m.tx.push(s.Net.TxRate)
		}
		if s.IO.Ready {
			m.rd.push(s.IO.ReadRate)
			m.wr.push(s.IO.WriteRate)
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
		return m, tea.Batch(m.gather(), m.tabPoll())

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
		if m.tab == tabAgents || m.tab == tabNetwork || m.tab == tabNow {
			again = m.tabPoll()
		}
		return m, tea.Batch(m.scheduleFacts(), again, m.spendPoll(), online)

	case onlineMsg:
		m.checkingOnline = false
		f := facts.Facts(msg)
		m.facts.Images, m.facts.Sites, m.facts.ImageChecks = f.Images, f.Sites, f.ImageChecks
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
		return m, nil
	case netMsg:
		m.netUpdated(msg)
		return m, nil
	case speedMsg:
		return m, m.speedDone(msg)
	case agentsMsg:
		m.agentsUpdated(msg)
		m.evaluate()
		return m, nil
	case copyDoneMsg:
		return m, m.copyDone(msg)
	case appSizeMsg:
		m.appMeasured(msg)
		return m, nil
	case moveDoneMsg:
		return m, m.moveDone(msg)
	case dockerMsg:
		return m, m.dockerUpdated(msg)

	case dockerDueMsg:
		if int(msg) == m.dock.gen && m.tab == tabApps {
			return m, m.pollDocker()
		}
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
		if int(msg) == m.svc.gen && m.wantsServices() {
			return m, m.pollServices()
		}
		return m, nil

	case procsMsg:
		return m, m.procsUpdated(msg)

	case procsDueMsg:
		if int(msg) == m.procs.gen && m.tab == tabSystem {
			return m, m.pollProcs()
		}
		return m, nil

	case logsMsg:
		return m, m.logsUpdated(msg)

	case logsDueMsg:
		if m.logs != nil && int(msg) == m.logs.gen {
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

	case jobTickMsg:
		return m, m.tickJobs()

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
		return m, m.quit()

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
	if m.modal != nil && m.modal.stage == stageInput {
		var cmd tea.Cmd
		m.modal.input, cmd = m.modal.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

// evaluate reruns the checklist, keeping the same items selected.
func (m *Model) evaluate() {
	m.results = health.Evaluate(health.Readings{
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
		Spending:    m.spending(),
	})
	m.syncLists()
}

func (m *Model) setFlash(text string, kind flashKind, d time.Duration) tea.Cmd {
	id := m.flash.id + 1
	m.flash = flash{text: text, kind: kind, id: id, until: time.Now().Add(d)}
	return tea.Tick(d, func(time.Time) tea.Msg { return flashExpiredMsg(id) })
}

func (m *Model) quit() tea.Cmd {
	if m.admin != nil {
		m.admin.Close()
	}
	return tea.Quit
}

// applyTheme picks the colors from the settings.
func (m *Model) applyTheme() {
	g, bg := groundFor(m.env.Config, m.ground), m.bg
	if g != m.ground {
		bg = nil // the settings know better than the terminal
	}
	m.th = themeNamed(m.env.Config.Theme, g).over(bg, g)
	m.th.flat = !m.env.Config.Charts.Levels
}

// groundFor is g, unless the settings say which ground it is.
func groundFor(cfg config.Config, g ground) ground {
	switch cfg.Background {
	case "dark":
		return groundDark
	case "light":
		return groundLight
	}
	return g
}

// themeOn is the settings' theme for a ground.
func themeOn(cfg config.Config, g ground) theme {
	g = groundFor(cfg, g)
	t := themeNamed(cfg.Theme, g).over(nil, g)
	t.flat = !cfg.Charts.Levels
	return t
}

// themeFor is the theme for output that can't ask the terminal about its
// background, like the login summary.
func themeFor(cfg config.Config) theme { return themeOn(cfg, groundUnknown) }
