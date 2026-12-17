package tui

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/aloglu/opsie/internal/backup"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
)

type stage int

const (
	stageView stage = iota
	stageConfirm
	stageCountdown
	stageRunning
	stageInput
)

// modal is the detail view of one item. key says what it shows
// ("result:<id>", "ctr:<name>", "proj:<name>", "prune"); its content is
// rebuilt from current data on every frame, so it stays live.
type modal struct {
	key     string
	stage   stage
	focus   int
	fix     health.Fix
	count   int
	countID int
	started time.Time
	err     string
	scroll  int
	// input is the field for a fix that asks for a value.
	input textinput.Model
	// direct modals went straight to their one action, so backing out of
	// it closes them.
	direct bool
	// prev is the modal this one was opened from, which closing it goes
	// back to.
	prev *modal
	// spots is where each button was drawn, and rows how many rows they
	// took, so up and down can move between rows.
	spots []btnSpot
	rows  int
	// shown is the stage last drawn, to notice arriving at a new one.
	shown stage
	drawn bool
	// was is the button that was chosen then, to notice a new choice.
	was int
}

// detail is a modal's content, wrapped for a width.
type detail struct {
	title    string
	headline string
	body     []string
	fixes    []health.Fix
	// links are rows under the body that open something else, under the
	// heading linksTitle.
	links      []link
	linksTitle string
	// after is what comes under the links.
	after []string
}

// link is a row of a detail view that opens another one.
type link struct{ line, key string }

// detailBuilder lays out a detail's body: paragraphs get a blank line
// before them, rows of facts don't.
type detailBuilder struct {
	t     theme
	inner int
	body  []string
	para  bool
}

// links is how wide a link's line is: the rest of the row is its ›.
func (b *detailBuilder) links() int { return b.inner - 2 }

func (b *detailBuilder) text(s string, style lipgloss.Style) {
	if len(b.body) > 0 {
		b.body = append(b.body, "")
	}
	for _, line := range wrap(s, b.inner) {
		b.body = append(b.body, style.Render(line))
	}
	b.para = true
}

// kv adds a label and value; long values wrap under themselves.
func (b *detailBuilder) kv(k, v string) {
	if b.para || len(b.body) == 0 {
		if len(b.body) > 0 {
			b.body = append(b.body, "")
		}
		b.para = false
	}
	const keyW = 12
	lines := wrap(v, b.inner-keyW)
	for i, line := range lines {
		label := ""
		if i == 0 {
			label = k
		}
		b.body = append(b.body, b.t.subtle.Render(fit(label, keyW-1))+" "+line)
	}
}

// row adds a line of its own, wrapped with a hanging indent.
// line adds a line that's already laid out to the full width.
func (b *detailBuilder) line(s string) {
	if b.para {
		b.body = append(b.body, "")
		b.para = false
	}
	b.body = append(b.body, fit(s, b.inner))
}

func (b *detailBuilder) row(s string) {
	if b.para {
		b.body = append(b.body, "")
		b.para = false
	}
	for i, line := range wrap(s, b.inner-2) {
		if i > 0 {
			line = "  " + line
		}
		b.body = append(b.body, line)
	}
}

func headline(t theme, s health.Status, word, summary string) string {
	out := t.statusIcon(s) + " " + lipgloss.NewStyle().Foreground(t.statusColor(s)).Bold(true).Render(word)
	if summary != "" {
		out += t.subtle.Render(" · " + summary)
	}
	return out
}

func statusWord(s health.Status) string {
	switch s {
	case health.Crit:
		return "problem"
	case health.Warn:
		return "warning"
	case health.Unknown:
		return "unknown"
	case health.Info:
		return "info"
	}
	return "ok"
}

// detailFor is a detail view's content, with the jobs done to it at the
// top.
func (m *Model) detailFor(key string, inner int) detail {
	return m.withJobs(key, m.detailOf(key, inner), inner)
}

