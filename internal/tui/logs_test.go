package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/priv"
)

// JSON is for programs: its message comes first, then its fields, and its
// own level counts, whatever words are in it.
func TestJSONLinesArePlain(t *testing.T) {
	for line, want := range map[string]design.LogLine{
		`[api] {"level":"info","time":"2026-12-19T13:58:00Z","service":"api","method":"GET","path":"/a","status":200,"errors":0,"msg":"Request completed"}`: {Say: "[api] Request completed  method=GET  path=/a  status=200  errors=0  service=api"},
		`{"level":50,"msg":"it broke","why":"no room left"}`: {Say: `it broke  why="no room left"`, Level: design.Bad},
		`{"lvl":"warn","message":"slow","at":{"db":1}}`:      {Say: `slow  at={"db":1}`, Level: design.Warn},
		`{"msg":"cut off`:          {Say: `{"msg":"cut off`},
		`{"a":1}`:                  {Say: `{"a":1}`},
		`{"msg":"two"} {"msg":""}`: {Say: `{"msg":"two"} {"msg":""}`},
		`plain {braces}`:           {Say: `plain {braces}`},
	} {
		got := drawnLog(parseLogs(line))[0]
		if got.Say != want.Say || got.Level != want.Level {
			t.Errorf("%s\n is %q at %d\nnot %q at %d", line, got.Say, got.Level, want.Say, want.Level)
		}
	}
}

func busyLog(m *Model) {
	var text strings.Builder
	for i := range 120 {
		say := fmt.Sprintf("line %d", i)
		if i == 30 || i == 119 {
			say += " ERROR"
		}
		text.WriteString(m.now.Add(time.Duration(i-120)*time.Minute).Format(time.RFC3339) + " " + say + "\n")
	}
	logOfWeb(m, text.String())
}

// The chart of a log counts its lines and its errors, and a tap on it, or
// ← →, goes to what was written then.
func TestLogChart(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	busyLog(m)
	l := m.logPage()
	if l.Chart.Figure != "2" || l.Chart.Note != "in 120 lines" || !l.Following || len(l.Chart.Ticks) < 3 {
		t.Fatalf("the chart says %+v, following %v", l.Chart, l.Following)
	}
	m.render()
	for _, g := range m.targets {
		if g.Do == design.Travel && g.At > .5 {
			m.tapped(g)
			break
		}
	}
	line, _ := m.logLine()
	if !m.logs.held || line.Say != "line 60" {
		t.Errorf("a tap on the middle went to %q", line.Say)
	}
	if at := m.logPage().Moment; at.Live || at.At < .45 || at.At > .55 {
		t.Errorf("the chart is at %+v", at)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyLeft})
	if now, _ := m.logLine(); !now.at.Before(line.at) {
		t.Errorf("← went to %q", now.Say)
	}
	// An error in the newest line can be gone to as well, and is lit.
	press(m, "g]]e")
	if now, _ := m.logLine(); now.Say != "line 119 ERROR" || m.logPage().Following {
		t.Errorf("the next error is %q", now.Say)
	}
	press(m, "e")
	if now, _ := m.logLine(); now.Say != "line 30 ERROR" {
		t.Errorf("the error under it is %q", now.Say)
	}
	press(m, "]")
	if now, _ := m.logLine(); now.Say != "line 119 ERROR" {
		t.Errorf("the error after that is %q", now.Say)
	}
}

