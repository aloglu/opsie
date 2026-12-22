package health

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/aloglu/opsie/internal/priv"
)

// Everything that can be done says what it does: the helper's operations
// that change something, and every fix anywhere in the code.
func TestEveryFixHasAnEffect(t *testing.T) {
	for _, op := range priv.ListOps() {
		if e, known := EffectOf(Fix{Op: op.Name}); op.Access != priv.AccessRead && !known {
			t.Errorf("%s changes the server, and isn't in effects", op.Name)
		} else if op.Access == priv.AccessDestructive && e < Interrupts {
			t.Errorf("%s is destructive, with effect %d", op.Name, e)
		}
	}
	found := 0
	for _, dir := range []string{".", "../tui"} {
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
				kv, ok := n.(*ast.KeyValueExpr)
				if !ok {
					return true
				}
				key, _ := kv.Key.(*ast.Ident)
				if key == nil || key.Name != "Op" && key.Name != "Special" {
					return true
				}
				value := kv.Value
				for { // "backup:" + name
					sum, ok := value.(*ast.BinaryExpr)
					if !ok {
						break
					}
					value = sum.X
				}
				if lit, ok := value.(*ast.BasicLit); ok {
					name, _ := strconv.Unquote(lit.Value)
					f := Fix{Op: name}
					if key.Name == "Special" {
						f = Fix{Special: name}
					}
					found++
					if _, known := EffectOf(f); !known {
						t.Errorf("%s: %q isn't in effects", set.Position(kv.Pos()), name)
					}
				}
				return true
			})
		}
	}
	if found < 100 {
		t.Errorf("only %d fixes found", found)
	}
}

// Each is where it always is, by what it's for and then by its effect. What's
// called for is marked, and doesn't move.
func TestArrange(t *testing.T) {
	logs, restart, start := Fix{Label: "logs", Special: "logs"}, Fix{Label: "restart", Op: "unit.restart"}, Fix{Label: "start", Op: "unit.start"}
	stop, remove := Fix{Label: "stop", Op: "unit.stop"}, Fix{Label: "remove", Op: "docker.remove"}
	update := Fix{Label: "update", Op: "compose.update", Wanted: true}
	later, retry := Fix{Label: "later", Special: "snooze:x"}, Fix{Label: "retry", Special: "job:retry:1"}
	first := Fix{Label: "first", Special: "config:set", Danger: true}
	second := Fix{Label: "second", Special: "config:set"}
	for _, c := range []struct {
		name  string
		list  []Fix
		wrong bool
		want  string
		led   string // the one that's called for
	}{
		{"fine", []Fix{remove, restart, stop, logs}, false, "logs restart stop remove", ""},
		{"wrong", []Fix{remove, restart, stop, logs}, true, "logs restart stop remove", "restart"},
		{"off", []Fix{remove, logs, start}, false, "logs start remove", "start"},
		{"called for", []Fix{later, logs, restart, update, stop}, true, "logs restart stop update later", "update"},
		{"all kinds", []Fix{later, remove, update, stop, retry, logs}, true, "logs retry stop update remove later", "update"},
		{"options keep their order", []Fix{first, second}, false, "first second", ""},
		{"nothing to put right", []Fix{stop, logs}, true, "logs stop", ""},
		{"only to look", []Fix{logs, stop}, true, "logs stop", "logs"},
		{"only to lose", []Fix{remove, stop}, true, "stop remove", ""},
		{"nothing", nil, true, "", ""},
	} {
		was := slices.Clone(c.list)
		got := Arrange(c.list, c.wrong)
		var names, led []string
		for _, f := range got {
			names = append(names, f.Label)
			if f.Wanted {
				led = append(led, f.Label)
			}
		}
		if s := strings.Join(names, " "); s != c.want {
			t.Errorf("%s: %s, not %s", c.name, s, c.want)
		}
		if s := strings.Join(led, " "); s != c.led {
			t.Errorf("%s: %q is called for, not %q", c.name, s, c.led)
		}
		for i := range was {
			if c.list[i].Label != was[i].Label || c.list[i].Wanted != was[i].Wanted {
				t.Errorf("%s: it changed what it was given", c.name)
			}
		}
	}
}

// Beside the name of everything that can be done stands what comes of it,
// in words that fit on a card and read on from the name.
func TestEveryFixSaysWhatComesOfIt(t *testing.T) {
	for name, d := range all {
		switch {
		case d.say == "" && name != "quit":
			t.Errorf("%s doesn't say what comes of it", name)
		case len([]rune(d.say)) > MostSay:
			t.Errorf("%s says %q, which is longer than %d", name, d.say, MostSay)
		case d.effect == Starts && len([]rune(d.say)) > MostWanted:
			t.Errorf("%s says %q, which leaves no room to suggest it", name, d.say)
		case strings.HasSuffix(d.say, "."):
			t.Errorf("%s says %q as a sentence", name, d.say)
		case d.effect == Opens && d.group != Look:
			t.Errorf("%s only shows something, and isn't with those that do", name)
		case d.effect.Acts() && (d.group == Look || d.group == Later):
			t.Errorf("%s does something, and is among those that don't", name)
		}
	}
	own := Fix{Special: "config:set", Say: "10 GB a day"}
	if Saying(own) != own.Say || Saying(Fix{Op: "unit.stop", Say: "its own"}) != "its own" {
		t.Error("what a fix says itself isn't used")
	}
	if s := Saying(Fix{Special: "config:set"}); s != "" {
		t.Errorf("an option of a setting says %q", s)
	}
}

func TestEffectOf(t *testing.T) {
	for _, c := range []struct {
		f    Fix
		want Effect
	}{
		{Fix{Op: "docker.project", Args: map[string]string{"project": "stop", "action": "start"}}, Starts},
		{Fix{Op: "docker.project", Args: map[string]string{"action": "stop"}}, Ends},
		{Fix{Op: "docker.project", Args: map[string]string{"action": "restart"}}, Interrupts},
		{Fix{Special: "open:services:unit:docker.service"}, Opens},
		{Fix{Special: "backupkey:new"}, Changes},
		{Fix{Special: "backupkey:new", Danger: true}, Interrupts},
	} {
		if got, known := EffectOf(c.f); got != c.want || !known {
			t.Errorf("%+v has effect %d, not %d", c.f, got, c.want)
		}
	}
	op := "new." + "thing"
	if e, known := EffectOf(Fix{Op: op}); known || e != Interrupts {
		t.Errorf("something unknown has effect %d", e)
	}
}