func (m *Model) detailOf(key string, inner int) detail {
	b := &detailBuilder{t: m.th, inner: inner}
	switch {
	case strings.HasPrefix(key, "run:"):
		return m.runDetail(strings.TrimPrefix(key, "run:"), b)
	case strings.HasPrefix(key, "result:"):
		return m.resultDetail(strings.TrimPrefix(key, "result:"), b)
	case strings.HasPrefix(key, "ctr:"):
		return m.containerDetail(strings.TrimPrefix(key, "ctr:"), b)
	case strings.HasPrefix(key, "proj:"):
		return m.projectDetail(strings.TrimPrefix(key, "proj:"), b)
	case key == "events":
		return m.eventsDetail(b)
	case key == "power" || key == "reboot":
		return m.powerDetail(b)
	case key == "clock":
		return m.clockDetail(b)
	case key == "stale:all":
		return m.restartAllDetail(b)
	case key == "attention":
		return m.attentionDetail(b)
	case key == "fine":
		return m.fineDetail(b)
	case key == "prune" || strings.HasPrefix(key, "prune:"):
		return m.pruneDetail(b)
	case key == "history:net":
		return m.netHistoryDetail(b)
	case key == "history:io":
		return m.ioHistoryDetail(b)
	case strings.HasPrefix(key, "du:"):
		return m.duDetail(strings.TrimPrefix(key, "du:"), b)
	case key == "clean" || strings.HasPrefix(key, "clean:"):
		return m.cleanDetail(b)
	case strings.HasPrefix(key, "vol:"):
		return m.volumeDetail(strings.TrimPrefix(key, "vol:"), b)
	case key == "speedtest":
		return m.speedDetail(b)
	case key == "do:speedtest":
		return detail{title: "Speed test", fixes: []health.Fix{{Label: "Run a speed test", Special: "speedtest:run"}}}
	case strings.HasPrefix(key, "service:"):
		return m.serviceDetail(strings.TrimPrefix(key, "service:"), b)
	case strings.HasPrefix(key, "agent:"):
		return m.agentDetail(strings.TrimPrefix(key, "agent:"), b)
	case strings.HasPrefix(key, "tokens:"):
		return m.agentDetail(strings.TrimPrefix(key, "tokens:"), b)
	case strings.HasPrefix(key, "site:"):
		return m.siteDetail(strings.TrimPrefix(key, "site:"), b)
	case strings.HasPrefix(key, "my:"):
		return m.settingDetail(strings.TrimPrefix(key, "my:"), b)
	case strings.HasPrefix(key, "set:"):
		return m.settingDetail(strings.TrimPrefix(key, "set:"), b)
	case strings.HasPrefix(key, "tunnel:"):
		return m.tunnelDetail(strings.TrimPrefix(key, "tunnel:"), b)
	case strings.HasPrefix(key, "route:"):
		return m.routeDetail(key, b)
	case strings.HasPrefix(key, "app:"):
		return m.appDetail(strings.TrimPrefix(key, "app:"), b)
	case strings.HasPrefix(key, "unit:"):
		return m.unitDetail(strings.TrimPrefix(key, "unit:"), b)
	case strings.HasPrefix(key, "timer:"):
		return m.timerDetail(strings.TrimPrefix(key, "timer:"), b)
	case strings.HasPrefix(key, "backup:"):
		return m.backupDetail(strings.TrimPrefix(key, "backup:"), b)
	case strings.HasPrefix(key, "bfile:"):
		return m.backupFileDetail(strings.TrimPrefix(key, "bfile:"), b)
	case key == "audit":
		return m.auditDetail(b)
	case key == "restoreall":
		return m.restoreAllDetail(b)
	case key == "backupkey":
		return m.backupKeyDetail(b)
	case strings.HasPrefix(key, "cron:"):
		return m.cronDetail(strings.TrimPrefix(key, "cron:"), b)
	case strings.HasPrefix(key, "pid:"):
		return m.procDetail(strings.TrimPrefix(key, "pid:"), b)
	}
	if d, ok := m.securityDetail(key, b); ok {
		return d
	}
	if d, ok := m.updatesDetail(key, b); ok {
		return d
	}
	return detail{title: "Gone", body: []string{m.th.subtle.Render("This item isn't there anymore.")}}
}