// What's typed to filter is where the key for it is, in the last row; a
// phone, which has no such row, types it over the lines.
func TestFilterIsTypedInPlace(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	busyLog(m)
	x, y := find(t, shown(m), "filter")
	press(m, "fzzz")
	if tx, ty := find(t, shown(m), " zzz"); ty != y || tx < x-1 || tx > x+3 {
		t.Errorf("filter is at %d,%d, and typed at %d,%d", x, y, tx, ty)
	}
	for range 3 {
		m.handleKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	press(m, "line 3")
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if f := shown(m); strings.Contains(f, "line 45") || !strings.Contains(f, "line 35") || !strings.Contains(f, "Lines with “line 3”") {
		t.Errorf("filtered:\n%s", f)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.width = 45
	_, y = find(t, shown(m), "Filter")
	press(m, "fzzz")
	if _, ty := find(t, shown(m), " zzz"); ty != y {
		t.Errorf("on a phone, Filter is in row %d and typed in %d", y, ty)
	}
}

// s lists the logs there are, with the first one lit, and opens another.
func TestLogsList(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	busyLog(m)
	press(m, "s")
	m.render()
	if m.modal == nil || m.modal.key != logsList || m.modal.link != "log:" {
		t.Fatalf("s opened %+v", m.modal)
	}
	hasAll(t, shown(m), "Everything", "opsie's own", "worker", "Containers", "System services")
	m.modal.link, m.modal.arrived = "log:ctr:worker", true
	m.modalKey("enter")
	if m.modal != nil || m.tab != tabLogs || m.logs.source != "ctr:worker" {
		t.Errorf("it went to %q, with %+v open", m.logs.source, m.modal)
	}
}

// What was written over several lines is read down, though the log is newest
// first.
func TestTracesReadDown(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	var text strings.Builder
	for i, l := range []string{"started", "ERROR it broke {", "    at one", "    at two", "}", "started again"} {
		text.WriteString(m.now.Add(time.Duration(i-10)*time.Second).Format(time.RFC3339Nano) + " " + l + "\n")
	}
	logOfWeb(m, text.String())
	var got []string
	for _, l := range m.logLines() {
		got = append(got, strings.TrimSpace(l.Say))
	}
	if s := strings.Join(got, "|"); s != "Today|started again|ERROR it broke {|at one|at two|}|started" {
		t.Errorf("it reads %s", s)
	}
}

// madeUpLog is a bit of everything, oldest first.
func madeUpLog(now time.Time) []priv.LogEntry {
	at := func(s float64) time.Time { return now.Add(time.Duration(s * float64(time.Second))) }
	return []priv.LogEntry{
		{At: at(-60), Of: "ctr:web", Who: "web", Text: "GET / 200"},
		{At: at(-50), Of: "ctr:worker", Who: "worker", Text: "ERROR it broke"},
		{At: at(-49.9), Of: "ctr:web", Who: "web", Text: "GET / 200"},
		{At: at(-49.8), Of: "ctr:worker", Who: "worker", Text: "    at one"},
		{At: at(-45), Who: "sudo", Priority: 5, Text: "   me : TTY=pts/1 ; PWD=/home/me ; USER=root ; COMMAND=/usr/bin/apt update"},
		{At: at(-40), Who: "kernel", Priority: 4, Text: "[UFW BLOCK] IN=eth0 OUT= MAC=00 SRC=203.0.113.9 DST=192.0.2.1 LEN=40 PROTO=TCP SPT=1 DPT=23 WINDOW=1"},
		{At: at(-30), Of: "unit:ssh.service", Who: "ssh", Priority: 3, Text: "error: kex_exchange_identification: Connection closed by remote host"},
		{At: at(-20), Of: "unit:ssh.service", Who: "ssh", Priority: 3, Text: "no more room"},
	}
}

func saysAll(m *Model) string {
	var got []string
	for _, l := range m.logLines() {
		if !l.Mark {
			got = append(got, l.Who+": "+strings.TrimSpace(l.Say)+map[bool]string{true: " x" + fmt.Sprint(l.Times)}[l.Times > 1])
		}
	}
	return strings.Join(got, "|")
}

// Everything is in one list: who wrote each line, what belongs together
// together though others wrote in between, and an error only where
// something is wrong.
func TestEverythingInOneLog(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.openLog("")
	m.Update(logsMsg{lines: logEntries(madeUpLog(m.now))})
	if got, want := saysAll(m), "ssh: no more room|ssh: error: kex_exchange_identification: Connection closed by remote host|"+
		"firewall: Blocked 203.0.113.9 on port 23, tcp through eth0|sudo: me ran /usr/bin/apt update as root|web: GET / 200 x2|worker: ERROR it broke|worker: at one"; got != want {
		t.Errorf("it says\n%s\nnot\n%s", got, want)
	}
	if l := m.logPage(); l.Chart.Figure != "2" || l.Chart.Name != "Everything" {
		t.Errorf("the chart is %+v", l.Chart)
	}
	// Who wrote it can be looked for too.
	m.logs.input.SetValue("worker")
	if got := saysAll(m); got != "worker: ERROR it broke|worker: at one" {
		t.Errorf("with worker in it: %s", got)
	}
	m.logs.input.SetValue("")
	// enter opens what wrote it, over Logs, and esc at the top leads from
	// one log to everything.
	m.pickLine(6, m.logLines())
	m.openLogLine()
	if m.tab != tabLogs || m.modal == nil || m.modal.key != "ctr:worker" {
		t.Errorf("enter opened %+v on %d", m.modal, m.tab)
	}
	m.modal = nil
	press(m, "o")
	if m.logs.source != ownLog {
		t.Errorf("o went to %q", m.logs.source)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.logs.source != "" {
		t.Errorf("esc went to %q", m.logs.source)
	}
}

// i hides who wrote the selected line, where all logs are together, and the
// list of logs shows it again, which reads the log again.
func TestHidingALog(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.openLog("")
	m.Update(logsMsg{lines: logEntries(madeUpLog(m.now))})
	press(m, hideKey)
	if len(m.hiddenLogs()) != 0 || m.flash.text == "" {
		t.Errorf("without a line selected it hid %q, and said %q", m.hiddenLogs(), m.flash.text)
	}
	hide := func(who string) {
		t.Helper()
		list := m.logLines()
		m.pickLine(slices.IndexFunc(list, func(l shownLine) bool { return l.Who == who }), list)
		if f := ansi.Strip(m.render()); !strings.Contains(f, "i hide "+who) {
			t.Errorf("the hints don't say that i hides %s:\n%s", who, f)
		}
		press(m, hideKey)
	}
	hide("firewall")
	if l, _ := m.logLine(); l.Who != "sudo" || !m.logs.held {
		t.Errorf("then %q is lit", l.Who)
	}
	hide("worker")
	if got, want := saysAll(m), "ssh: no more room|ssh: error: kex_exchange_identification: Connection closed by remote host|sudo: me ran /usr/bin/apt update as root|web: GET / 200 x2"; got != want {
		t.Errorf("it says\n%s\nnot\n%s", got, want)
	}
	if l := m.logPage(); l.Title != "What everything wrote, 2 hidden" || l.Chart.Figure != "1" {
		t.Errorf("%q, %s errors", l.Title, l.Chart.Figure)
	}
	if cfg, err := config.Load(m.env.Paths.ConfigFile()); err != nil || !slices.Equal(cfg.Logs.Hide, []string{"firewall", "worker"}) {
		t.Errorf("saved: %q, %v", cfg.Logs.Hide, err)
	}
	// Its own log has all of it.
	m.openLog("ctr:worker")
	m.Update(logsMsg{source: "ctr:worker", lines: logEntries(madeUpLog(m.now))})
	if !strings.Contains(saysAll(m), "at one") {
		t.Errorf("its own log says %s", saysAll(m))
	}

	m.openLog("")
	m.Update(logsMsg{lines: logEntries(madeUpLog(m.now)), without: "firewall\nworker"})
	if m.logsSince().IsZero() {
		t.Error("it's all read again with nothing changed")
	}
	press(m, "s")
	rows := rowsText(m.detailFor(logsList).tables)
	hasAll(t, rows, "# Hidden from Everything", "firewall", "worker", "show it again")
	m.openLink(hiddenRow + "worker")
	if got := m.hiddenLogs(); !slices.Equal(got, []string{"firewall"}) || !m.logsSince().IsZero() || m.modal == nil {
		t.Errorf("%q are hidden, and it reads from %s", got, m.logsSince())
	}
}

// What's new is put after what was there, with the overlap in it once; so
// much that some is missing starts the list again.
func TestLogsTakeWhatsNew(t *testing.T) {
	m := testModel(t)
	m.openLog("")
	made := logEntries(madeUpLog(m.now))
	m.Update(logsMsg{lines: made[:5], more: true})
	rev := m.logs.rev
	m.Update(logsMsg{lines: made[3:5], since: made[3].at})
	if len(m.logs.lines) != 5 || m.logs.rev != rev {
		t.Errorf("nothing new made it %d lines", len(m.logs.lines))
	}
	m.Update(logsMsg{lines: made[3:], since: made[3].at})
	if len(m.logs.lines) != len(made) || !m.logs.more {
		t.Errorf("there are %d lines", len(m.logs.lines))
	}
	m.Update(logsMsg{lines: made[7:], since: made[3].at, more: true})
	if len(m.logs.lines) != 1 {
		t.Errorf("after a gap there are %d lines", len(m.logs.lines))
	}
}

// Without admin access the page has what was done from opsie, and says why
// there's no more.
func TestLogsWithoutAdmin(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40
	m.admin, m.adminErr = nil, priv.ErrNeedsPassword
	m.openLog("")
	hasAll(t, shown(m), "What was done from opsie", "the rest needs admin access")
}

func TestPlainJSONEdgeCases(t *testing.T) {
	for _, bad := range []string{
		`{"msg":"hi",}`,
		`{"msg":"hi","x":1abc}`,
		`{"msg":"hi","x":---}`,
	} {
		if _, _, _, ok := plainJSON(bad); ok {
			t.Errorf("plainJSON accepted invalid JSON %q", bad)
		}
	}
	say, _, _, ok := plainJSON(`app:{"msg":"started","code":200}`)
	if !ok || say != "app:started  code=200" {
		t.Errorf("plainJSON prefix+msg = (%q, %v), want %q", say, ok, "app:started  code=200")
	}
}
