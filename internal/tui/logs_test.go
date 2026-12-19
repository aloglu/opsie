package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/design"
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
		got := drawnLog([]logLine{{text: line}})[0]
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
	press(m, "/zzz")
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
	press(m, "/zzz")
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
	if m.modal == nil || m.modal.key != logsList || m.modal.link != "log:own" {
		t.Fatalf("s opened %+v", m.modal)
	}
	hasAll(t, shown(m), "opsie's own", "worker", "Containers", "System services")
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