func (m *Model) resultDetail(id string, b *detailBuilder) detail {
	for _, r := range m.results {
		if r.ID != id {
			continue
		}
		// The restart and the clock open as themselves, wherever they're
		// opened from, with what can be done about them.
		if id == "reboot" || id == "clock" {
			var d detail
			if id == "clock" {
				d = m.clockDetail(b)
			} else {
				d = m.powerDetail(b)
			}
			if m.snoozed(r) {
				d.fixes = append(d.fixes, health.Fix{Label: "Show it again", Special: "unsnooze:" + r.ID})
			} else if r.Status == health.Warn {
				d.fixes = append(d.fixes, health.Fix{Label: "Tomorrow", Special: "snooze:" + r.ID})
			}
			return d
		}
		for _, p := range r.Detail {
			b.text(p, lipgloss.NewStyle())
		}
		if r.ID == "watcher" {
			m.historyLines(b)
		}
		if r.ID == "memory" {
			if lines := m.memParts(b.inner); len(lines) > 0 {
				b.body = append(append(b.body, ""), lines...)
				b.para = true
			}
		}
		fixes := r.Fixes
		if kind := historyKind("result:" + r.ID); kind != "" {
			fixes = append(fixes[:len(fixes):len(fixes)], m.historyCharts(kind, b)...)
		}
		if m.snoozed(r) {
			b.text("You put this off until "+m.snooze.until(r.ID).Local().Format("Mon 15:04")+". It comes back sooner if it turns into a problem.", m.th.subtle)
			fixes = append(fixes[:len(fixes):len(fixes)], health.Fix{Label: "Show it again", Special: "unsnooze:" + r.ID})
		} else if r.Status == health.Warn {
			fixes = append(fixes[:len(fixes):len(fixes)], health.Fix{Label: "Tomorrow", Special: "snooze:" + r.ID})
		}
		return detail{title: r.Title, headline: headline(m.th, r.Status, statusWord(r.Status), r.Summary), body: b.body, fixes: fixes}
	}
	b.text("Fine now.", m.th.subtle)
	return detail{title: "All clear", headline: headline(m.th, health.OK, "ok", ""), body: b.body}
}

// modalOpened starts anything the new modal needs, like fresh numbers.
func (m *Model) modalOpened() tea.Cmd {
	if m.modal == nil {
		return nil
	}
	if historyKind(m.modal.key) != "" {
		return m.loadHistory()
	}
	return m.loadFor(m.modal.key)
}

// loadFor starts reading what a detail view shows.
func (m *Model) loadFor(k string) tea.Cmd {
	switch {
	case strings.HasPrefix(k, "proj:"):
		return tea.Batch(m.pollDocker(), m.preflight(strings.TrimPrefix(k, "proj:")))
	case strings.HasPrefix(k, "ctr:"), k == "prune", strings.HasPrefix(k, "prune:"), strings.HasPrefix(k, "app:"):
		return m.pollDocker()
	case strings.HasPrefix(k, "unit:"), strings.HasPrefix(k, "timer:"), strings.HasPrefix(k, "cron:"):
		return m.pollServices()
	case k == "clock" || k == "result:clock":
		// The time zones are read now, so typing one doesn't wait for them.
		return func() tea.Msg { zones(); return nil }
	case strings.HasPrefix(k, "du:"):
		return m.loadDu(strings.TrimPrefix(k, "du:"))
	case k == "clean" || strings.HasPrefix(k, "clean:"):
		return m.loadClean()
	case strings.HasPrefix(k, "backup:"):
		return tea.Batch(m.loadBackups(false), m.pollDocker(), m.measureApp(strings.TrimPrefix(k, "backup:")))
	case strings.HasPrefix(k, "bfile:"), k == "restoreall", k == "set:restoreall", k == "set:packall":
		return tea.Batch(m.loadBackups(false), m.pollDocker())
	}
	return nil
}

type button struct {
	label string
	// key is the letter that presses it, or "".
	key    string
	danger bool
	// calm is a button that asks first but isn't drawn as a danger.
	calm  bool
	press func(m *Model) tea.Cmd
	// letter is what its letter does, when that's not the same as pressing
	// it: an action that changes the server asks first when it's chosen
	// with one key, wherever that key is pressed.
	letter func(m *Model) tea.Cmd
	// line is how it's drawn when it's a row of its own, not a button.
	line string
}

// closeModal goes back to where the open detail view came from.
func (m *Model) closeModal() {
	if m.modal != nil {
		m.modal = m.modal.prev
	}
}

// openLink opens a detail view from the one that's open.
func (m *Model) openLink(key string) tea.Cmd {
	m.modal = &modal{key: key, prev: m.modal}
	return m.modalOpened()
}

