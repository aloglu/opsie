package metrics

import (
	"slices"
	"syscall"
	"testing"
	"time"
)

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
SwapTotal:       2000000 kB
SwapFree:        1500000 kB
`)
	all := parseMemInfoAll(info)
	if !all.ok {
		t.Fatal("not read")
	}
	const k = 1024
	p := all.parts
	if p.Programs != 4300000*k || p.Files != 3600000*k || p.Kernel != 305000*k || p.Cache != 2700000*k || p.Other != 95000*k || p.Free != 500000*k {
		t.Fatalf("%+v", p)
	}
	if sum := p.Programs + p.Files + p.Kernel + p.Cache + p.Free + p.Other; sum != p.Total {
		t.Fatalf("parts add up to %d, not %d", sum, p.Total)
	}
	if m := all.mem; m.Total != 11500000*k || m.Available != 3000000*k || m.Used != 8500000*k || int(m.Percent) != 73 {
		t.Errorf("memory %+v", m)
	}
	if s := all.swap; s.Total != 2000000*k || s.Used != 500000*k || s.Percent != 25 {
		t.Errorf("swap %+v", s)
	}
	if parseMemInfoAll([]byte("nothing")).ok {
		t.Error("read nothing")
	}
}

// Each disk counts once, wherever else it's mounted, and what's no disk
// doesn't.
func TestMounts(t *testing.T) {
	disks, inMemory := parseMounts([]byte(`proc /proc proc rw 0 0
/dev/sdb1 /srv/my\040data ext4 rw 0 0
/dev/sda1 / ext4 rw 0 0
/dev/sda1 /var/lib/bound ext4 rw 0 0
nas:/photos /mnt/nas nfs4 rw 0 0
overlay /var/lib/docker/overlay2/x/merged overlay rw 0 0
tmpfs /run tmpfs rw 0 0
tmpfs /tmp tmpfs rw 0 0
tmpfs /tmp tmpfs rw 0 0
tmpfs /my\040dir tmpfs rw 0 0
cut
`), nil, nil)
	want := []mountSpec{{"/dev/sda1", "/", "ext4"}, {"nas:/photos", "/mnt/nas", "nfs4"}, {"/dev/sdb1", "/srv/my data", "ext4"}}
	if !slices.Equal(disks, want) {
		t.Errorf("disks %+v", disks)
	}
	if want := []string{"/run", "/tmp", "/my dir"}; !slices.Equal(inMemory, want) {
		t.Errorf("in memory %q", inMemory)
	}
}

// The folders in memory are the ones with something in them, the biggest
// first.
func TestFoldersInMemory(t *testing.T) {
	was := statfs
	defer func() { statfs = was }()
	sizes := map[string]uint64{"/run": 2, "/tmp": 3000, "/dev/shm": 0, "/my dir": 5}
	statfs = func(path string, st *syscall.Statfs_t) error {
		mb, ok := sizes[path]
		if !ok {
			return syscall.ENOENT
		}
		st.Bsize, st.Blocks, st.Bfree = 1<<20, 10000, 10000-mb
		return nil
	}
	now := time.Now()
	c := &Collector{mountsAt: now, tmpMounts: []string{"/run", "/gone", "/dev/shm", "/tmp", "/my dir"}}
	_, _, got := c.disksAndTmpfs(now)
	if want := []Folder{{"/tmp", 3000 << 20}, {"/my dir", 5 << 20}, {"/run", 2 << 20}}; !slices.Equal(got, want) {
		t.Errorf("%+v", got)
	}
}
