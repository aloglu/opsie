package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
)

func TestActionToolsGatedByPolicy(t *testing.T) {
	// Read-only mode: no action tools registered.
	ro := New(context.Background(), Options{
		Env:    testEnv(t),
		Caller: &fakeCaller{alive: true},
		Policy: ops.ReadOnly,
	})
	defer ro.Close()
	roSess := connectInMemory(t, ro)
	roTools, err := roSess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(roTools.Tools) != 14 {
		t.Fatalf("read-only should expose 14 tools, got %d", len(roTools.Tools))
	}

	// AllowMutate mode: 14 read + 5 action = 19 tools.
	env := testEnv(t)
	mut := New(context.Background(), Options{
		Env:    env,
		Caller: &fakeCaller{alive: true},
		Policy: ops.Policy{AllowMutate: true},
	})
	defer mut.Close()
	sess := connectInMemory(t, mut)
	tools, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 19 {
		t.Fatalf("allow_mutate should expose 19 tools, got %d", len(tools.Tools))
	}

	// Routine mutate action succeeds and is audited.
	res, err := sess.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "docker_action",
		Arguments: map[string]any{"action": "restart", "container": "web"},
	})
	if err != nil || res.IsError {
		t.Fatalf("docker_action restart failed: err=%v res=%+v", err, res)
	}
	txt := res.Content[0].(*sdk.TextContent).Text
	if !strings.Contains(txt, "Restarted web") {
		t.Errorf("expected description in response, got: %s", txt)
	}
	entries := audit.Read(env.Paths.AuditLog(), 10)
	if len(entries) != 1 || entries[0].Action != "docker.restart" || entries[0].Result != "ok" {
		t.Fatalf("unexpected audit entries: %+v", entries)
	}

	// Destructive actions must be denied under AllowMutate-only policy.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"docker_action", map[string]any{"action": "remove", "container": "web"}},
		{"docker_action", map[string]any{"action": "prune"}},
		{"maintenance_action", map[string]any{"action": "reboot"}},
		{"maintenance_action", map[string]any{"action": "poweroff"}},
		{"maintenance_action", map[string]any{"action": "poweroff_at", "at": "23:00"}},
		{"security_action", map[string]any{"action": "ufw_disable"}},
		{"backup_action", map[string]any{"action": "delete", "file": "/tmp/a.tar.gz"}},
	} {
		res, err := sess.CallTool(context.Background(), &sdk.CallToolParams{
			Name:      tc.tool,
			Arguments: tc.args,
		})
		if err != nil {
			t.Fatalf("%s(%v) transport error: %v", tc.tool, tc.args, err)
		}
		if !res.IsError {
			t.Errorf("%s(%v) should have been denied under AllowMutate-only policy", tc.tool, tc.args)
		}
	}
}

func TestDestructiveActionsAllowedWhenEnabled(t *testing.T) {
	env := testEnv(t)
	srv := New(context.Background(), Options{
		Env:    env,
		Caller: &fakeCaller{alive: true},
		Policy: ops.AllowAll,
	})
	defer srv.Close()
	sess := connectInMemory(t, srv)

	res, err := sess.CallTool(context.Background(), &sdk.CallToolParams{
		Name:      "maintenance_action",
		Arguments: map[string]any{"action": "reboot_at", "at": "04:00"},
	})
	if err != nil || res.IsError {
		t.Fatalf("reboot_at failed under AllowAll: err=%v res=%+v", err, res)
	}
	entries := audit.Read(env.Paths.AuditLog(), 10)
	if len(entries) != 1 || entries[0].Action != "system.reboot-at" || entries[0].Result != "ok" {
		t.Fatalf("unexpected audit entries: %+v", entries)
	}
}

// ctxCaller notes whether what it was asked for was cancelled.
type ctxCaller struct {
	fakeCaller
	cancelled map[string]bool
}

func (c *ctxCaller) Call(ctx context.Context, op string, args map[string]string, out any) error {
	c.cancelled[op] = ctx.Err() != nil
	return c.fakeCaller.Call(ctx, op, args, out)
}

// An action goes on when whoever asked for it loses their connection.
func TestActionOutlivesItsRequest(t *testing.T) {
	c := &ctxCaller{fakeCaller: fakeCaller{alive: true}, cancelled: map[string]bool{}}
	s := New(context.Background(), Options{Env: testEnv(t), Caller: c, Policy: ops.AllowAll})
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.callAction(ctx, "docker.restart", map[string]string{"container": "web"}); err != nil {
		t.Fatal(err)
	}
	if was, asked := c.cancelled["docker.restart"]; !asked || was {
		t.Errorf("asked %v, cancelled %v", asked, was)
	}
}

// Every action a tool names is one it has, and what it does is one the helper
// has, with words in the history.
func TestActionsThatAreNamedAreThere(t *testing.T) {
	access := map[string]priv.Access{}
	for _, op := range priv.ListOps() {
		access[op.Name] = op.Access
	}
	var asked []string
	env := testEnv(t)
	srv := New(context.Background(), Options{Env: env, Policy: ops.AllowAll, Caller: &fakeCaller{alive: true, fn: func(op string, _ map[string]string) (any, error) {
		asked = append(asked, op)
		if op == "disk.cleanable" {
			return priv.Cleanable{Autoremove: []string{"libold"}}, nil
		}
		return nil, nil
	}}})
	defer srv.Close()
	sess := connectInMemory(t, srv)
	tools, err := sess.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, tool := range tools.Tools {
		if !strings.HasSuffix(tool.Name, "_action") {
			continue
		}
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Properties map[string]struct{ Description string }
			Required   []string
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		_, list, _ := strings.Cut(schema.Properties["action"].Description, "one of: ")
		for _, name := range strings.Split(list, ", ") {
			name, _, _ = strings.Cut(name, " (")
			// The tool itself says that it has it too, and what it takes.
			if !strings.Contains(tool.Description, name) {
				t.Errorf("%s doesn't say that it has %s", tool.Name, name)
			}
			args := map[string]any{"action": name}
			for _, need := range schema.Required {
				if need != "action" {
					args[need] = "x"
				}
			}
			asked = nil
			res, err := sess.CallTool(context.Background(), &sdk.CallToolParams{Name: tool.Name, Arguments: args})
			if err != nil || res.IsError {
				t.Errorf("%s %s: %v %+v", tool.Name, name, err, res)
				continue
			}
			n++
			op := asked[len(asked)-1]
			if access[op] == "" {
				t.Errorf("%s %s does %s, which the helper doesn't have", tool.Name, name, op)
			}
			if access[op] == priv.AccessRead {
				continue // only looks, so it isn't in the history
			}
			if entry := audit.Read(env.Paths.AuditLog(), 1); len(entry) != 1 || entry[0].Action != op || strings.HasPrefix(audit.Describe(entry[0].Entry), op) {
				t.Errorf("%s %s is in the history as %+v", tool.Name, name, entry)
			}
		}
		if res, err := sess.CallTool(context.Background(), &sdk.CallToolParams{Name: tool.Name, Arguments: map[string]any{"action": "explode", "unit": "x"}}); err == nil && !res.IsError {
			t.Errorf("%s does what it doesn't know", tool.Name)
		}
	}
	if n < 40 {
		t.Errorf("only %d actions were tried", n)
	}
}