func (m *Model) buttons() []button {
	if m.modal == nil {
		return nil
	}
	return m.buttonsOf(m.modal)
}

func (m *Model) buttonsOf(d *modal) []button {
	back := func(m *Model) tea.Cmd { m.leaveStage(); return nil }
	switch d.stage {
	case stageView:
		content := m.detailFor(d.key, 40)
		var out []button
		keys := letters(content.fixes)
		// Closing is the ✕ at the top, esc, or a tap beside the view, so
		// every button does something.
		for i, f := range content.fixes {
			b := button{label: f.Label, key: keys[i], danger: f.Danger, calm: isUpdate(f), press: func(m *Model) tea.Cmd { return m.chooseFix(f) }}
			if asked := askFirst(f, content.title); asked.Danger != f.Danger {
				b.letter = func(m *Model) tea.Cmd { return m.chooseFix(asked) }
			}
			out = append(out, b)
		}
		for _, l := range content.links {
			out = append(out, button{label: l.key, line: l.line, press: func(m *Model) tea.Cmd { return m.openLink(l.key) }})
		}
		return out
	case stageConfirm:
		out := []button{
			{label: d.fix.Label, danger: true, calm: isUpdate(d.fix), press: func(m *Model) tea.Cmd { return m.confirmFix() }},
			{label: "Cancel", key: "esc", press: back},
		}
		if alt, ok := m.otherWay(d.fix); ok {
			out = append(out, button{label: alt.Label, press: func(m *Model) tea.Cmd { return m.runFix(alt) }})
		}
		return out
	case stageCountdown:
		return []button{{label: "Cancel", key: "esc", press: back}}
	case stageInput:
		return []button{
			{label: d.fix.Label, press: func(m *Model) tea.Cmd { return m.submitInput() }},
			{label: "Cancel", key: "esc", press: func(m *Model) tea.Cmd { m.leaveInput(); return nil }},
		}
	}
	return nil
}

// leaveStage backs out of confirming: to the detail view, or to the page
// when the action was chosen there.
func (m *Model) leaveStage() {
	if m.modal.direct {
		m.closeModal()
		return
	}
	m.modal.stage, m.modal.focus = stageView, 0
}

// safeButton is the first button that doesn't need a confirmation.
func safeButton(btns []button) int {
	for i, b := range btns {
		if !b.danger {
			return i
		}
	}
	return len(btns) - 1
}

func (m *Model) chooseFix(f health.Fix) tea.Cmd {
	if f.Input != nil {
		in := textinput.New()
		in.Placeholder = f.Input.Placeholder
		in.Prompt = "› "
		in.CharLimit = 16 << 10
		in.SetValue(f.Input.Value)
		if f.Input.Secret {
			in.EchoMode = textinput.EchoPassword
		}
		m.modal.stage, m.modal.fix, m.modal.focus, m.modal.err, m.modal.input = stageInput, f, 0, "", in
		return m.modal.input.Focus()
	}
	if f.Danger {
		// Cancel is focused, so a stray Enter doesn't do anything drastic.
		m.modal.stage, m.modal.fix, m.modal.focus = stageConfirm, f, 1
		return nil
	}
	m.modal.fix = f
	return m.runFix(f)
}

// submitInput checks the typed value and runs the fix with it.
func (m *Model) submitInput() tea.Cmd {
	d := m.modal
	value := strings.TrimSpace(d.input.Value())
	if _, problem := checkInput(d.fix.Input.Kind, value); problem != "" {
		d.err = problem
		return nil
	}
	if d.fix.Input.Kind == "timezone" {
		value, _ = findZone(value, zones())
	}
	f := d.fix
	args := map[string]string{}
	for k, v := range f.Args {
		args[k] = v
	}
	args[f.Input.Arg] = value
	if !f.Input.Secret {
		f.Confirm = strings.ReplaceAll(f.Confirm, "{"+f.Input.Arg+"}", value)
		f.Done = strings.ReplaceAll(f.Done, "{"+f.Input.Arg+"}", value)
	}
	f.Args, f.Input = args, nil
	d.err = ""
	return m.chooseFix(f)
}

