package metrics

import (
	"syscall"
	"testing"
	"time"
)

// A network drive whose server is gone never answers. It holds nothing else
// up, is asked only once, and counts again once it's back.
func TestHungMountHoldsNothingUp(t *testing.T) {
	was := statfs
	defer func() { statfs = was }()
	back := make(chan struct{})
	asked := make(chan string, 20)
	statfs = func(path string, st *syscall.Statfs_t) error {
		asked <- path
		if path == "/mnt/nas" {
			<-back
		}
		st.Blocks, st.Bfree, st.Bavail, st.Bsize = 100, 50, 50, 4096
		return nil
	}
	now := time.Now()
	c := &Collector{mountsAt: now, realMounts: []mountSpec{{"nas:/data", "/mnt/nas", "nfs4"}, {"/dev/sda1", "/", "ext4"}}}
	look := func(within time.Duration) ([]Disk, []StuckDisk) {
		t.Helper()
		start := time.Now()
		disks, stuck, _ := c.disksAndTmpfs(now)
		if took := time.Since(start); took > within {
			t.Errorf("it took %v; want at most %v", took, within)
		}
		return disks, stuck
	}
	disks, stuck := look(diskWait + time.Second)
	if len(disks) != 1 || disks[0].Mount != "/" || len(stuck) != 1 || stuck[0].Mount != "/mnt/nas" || stuck[0].Err != "isn't answering" {
		t.Fatalf("disks %+v, stuck %+v", disks, stuck)
	}
	// From then on it costs nothing.
	for range 3 {
		if _, stuck = look(diskWait / 4); len(stuck) != 1 {
			t.Fatalf("stuck %+v", stuck)
		}
	}
	nas := 0
	for len(asked) > 0 {
		if <-asked == "/mnt/nas" {
			nas++
		}
	}
	if nas != 1 {
		t.Errorf("it was asked %d times while it hung; each is a thread that waits", nas)
	}
	close(back)
	for range 100 {
		if disks, stuck, _ = c.disksAndTmpfs(now); len(stuck) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(disks) != 2 || len(stuck) != 0 {
		t.Errorf("once it's back: disks %+v, stuck %+v", disks, stuck)
	}
}

func TestStuckWord(t *testing.T) {
	for err, want := range map[error]string{syscall.ESTALE: "has lost its connection", syscall.ENOTCONN: "has lost its connection", syscall.EIO: "can't be read",
		syscall.EACCES: "", syscall.ENOENT: "", errNoAnswer: "isn't answering"} {
		if got := stuckWord(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
}
