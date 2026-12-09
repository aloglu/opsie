package ops

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aloglu/opsie/internal/audit"
)

type fakeCaller struct {
	alive  bool
	called bool
	err    error
}

func (f *fakeCaller) Alive() bool { return f.alive }
func (f *fakeCaller) Call(_ context.Context, _ string, _ map[string]string, _ any) error {
	f.called = true
	return f.err
}

func TestRunnerPolicy(t *testing.T) {
	c := &fakeCaller{alive: true}
	r := Runner{Caller: c, Policy: ReadOnly}

	if err := r.Run(context.Background(), "docker.list", nil, nil); err != nil {
		t.Fatalf("read op denied: %v", err)
	}
	if !c.called {
		t.Fatal("caller not invoked")
	}

	c.called = false
	err := r.Run(context.Background(), "docker.restart", map[string]string{"container": "web"}, nil)
	if !errors.Is(err, ErrDenied) {
		t.Fatalf("expected ErrDenied for mutate op, got %v", err)
	}
	if c.called {
		t.Fatal("caller invoked despite policy denial")
	}

	r.Policy = Policy{AllowMutate: true}
	if err := r.Run(context.Background(), "docker.restart", map[string]string{"container": "web"}, nil); err != nil {
		t.Fatalf("mutate op denied: %v", err)
	}
	err = r.Run(context.Background(), "system.reboot", nil, nil)
	if !errors.Is(err, ErrDenied) {
		t.Fatalf("expected ErrDenied for destructive op, got %v", err)
	}
}

func TestRunnerAuditsAndRedacts(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "audit.log")
	c := &fakeCaller{alive: true}
	r := Runner{Caller: c, AuditLog: logPath, Policy: AllowAll}

	// Read-only op should not pollute the audit log.
	if err := r.Run(context.Background(), "ping", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := audit.Read(logPath, 10); len(got) != 0 {
		t.Fatalf("read op was audited: %+v", got)
	}

	// Destructive op with secret should be audited with redaction.
	args := map[string]string{"project": "app", "identity": "AGE-SECRET-KEY-1SECRET"}
	if err := r.Run(context.Background(), "backup.restore", args, nil); err != nil {
		t.Fatal(err)
	}
	got := audit.Read(logPath, 10)
	if len(got) != 1 || got[0].Result != "ok" || got[0].Args["identity"] != "(hidden)" {
		t.Fatalf("unexpected audit entry: %+v", got)
	}
}
