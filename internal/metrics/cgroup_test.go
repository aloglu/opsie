package metrics

import (
	"maps"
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

func TestReadContainer(t *testing.T) {
	root := t.TempDir()
	was := cgroupRoot
	cgroupRoot = root
	defer func() { cgroupRoot = was }()
	write := func(path, text string) {
		t.Helper()
		full := filepath.Join(root, "system.slice", path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docker-aaa.scope/cpu.stat", "usage_usec 1500\n")
	write("docker-aaa.scope/memory.current", "1000\n")
	write("docker-aaa.scope/memory.max", "max\n")
	write("docker-aaa.scope/memory.stat", "anon 600\ninactive_file 300\nactive_file 100\n")
	write("docker-aaa.scope/pids.current", "4\n")
	write("docker-aaa.scope/io.stat", "8:0 rbytes=10 wbytes=20 rios=1\n8:16 rbytes=1 wbytes=2 rios=1\n")
	// Its processes are in a group of their own, as with systemd in it.
	write("docker-aaa.scope/cgroup.procs", "")
	write("docker-aaa.scope/init.scope/cgroup.procs", "77\n78\n")
	want := ContainerUse{CPU: 1500, Mem: 700, PIDs: 4, Read: 11, Written: 22, PID: 77}
	if got, ok := ReadContainer("aaa"); !ok || got != want {
		t.Errorf("%+v %v, want %+v", got, ok, want)
	}
	write("docker-aaa.scope/memory.max", "5000\n")
	if got, _ := ReadContainer("aaa"); got.Limit != 5000 {
		t.Errorf("limit %d", got.Limit)
	}
	if _, ok := ReadContainer("gone"); ok {
		t.Error("read a container that isn't there")
	}
}

// Services are found in every slice, by the name systemd gives them, and
// those inside another are part of it.
func TestReadServices(t *testing.T) {
	was := cgroupRoot
	cgroupRoot = t.TempDir()
	defer func() { cgroupRoot = was }()
	for dir, use := range map[string][2]string{
		"system.slice/ssh.service": {"10", "100"},
		`system.slice/system-serial\x2dgetty.slice/serial-getty@ttyS0.service`: {"20", "200"},
		"user.slice/user-1000.slice/user@1000.service":                         {"30", "300"},
		"user.slice/user-1000.slice/user@1000.service/app.slice/mine.service":  {"1", "1"},
		"system.slice/docker-aaa.scope":                                        {"40", "400"},
		"user.slice/user-1000.slice/session-1.scope":                           {"50", "500"},
	} {
		dir = filepath.Join(cgroupRoot, dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, "cpu.stat"), []byte("usage_usec "+use[0]+"\n"), 0o644)
		os.WriteFile(filepath.Join(dir, "memory.current"), []byte(use[1]+"\n"), 0o644)
	}
	want := map[string]ServiceUse{"ssh": {10, 100}, "serial-getty@ttyS0": {20, 200}, "user@1000": {30, 300}}
	if got := ReadServices(); !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
