package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContainerCPU(t *testing.T) {
	root := t.TempDir()
	was := cgroupRoot
	cgroupRoot = root
	defer func() { cgroupRoot = was }()
	write := func(path, text string) {
		t.Helper()
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("system.slice/docker-aaa.scope/cpu.stat", "usage_usec 1500\nuser_usec 1000\nsystem_usec 500\n")
	write("docker/bbb/cpu.stat", "usage_usec 42\n")
	write("cpu,cpuacct/docker/ccc/cpuacct.usage", "7000000\n")
	for id, want := range map[string]uint64{"aaa": 1500, "bbb": 42, "ccc": 7000} {
		if got, ok := ContainerCPU(id); !ok || got != want {
			t.Errorf("%s: %d %v, want %d", id, got, ok, want)
		}
	}
	if _, ok := ContainerCPU("nope"); ok {
		t.Error("a container with no control group has no reading")
	}
}
