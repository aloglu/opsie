package ops

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/priv"
)

type fakeCaller struct {
	list   []priv.Container
	alive  bool
	called bool
	err    error
}

func (f *fakeCaller) Alive() bool { return f.alive }
func (f *fakeCaller) Call(_ context.Context, op string, _ map[string]string, out any) error {
	f.called = true
	if list, ok := out.(*[]priv.Container); ok && op == "docker.list" {
		*list = f.list
	}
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

// What an app ran is written down before an update, whoever does it, so it
// can be rolled back.
func TestRunnerKeepsWhatRanBefore(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "audit.log")
	c := &fakeCaller{alive: true, list: []priv.Container{
		{Name: "web", Project: "app", Image: "web:latest", ImageID: "sha256:aa", Version: "1.4"},
		{Name: "worker", Project: "app", Image: "web:latest", ImageID: "sha256:aa", Version: "1.4"},
		{Name: "db", Project: "app", Image: "postgres@sha256:cc", ImageID: "sha256:dd"},
		{Name: "other", Project: "blog", Image: "blog:latest", ImageID: "sha256:bb"},
	}}
	r := Runner{Caller: c, AuditLog: logPath, Policy: AllowAll}
	if err := r.Run(context.Background(), "compose.update", map[string]string{"project": "app", "mode": "pull"}, nil); err != nil {
		t.Fatal(err)
	}
	got := audit.Read(logPath, 10)
	if len(got) != 1 || len(got[0].Was) != 1 || got[0].Was[0] != (audit.Image{Ref: "web:latest", ID: "sha256:aa", Version: "1.4"}) {
		t.Fatalf("what it ran isn't in the audit log: %+v", got)
	}

	// The second half of an update has the new images already.
	if err := r.Run(context.Background(), "compose.update", map[string]string{"project": "app", "mode": "pull", "stage": "start"}, nil); err != nil {
		t.Fatal(err)
	}
	if got = audit.Read(logPath, 10); len(got) != 2 || got[0].Was != nil {
		t.Fatalf("starting it says what ran before: %+v", got)
	}
}