// checkInput describes a value as it's typed, or says what's wrong with it.
func checkInput(kind, value string) (note, problem string) {
	if value == "" {
		return "", "Type something first."
	}
	switch kind {
	case "sshdest":
		if !offsite.ValidSSH(value) {
			return "", "Write it as user@host:/folder, like backup@nas.example:/srv/backups/harbor."
		}
		return "", ""
	case "weekly":
		if _, _, _, ok := daemon.ParseWeekly(value); !ok {
			return "", "Write a day and a time, like sun 18:00 or mon 09:30."
		}
		return "", ""
	case "list":
		return human.Plural(len(splitList(value)), "item", "items"), ""
	case "agepub":
		if _, err := backup.ParseRecipient(value); err != nil {
			return "", "That isn't an age public key. It's one word starting with age1; the secret key (AGE-SECRET-KEY-…) stays private."
		}
		return "age public key", ""
	case "agekey":
		ids, err := backup.ParseIdentities(value)
		if err != nil {
			return "", "That isn't an age secret key. It starts with AGE-SECRET-KEY-1."
		}
		return human.Plural(len(ids), "secret key", "secret keys"), ""
	case "key":
		if strings.HasPrefix(value, "-----") || strings.Contains(value, "PRIVATE KEY") {
			return "", "That's a private key. Paste the public one (the .pub file) instead."
		}
		k, ok := priv.ParseKey(value)
		if !ok {
			return "", "That isn't an SSH public key. It's one line starting with ssh-ed25519, ssh-rsa or ecdsa-sha2-, usually from a .pub file."
		}
		note = k.Type + " " + k.Fingerprint
		if k.Comment != "" {
			note += " · " + k.Comment
		}
		return note, ""
	case "ip":
		if net.ParseIP(value) == nil {
			if _, _, err := net.ParseCIDR(value); err != nil {
				return "", "That isn't an IP address or a range like 203.0.113.0/24."
			}
		}
	case "port":
		if !portInputRe.MatchString(strings.ToLower(value)) {
			return "", "Use a port number like 443, or add tcp or udp: 443/tcp, 6000:6010/udp."
		}
	case "url":
		u, err := url.Parse(value)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return "", "Use a full address starting with https://"
		}
		if u.Scheme == "http" {
			return "Not encrypted: anyone along the way can read what's sent.", ""
		}
	case "timezone":
		return checkZone(value)
	case "clock":
		if !priv.ValidClock(value) {
			return "", "Use a time of day like 04:00 or 23:30."
		}
	case "urls":
		for _, one := range splitList(value) {
			if _, problem := checkInput("url", one); problem != "" {
				return "", one + ": " + problem
			}
		}
	case "hours":
		if !config.ValidHours(value) {
			return "", "Use a range like 23:00-08:00."
		}
	case "chat":
		if !chatRe.MatchString(value) {
			return "", "Use the chat's number, like 123456789 or -1001234567890, or @channelname."
		}
	case "loopback":
		if !mcp.IsValidListenAddr(value) {
			return "", "Use 127.0.0.1:7337, unix:/run/opsie-mcp/mcp.sock, or a private interface IP:port."
		}
	case "passphrase":
		if len(value) < mcp.MinSecretLength {
			return "", fmt.Sprintf("Use at least %d characters.", mcp.MinSecretLength)
		}
	}
	if lo, hi, ok := numberRange(kind); ok {
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "", "Use a number."
		}
		if n < lo || n > hi {
			return "", fmt.Sprintf("Use a number from %s to %s.", trimFloat(lo), trimFloat(hi))
		}
	}
	return "", ""
}

var chatRe = regexp.MustCompile(`^(-?\d{1,20}|@[A-Za-z0-9_]{4,64})$`)

// numberRange reads "number:MIN:MAX".
func numberRange(kind string) (lo, hi float64, ok bool) {
	parts := strings.Split(kind, ":")
	if len(parts) != 3 || parts[0] != "number" {
		return 0, 0, false
	}
	lo, err1 := strconv.ParseFloat(parts[1], 64)
	hi, err2 := strconv.ParseFloat(parts[2], 64)
	return lo, hi, err1 == nil && err2 == nil
}

func trimFloat(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

var portInputRe = regexp.MustCompile(`^\d{1,5}(:\d{1,5})?(/(tcp|udp)| (tcp|udp))?$`)

func (m *Model) confirmFix() tea.Cmd {
	d := m.modal
	if d.fix.Countdown > 0 {
		d.stage, d.count, d.focus = stageCountdown, d.fix.Countdown, 0
		d.countID++
		return countdown(d.countID)
	}
	return m.runFix(d.fix)
}

func countdown(id int) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return countdownMsg(id) })
}

