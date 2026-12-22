package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/health"
)

// Every action that runs as a job can be said while it's done and after: its
// title starts with a verb opsie knows. What a title is made of is read from
// the code, so that a new action can't be forgotten.
func TestEveryActionCanBeSaid(t *testing.T) {
	jobs := map[string]bool{"notify:test": true, "notify:ping": true, "notify:weekly": true, "move:pack": true, "move:restore": true, "move:settings": true, "move:fetch:": true, "speedtest:run": true}
	start := func(e ast.Expr) string { // of "Restart " + name
		for {
			sum, ok := e.(*ast.BinaryExpr)
			if !ok {
				break
			}
			e = sum.X
		}
		if call, ok := e.(*ast.CallExpr); ok && len(call.Args) > 0 { // fmt.Sprintf("Allow port %d", …)
			e = call.Args[0]
		}
		lit, ok := e.(*ast.BasicLit)
		if !ok {
			return ""
		}
		s, _ := strconv.Unquote(lit.Value)
		return s
	}
	found := 0
	for _, dir := range []string{".", "../health"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			set := token.NewFileSet()
			file, err := parser.ParseFile(set, path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				lit, ok := n.(*ast.CompositeLit)
				if !ok {
					return true
				}
				has := map[string]ast.Expr{}
				for _, e := range lit.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok {
						if key, ok := kv.Key.(*ast.Ident); ok {
							has[key.Name] = kv.Value
						}
					}
				}
				if has["Label"] == nil || has["Op"] == nil && (has["Special"] == nil || !jobs[start(has["Special"])]) {
					return true
				}
				title := start(has["Label"])
				if full := has["Full"]; full != nil {
					title = start(full)
				}
				if title == "" {
					return true // it's in a variable
				}
				found++
				if s, ok := said(title, 0); !ok {
					t.Errorf("%s: what's %q while it's done? Its verb isn't in verbs", set.Position(lit.Pos()), title)
				} else if s == title {
					t.Errorf("%s: %q is the same while it's done", set.Position(lit.Pos()), title)
				}
				return true
			})
		}
	}
	if found < 55 {
		t.Errorf("only %d actions found", found)
	}
}

func TestSaying(t *testing.T) {
	for title, want := range map[string][3]string{
		"Update photos":            {"Updating photos", "Updated photos", "Couldn't update photos"},
		"Back up photos":           {"Backing up photos", "Backed up photos", "Couldn't back up photos"},
		"Force stop nginx":         {"Force-stopping nginx", "Force-stopped nginx", "Couldn't force stop nginx"},
		"Shut down server":         {"Shutting down server", "Shut down server", "Couldn't shut down server"},
		"Restart":                  {"Restarting", "Restarted", "Couldn't restart"},
		"Roll back photos to 1.36": {"Rolling back photos to 1.36", "Rolled back photos to 1.36", "Couldn't roll back photos to 1.36"},
		"Something else":           {"Something else…", "Something else: done", "Something else: failed"},
	} {
		if got := [3]string{doing(title), did(title), couldNot(title)}; got != want {
			t.Errorf("%q: %q", title, got)
		}
	}
}

// What an action is called says what it's done to, once.
func TestTitled(t *testing.T) {
	for _, c := range []struct{ label, full, name, want string }{
		{"Restart", "", "worker", "Restart worker"},
		{"Stop all", "", "photos", "Stop photos"},
		{"Run now", "", "fstrim", "Run fstrim now"},
		{"Back up", "", "photos", "Back up photos"},
		{"Restart Docker", "", "docker", "Restart Docker"},
		{"Turn off", "Turn off firewall", "", "Turn off firewall"},
		{"Limit logs", "", "", "Limit logs"},
	} {
		if got := titled(health.Fix{Label: c.label, Full: c.full}, c.name); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestClock(t *testing.T) {
	for d, want := range map[time.Duration]string{-time.Second: "0:00", 0: "0:00", 41 * time.Second: "0:41", 12*time.Minute + 3*time.Second: "12:03", time.Hour + 12*time.Minute + 47*time.Second: "1:12:47"} {
		if got := clock(d); got != want {
			t.Errorf("%v: %s", d, got)
		}
	}
}

// While something is done, the question isn't asked any more.
func TestStatement(t *testing.T) {
	for confirm, want := range map[string]string{
		"": "", "Restart worker?": "",
		"Install 5 updates now? Services that get updated restart on their own; this can take a few minutes. Nothing is removed.": "Services that get updated restart on their own; this can take a few minutes. Nothing is removed.",
		"Restarting it can drop them for a moment. Restart it?":                                                                   "Restarting it can drop them for a moment.",
		"Stops and removes it": "Stops and removes it",
	} {
		if got := statement(confirm); got != want {
			t.Errorf("%q: %q", confirm, got)
		}
	}
}

// What runs once and ends worked, though it isn't running after.
func TestUnitState(t *testing.T) {
	for show, want := range map[string]struct {
		state string
		ran   bool
	}{
		"Type=simple\nResult=success\nActiveState=active\n":    {"active", false},
		"Type=oneshot\nResult=success\nActiveState=inactive\n": {"inactive", true},
		"Type=oneshot\nResult=success\nActiveState=activating": {"activating", false},
		"Type=oneshot\nResult=exit-code\nActiveState=failed\n": {"failed", false},
		"Type=simple\nResult=success\nActiveState=inactive\n":  {"inactive", false},
		"": {"", false},
	} {
		if state, ran := unitState(show); state != want.state || ran != want.ran {
			t.Errorf("%q: %q, ran %v", show, state, ran)
		}
	}
}

// How far a job is goes by how long its steps took the last time. It never
// goes back, and never gets to the end before it's done.
func TestPartOfAJob(t *testing.T) {
	m, _ := jobModel(t)
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }
	near := func(got, want float64) bool { return got > want-.02 && got < want+.02 }
	j := m.jobFor(restartWorker(), nil)
	j.steps[0].state, j.steps[0].started = stepNow, ago(0)
	if got := j.part(); got > .02 {
		t.Errorf("at the start: %v", got)
	}
	if j.steps[0].started = ago(time.Hour); j.part() >= .5 {
		t.Errorf("on its first of two steps for an hour: %v", j.part())
	}
	m.runsRead = true
	m.runs = []runRecord{{Title: "Restart worker", State: "done", Steps: []runStep{{Took: 30 * time.Second}, {Took: 10 * time.Second}}},
		{Title: "Restart worker", State: "failed", Steps: []runStep{{Took: time.Second}, {}}}}
	m.timeSteps(j)
	if j.steps[0].started = ago(15 * time.Second); !near(j.part(), 15./40) {
		t.Errorf("halfway a step that took three quarters of the time: %v", j.part())
	}
	if j.steps[0].started = ago(time.Hour); j.part() >= .75 {
		t.Errorf("a step that takes longer than the last time: %v", j.part())
	}
	j.steps[0].state, j.steps[1].state, j.steps[1].started = stepDone, stepNow, ago(5*time.Second)
	if !near(j.part(), 35./40) {
		t.Errorf("in its second step: %v", j.part())
	}
}

// Whatever a title is, nothing falls over it.
func TestLowerFirst(t *testing.T) {
	for in, want := range map[string]string{"": "", "R": "r", "Restart web": "restart web", "Élan vital": "élan vital"} {
		if got := lowerFirst(in); got != want {
			t.Errorf("%q is %q", in, got)
		}
	}
}
