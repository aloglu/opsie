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

func TestArrange(t *testing.T) {
	logs, restart, start := Fix{Label: "logs", Special: "logs"}, Fix{Label: "restart", Op: "unit.restart"}, Fix{Label: "start", Op: "unit.start"}
	stop, remove := Fix{Label: "stop", Op: "unit.stop"}, Fix{Label: "remove", Op: "docker.remove"}
	update := Fix{Label: "update", Op: "compose.update", Wanted: true}
	for _, c := range []struct {
		name  string
		list  []Fix
		wrong bool
		want  string
		led   bool
	}{
		{"fine", []Fix{remove, restart, stop, logs}, false, "logs restart stop remove", false},
		{"wrong", []Fix{remove, restart, stop, logs}, true, "restart logs stop remove", true},
		{"off", []Fix{remove, logs, start}, false, "start logs remove", true},
		{"called for", []Fix{logs, restart, update, stop}, true, "update logs restart stop", true},
		{"nothing to put right", []Fix{logs, stop}, true, "logs stop", true},
		{"only to lose", []Fix{remove, stop}, true, "stop remove", false},
		{"nothing", nil, true, "", false},
	} {
		was := slices.Clone(c.list)
		got := Arrange(c.list, c.wrong)
		var names []string
		for _, f := range got {
			names = append(names, f.Label)
		}
		if s := strings.Join(names, " "); s != c.want {
			t.Errorf("%s: %s, not %s", c.name, s, c.want)
		}
		if led := len(got) > 0 && got[0].Wanted; led != c.led {
			t.Errorf("%s: the first is called for: %v", c.name, led)
		}
		for i := range was {
			if c.list[i].Label != was[i].Label || c.list[i].Wanted != was[i].Wanted {
				t.Errorf("%s: it changed what it was given", c.name)
			}
		}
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