func (m *Model) countdownTick(id int) tea.Cmd {
	d := m.modal
	if d == nil || d.stage != stageCountdown || id != d.countID {
		return nil
	}
	d.count--
	if d.count <= 0 {
		return m.runFix(d.fix)
	}
	return countdown(id)
}

func (m *Model) leaveInput() {
	m.modal.err = ""
	m.leaveStage()
}

// inputKey sends typing to the field; only a few keys mean something else.
func (m *Model) inputKey(msg tea.KeyPressMsg) tea.Cmd {
	d := m.modal
	switch msg.String() {
	case "enter":
		if d.focus == 1 {
			m.leaveInput()
			return nil
		}
		return m.submitInput()
	case "esc":
		m.leaveInput()
		return nil
	case "tab", "down":
		d.focus = (d.focus + 1) % 2
		return nil
	case "shift+tab", "up":
		d.focus = (d.focus + 1) % 2
		return nil
	}
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(msg)
	d.err = ""
	return cmd
}

func (m *Model) modalKey(key string) tea.Cmd {
	d := m.modal
	btns := m.buttons()
	// The letters press a button directly, except while confirming: a
	// stray key mustn't go ahead without the Cancel in between.
	if d.stage == stageView && len(key) == 1 {
		for i, b := range btns {
			if b.key == key {
				d.focus = i
				if b.letter != nil {
					return b.letter(m)
				}
				return b.press(m)
			}
		}
	}
	switch key {
	case "esc", "q", "backspace":
		switch d.stage {
		case stageInput:
			m.leaveInput()
		case stageConfirm, stageCountdown:
			m.leaveStage()
		case stageView:
			m.closeModal()
		}
		return nil
	case "tab":
		if len(btns) > 0 {
			d.focus = (d.focus + 1) % len(btns)
		}
	case "shift+tab":
		if len(btns) > 0 {
			d.focus = (d.focus + len(btns) - 1) % len(btns)
		}
	// The arrows that run along the buttons choose one; the others scroll
	// the text. Which is which follows how the buttons were laid out.
	case "left", "h":
		if d.focus > 0 {
			d.focus--
		}
	case "right", "l":
		if d.focus < len(btns)-1 {
			d.focus++
		}
	// With more than one row of buttons, up and down move between rows;
	// past the top or bottom row, and with one row, they scroll the text.
	case "up", "k":
		if i, ok := d.rowStep(-1); ok {
			d.focus = i
		} else {
			d.scroll--
		}
	case "down", "j":
		if i, ok := d.rowStep(1); ok {
			d.focus = i
		} else {
			d.scroll++
		}
	case "pgup", "b":
		d.scroll -= 5
	case "pgdown", "f":
		d.scroll += 5
	case "enter", "space":
		if d.focus < len(btns) {
			return btns[d.focus].press(m)
		}
	case "f5":
		return m.refresh()
	default:
		// The pages' own keys work from here too.
		if d.stage == stageView {
			for _, tb := range tabs {
				if key == tb.key {
					return m.switchTab(tb.id)
				}
			}
			if key == "/" {
				return m.openFind()
			}
		}
	}
	return nil
}

// btnGap is the space between buttons in a row.
const btnGap = 2

// btnSpot is where a button sits: its row among the buttons, y, and where
// that row is drawn.
type btnSpot struct {
	x, y, w int
	// top and h are its lines among the lines drawn.
	top, h int
}

// rowStep is the button on the row above (dir -1) or below (dir 1) the
// focused one, the one nearest it across.
func (d *modal) rowStep(dir int) (int, bool) {
	if d.rows < 2 || d.focus >= len(d.spots) {
		return 0, false
	}
	cur := d.spots[d.focus]
	mid := cur.x + cur.w/2
	best, bestDist := -1, 0
	for i, sp := range d.spots {
		if sp.y != cur.y+dir {
			continue
		}
		dist := abs(sp.x + sp.w/2 - mid)
		if best < 0 || dist < bestDist {
			best, bestDist = i, dist
		}
	}
	return best, best >= 0
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
