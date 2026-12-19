package systemd

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUses(t *testing.T) {
	was := groups
	groups = t.TempDir()
	defer func() { groups = was }()
	dir := filepath.Join(groups, "system.slice/web.service")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "memory.current"), []byte("4096\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "cpu.stat"), []byte("usage_usec 1500000\nuser_usec 1\n"), 0o644)
	unit := func(name, group string) Unit { return Unit{Name: name, Active: "active", Sub: "running", Group: group} }
	got := Uses([]Unit{unit("web", "/system.slice/web.service"), unit("gone", "/system.slice/gone.service"), unit("none", "")})
	if len(got) != 1 || got["web"] != (Use{CPU: 1500 * time.Millisecond, Memory: 4096}) {
		t.Errorf("read %v", got)
	}
}
