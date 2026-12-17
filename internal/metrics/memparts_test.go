package metrics

import "testing"

func TestMemParts(t *testing.T) {
	info := []byte(`MemTotal:       11500000 kB
MemFree:          500000 kB
MemAvailable:    3000000 kB
Buffers:          100000 kB
Cached:          5400000 kB
AnonPages:       4300000 kB
Shmem:           3600000 kB
SReclaimable:     800000 kB
SUnreclaim:       220000 kB
KernelStack:       20000 kB
PageTables:        60000 kB
Percpu:             5000 kB
`)
	p, ok := parseMemParts(info)
	if !ok {
		t.Fatal("not read")
	}
	const k = 1024
	if p.Programs != 4300000*k || p.Files != 3600000*k || p.Kernel != 305000*k || p.Cache != 2700000*k || p.Other != 95000*k || p.Free != 500000*k {
		t.Fatalf("%+v", p)
	}
	if sum := p.Programs + p.Files + p.Kernel + p.Cache + p.Free + p.Other; sum != p.Total {
		t.Fatalf("parts add up to %d, not %d", sum, p.Total)
	}
	if _, ok := parseMemParts([]byte("nothing")); ok {
		t.Error("read nothing")
	}
}

func TestMemFolders(t *testing.T) {
	mounts := []byte(`/dev/sda1 / ext4 rw 0 0
tmpfs /run tmpfs rw 0 0
tmpfs /tmp tmpfs rw 0 0
tmpfs /dev/shm tmpfs rw 0 0
tmpfs /tmp tmpfs rw 0 0
tmpfs /my\040dir tmpfs rw 0 0
`)
	sizes := map[string]uint64{"/run": 2 << 20, "/tmp": 3 << 30, "/dev/shm": 0, "/my dir": 5 << 20}
	got := memFolders(mounts, func(p string) (uint64, bool) { v, ok := sizes[p]; return v, ok })
	if len(got) != 3 || got[0].Mount != "/tmp" || got[1].Mount != "/my dir" || got[2].Mount != "/run" {
		t.Fatalf("%+v", got)
	}
}
