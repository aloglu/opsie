// Package metrics samples the server's live numbers: CPU, memory, disks,
// network, and who's logged in.
package metrics

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aloglu/opsie/internal/dbus"
)

// Snapshot is one sample of the server.
type Snapshot struct {
	At time.Time

	// CPU is the average busy percentage across cores since the last sample.
	CPU     float64
	PerCore []float64
	Cores   int
	Load    [3]float64

	Mem  Memory
	Swap Memory
	// MemParts is where Mem goes.
	MemParts MemParts

	Disks []Disk
	// Stuck are the ones that are mounted but don't answer.
	Stuck    []StuckDisk `json:",omitempty"`
	IO       DiskIO
	Net      Net
	Host     Host
	Sessions []Session
	Procs    int
}

// Memory is RAM or swap. Used counts what isn't available, so caches the
// kernel would give back don't make the server look full.
type Memory struct {
	Total, Used, Available uint64
	Percent                float64
}

// Disk is one mounted filesystem.
type Disk struct {
	Mount, Device, FSType string
	Total, Used, Free     uint64
	Percent, InodePercent float64
}

// StuckDisk is a mounted filesystem that can't be asked how full it is.
type StuckDisk struct {
	Mount, Device, FSType string
	// Err says why, as what it does: "isn't answering".
	Err string
}

// DiskIO is what's being read from and written to the physical disks,
// summed over them.
type DiskIO struct {
	// ReadRate and WriteRate are bytes per second; Ready is false until
	// there have been two samples to compare.
	ReadRate, WriteRate   float64
	ReadTotal, WriteTotal uint64
	// Busy is the share of the time the busiest disk had work to do, 0–100.
	Busy    float64
	Ready   bool
	Devices []string
}

// Net is traffic summed over the real network interfaces.
type Net struct {
	// RxRate and TxRate are bytes per second; Ready is false until there
	// have been two samples to compare.
	RxRate, TxRate   float64
	RxTotal, TxTotal uint64
	Ready            bool
	Interfaces       []string
}

// Host describes the machine.
type Host struct {
	Hostname, OS, Kernel, Arch string
	Boot                       time.Time
	Uptime                     time.Duration
	Virtualization             string
}

// Session is a logged-in user.
type Session struct {
	ID                   string // logind session, empty from utmp
	User, Terminal, From string
	Started              time.Time
}

type cpuTick struct {
	busy, total uint64
}

type mountSpec struct {
	device, mount, fstype string
}

// procFiles holds persistent open file descriptors to /proc so each 1-second
// tick reuses them with seek(0)+read into a scratch buffer instead of
// open+fstat+alloc+close per file.
type procFiles struct {
	stat, load, mem, disk, net, mounts, procDir int
}

func (f *procFiles) closeAll() {
	for _, fd := range []int{f.stat, f.load, f.mem, f.disk, f.net, f.mounts, f.procDir} {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	}
}

func openRO(path string) int {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1
	}
	return fd
}

func openDirRO(path string) int {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1
	}
	return fd
}

// Collector takes snapshots. Rates are computed between consecutive calls,
// so keep one Collector for the life of the program.
type Collector struct {
	mu sync.Mutex

	fds  *procFiles
	buf  []byte
	dbuf []byte

	prevCPU []cpuTick

	host     Host
	haveHost bool

	prevRx, prevTx uint64
	prevAt         time.Time

	prevIO     map[string]diskCount
	nextIO     map[string]diskCount
	prevIOAt   time.Time
	wholeCache map[string]bool

	mountsAt   time.Time
	realMounts []mountSpec
	tmpMounts  []string
	// stacks are the network interfaces made of others.
	stacks   map[string]bool
	stacksAt time.Time
	// waiting are the mounts that were asked and haven't answered.
	waiting map[string]chan diskAnswer

	sessionsCache []Session
	sessionsAt    time.Time
	sessionsOpen  string
}

// NewCollector returns a collector primed so its first CPU reading is
// meaningful.
func NewCollector() *Collector {
	fds := &procFiles{
		stat:    openRO("/proc/stat"),
		load:    openRO("/proc/loadavg"),
		mem:     openRO("/proc/meminfo"),
		disk:    openRO("/proc/diskstats"),
		net:     openRO("/proc/net/dev"),
		mounts:  openRO("/proc/self/mounts"),
		procDir: openDirRO("/proc"),
	}
	c := &Collector{
		fds:        fds,
		buf:        make([]byte, 16<<10),
		dbuf:       make([]byte, 32<<10),
		wholeCache: make(map[string]bool, 16),
	}
	runtime.AddCleanup(c, func(f *procFiles) { f.closeAll() }, fds)
	// Prime counters so the first snapshot already has rates.
	now := time.Now()
	_, _ = c.cpuPercent()
	c.diskIO(now)
	c.network(now)
	return c
}

// readFD reads a /proc file from offset 0 into c.buf without allocating.
func (c *Collector) readFD(fd int) ([]byte, bool) {
	if fd < 0 {
		return nil, false
	}
	if _, err := syscall.Seek(fd, 0, 0); err != nil {
		return nil, false
	}
	n := 0
	for {
		if n == len(c.buf) {
			c.buf = append(c.buf, make([]byte, len(c.buf))...)
		}
		k, err := syscall.Read(fd, c.buf[n:])
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, false
		}
		if k == 0 {
			return c.buf[:n], true
		}
		n += k
	}
}

// CollectInstant takes an immediate snapshot of instantaneous readings (host,
// memory, swap, disks, load, procs, sessions) without advancing the rate
// baselines (CPU/IO/Net) primed by NewCollector. Used on TUI launch so frame 1
// renders immediately without waiting for the 50 ms rate settle window.
func (c *Collector) CollectInstant(ctx context.Context) Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	s := Snapshot{At: now, Cores: runtime.NumCPU()}
	if len(c.prevCPU) > 0 {
		s.Cores = len(c.prevCPU)
	}
	s.Load = c.loadAvg()
	s.Procs = c.countProcs()
	if data, ok := c.readFD(c.fds.mem); ok {
		if m := parseMemInfoAll(data); m.ok {
			s.Mem, s.Swap, s.MemParts = m.mem, m.swap, m.parts
		}
	}
	s.Disks, s.Stuck, s.MemParts.InMemory = c.disksAndTmpfs(now)
	if len(c.prevIO) > 0 {
		s.IO.Devices = make([]string, 0, len(c.prevIO))
		for name := range c.prevIO {
			s.IO.Devices = append(s.IO.Devices, name)
		}
		sort.Strings(s.IO.Devices)
	}
	s.Host = c.hostInfo(ctx, now)
	s.Sessions = c.sessions(ctx, now)
	return s
}

// Collect takes a snapshot. Readings that fail are left at zero rather than
// failing the whole sample.
func (c *Collector) Collect(ctx context.Context) Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	s := Snapshot{At: now}

	if avg, per := c.cpuPercent(); len(per) > 0 {
		s.CPU, s.PerCore = avg, per
	}
	s.Cores = len(s.PerCore)
	if s.Cores == 0 {
		s.Cores = runtime.NumCPU()
	}
	s.Load = c.loadAvg()
	s.Procs = c.countProcs()
	if data, ok := c.readFD(c.fds.mem); ok {
		if m := parseMemInfoAll(data); m.ok {
			s.Mem, s.Swap, s.MemParts = m.mem, m.swap, m.parts
		}
	}
	s.Disks, s.Stuck, s.MemParts.InMemory = c.disksAndTmpfs(now)
	s.IO = c.diskIO(now)
	s.Net = c.network(now)
	s.Host = c.hostInfo(ctx, now)
	s.Sessions = c.sessions(ctx, now)
	return s
}

func (c *Collector) cpuPercent() (avg float64, perCore []float64) {
	data, ok := c.readFD(c.fds.stat)
	if !ok {
		return 0, nil
	}
	var cur []cpuTick
	if cap(c.prevCPU) > 0 {
		cur = make([]cpuTick, 0, len(c.prevCPU))
	}
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		if len(line) < 5 || line[0] != 'c' || line[1] != 'p' || line[2] != 'u' {
			if len(cur) > 0 {
				break // cpu lines are always first in /proc/stat
			}
			continue
		}
		if line[3] < '0' || line[3] > '9' {
			continue // skip aggregate "cpu " line
		}
		// Skip "cpuN"
		i := 4
		for i < len(line) && line[i] != ' ' {
			i++
		}
		rest := line[i:]
		var fields [10]uint64
		nf := 0
		for nf < len(fields) {
			var tok []byte
			var ok bool
			tok, rest, ok = nextField(rest)
			if !ok {
				break
			}
			fields[nf] = parseUintDirect(tok)
			nf++
		}
		if nf < 4 {
			continue
		}
		// user, nice, system, idle, iowait, irq, softirq, steal
		idle := fields[3] + fields[4]
		total := fields[0] + fields[1] + fields[2] + fields[3] + fields[4] + fields[5] + fields[6] + fields[7]
		busy := total - min(idle, total)
		cur = append(cur, cpuTick{busy: busy, total: total})
	}
	if len(cur) == 0 {
		return 0, nil
	}
	perCore = make([]float64, len(cur))
	if len(c.prevCPU) == len(cur) {
		var sum float64
		for i, t := range cur {
			prev := c.prevCPU[i]
			dt := t.total - prev.total
			if t.total > prev.total && t.busy >= prev.busy && dt > 0 {
				p := float64(t.busy-prev.busy) / float64(dt) * 100
				if p > 100 {
					p = 100
				}
				perCore[i] = p
				sum += p
			}
		}
		avg = sum / float64(len(cur))
	}
	c.prevCPU = append(c.prevCPU[:0], cur...)
	return avg, perCore
}

func (c *Collector) loadAvg() (l [3]float64) {
	data, ok := c.readFD(c.fds.load)
	if !ok {
		return l
	}
	rest := data
	for i := range 3 {
		tok, next, ok := nextField(rest)
		if !ok {
			break
		}
		l[i] = parseFloatDirect(tok)
		rest = next
	}
	return l
}

// countProcs counts numeric PID directories in /proc using getdents64 on the
// cached /proc dirfd (zero string allocations; counts processes, not threads).
func (c *Collector) countProcs() int {
	if c.fds == nil || c.fds.procDir < 0 {
		return countProcs()
	}
	if _, err := syscall.Seek(c.fds.procDir, 0, 0); err != nil {
		return countProcs()
	}
	if len(c.dbuf) == 0 {
		c.dbuf = make([]byte, 32<<10)
	}
	total := 0
	for {
		n, err := syscall.ReadDirent(c.fds.procDir, c.dbuf)
		if err != nil || n <= 0 {
			break
		}
		buf := c.dbuf[:n]
		for len(buf) >= 19 {
			reclen := int(binary.NativeEndian.Uint16(buf[16:18]))
			if reclen <= 0 || reclen > len(buf) {
				break
			}
			name := buf[19:reclen]
			if len(name) > 0 && name[0] >= '1' && name[0] <= '9' {
				allDig := true
				for _, ch := range name {
					if ch == 0 {
						break
					}
					if ch < '0' || ch > '9' {
						allDig = false
						break
					}
				}
				if allDig {
					total++
				}
			}
			buf = buf[reclen:]
		}
	}
	return total
}

func parseUintDirect(b []byte) uint64 {
	var n uint64
	for _, ch := range b {
		if ch < '0' || ch > '9' {
			break
		}
		n = n*10 + uint64(ch-'0')
	}
	return n
}

func parseFloatDirect(b []byte) float64 {
	var whole, frac uint64
	scale := 1.0
	dot := false
	for _, ch := range b {
		if ch == '.' {
			dot = true
			continue
		}
		if ch < '0' || ch > '9' {
			break
		}
		if dot {
			frac = frac*10 + uint64(ch-'0')
			scale *= 10
		} else {
			whole = whole*10 + uint64(ch-'0')
		}
	}
	return float64(whole) + float64(frac)/scale
}

func percent(part, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

// Filesystems that aren't real storage.
var skipFS = map[string]bool{
	"tmpfs": true, "devtmpfs": true, "squashfs": true, "overlay": true,
	"efivarfs": true, "ramfs": true, "nsfs": true, "fuse.lxcfs": true,
	"proc": true, "sysfs": true, "cgroup": true, "cgroup2": true,
	"devpts": true, "mqueue": true, "hugetlbfs": true, "debugfs": true,
	"tracefs": true, "securityfs": true, "pstore": true, "autofs": true,
	"bpf": true, "configfs": true, "fusectl": true, "rpc_pipefs": true,
	"binfmt_misc": true,
}

func skipMount(mount string) bool {
	for _, dir := range []string{"/snap", "/var/lib/docker", "/run", "/sys", "/proc", "/dev"} {
		if strings.HasPrefix(mount, dir+"/") {
			return true
		}
	}
	return mount == "/sys" || mount == "/proc" || mount == "/dev"
}

// realStorageFS lists non-block filesystems that still represent real storage
// (e.g. ZFS pools, network shares, VM host mounts) even when their mount
// source does not begin with "/".
var realStorageFS = map[string]bool{
	"zfs": true, "nfs": true, "nfs4": true, "cifs": true, "smb3": true,
	"virtiofs": true, "9p": true, "ceph": true, "glusterfs": true,
	"fuse.sshfs": true, "fuse.s3fs": true, "fuse.rclone": true, "bcachefs": true,
}

var (
	blockFSOnce sync.Once
	blockFSMap  map[string]bool
)

func kernelBlockFS() map[string]bool {
	blockFSOnce.Do(func() {
		blockFSMap = make(map[string]bool, 16)
		data, err := os.ReadFile("/proc/filesystems")
		if err != nil {
			return
		}
		for len(data) > 0 {
			line := data
			if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
				line, data = data[:nl], data[nl+1:]
			} else {
				data = nil
			}
			// Lines starting with "nodev" are pseudo/virtual filesystems.
			if bytes.HasPrefix(line, []byte("nodev")) {
				continue
			}
			if tok, _, ok := nextField(line); ok {
				blockFSMap[string(tok)] = true
			}
		}
	})
	return blockFSMap
}

func isRealStorageMount(dev []byte, fs string) bool {
	if skipFS[fs] {
		return false
	}
	if len(dev) > 0 && dev[0] == '/' {
		return true
	}
	return realStorageFS[fs] || kernelBlockFS()[fs]
}

// refreshMounts reads /proc/self/mounts once every 5 seconds and extracts both
// physical mounts and tmpfs mounts in a single pass.
func (c *Collector) refreshMounts(now time.Time) {
	if !c.mountsAt.IsZero() && now.Sub(c.mountsAt) < 5*time.Second {
		return
	}
	data, ok := c.readFD(c.fds.mounts)
	if !ok {
		return
	}
	c.mountsAt = now
	c.realMounts = c.realMounts[:0]
	c.tmpMounts = c.tmpMounts[:0]
	seenDev := make(map[string]bool, 8)
	seenTmp := make(map[string]bool, 8)
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		devB, rest, ok := nextField(line)
		if !ok {
			continue
		}
		mntB, rest, ok := nextField(rest)
		if !ok {
			continue
		}
		fsB, _, ok := nextField(rest)
		if !ok {
			continue
		}
		if string(fsB) == "tmpfs" {
			mnt := string(mntB)
			if !seenTmp[mnt] {
				seenTmp[mnt] = true
				if strings.Contains(mnt, `\040`) {
					mnt = strings.ReplaceAll(mnt, `\040`, " ")
				}
				c.tmpMounts = append(c.tmpMounts, mnt)
			}
			continue
		}
		fs := string(fsB)
		if !isRealStorageMount(devB, fs) {
			continue
		}
		mnt := string(mntB)
		if strings.Contains(mnt, `\040`) {
			mnt = strings.ReplaceAll(mnt, `\040`, " ")
		}
		dev := string(devB)
		if skipMount(mnt) || seenDev[dev] {
			continue
		}
		seenDev[dev] = true
		c.realMounts = append(c.realMounts, mountSpec{device: dev, mount: mnt, fstype: fs})
	}
	sort.SliceStable(c.realMounts, func(i, j int) bool {
		if c.realMounts[i].mount == "/" || c.realMounts[j].mount == "/" {
			return c.realMounts[i].mount == "/"
		}
		return c.realMounts[i].mount < c.realMounts[j].mount
	})
}

// statfs is how a filesystem is asked; tests replace it.
var statfs = syscall.Statfs

type diskAnswer struct {
	st  syscall.Statfs_t
	err error
}

// diskWait is how long a filesystem gets to answer the first time.
const diskWait = 2 * time.Second

// errNoAnswer is a filesystem that takes longer than that.
var errNoAnswer = errors.New("no answer")

// mayHang reports whether a filesystem asks a server or a program, either of
// which can be gone. Those on a disk answer from memory.
func mayHang(fs string) bool {
	switch fs {
	case "nfs", "nfs4", "cifs", "smb3", "9p", "virtiofs", "ceph", "glusterfs":
		return true
	}
	return strings.HasPrefix(fs, "fuse")
}

// ask asks a filesystem how full it is. One that never answers holds up
// whoever asks for good, so it's only asked once and then left to it: until
// it does, that's its answer.
func (c *Collector) ask(m mountSpec) (st syscall.Statfs_t, err error) {
	if !mayHang(m.fstype) {
		err = statfs(m.mount, &st)
		return st, err
	}
	ch, asked := c.waiting[m.mount]
	if asked {
		select {
		case a := <-ch:
			delete(c.waiting, m.mount)
			return a.st, a.err
		default:
			return st, errNoAnswer
		}
	}
	ch = make(chan diskAnswer, 1)
	go func(statfs func(string, *syscall.Statfs_t) error) {
		var a diskAnswer
		a.err = statfs(m.mount, &a.st)
		ch <- a
	}(statfs)
	timer := time.NewTimer(diskWait)
	defer timer.Stop()
	select {
	case a := <-ch:
		return a.st, a.err
	case <-timer.C:
		if c.waiting == nil {
			c.waiting = map[string]chan diskAnswer{}
		}
		c.waiting[m.mount] = ch
		return st, errNoAnswer
	}
}

// stuckWord says what's wrong with a filesystem, or "" when it's only that
// this account can't see it, or that it's gone since.
func stuckWord(err error) string {
	switch {
	case errors.Is(err, errNoAnswer), errors.Is(err, syscall.ETIMEDOUT):
		return "isn't answering"
	case errors.Is(err, syscall.ESTALE), errors.Is(err, syscall.ENOTCONN), errors.Is(err, syscall.EHOSTDOWN), errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ECONNABORTED):
		return "has lost its connection"
	case errors.Is(err, syscall.EIO):
		return "can't be read"
	}
	return ""
}

func (c *Collector) disksAndTmpfs(now time.Time) ([]Disk, []StuckDisk, []Folder) {
	c.refreshMounts(now)
	var out []Disk
	var stuck []StuckDisk
	for _, m := range c.realMounts {
		st, err := c.ask(m)
		if err != nil {
			if word := stuckWord(err); word != "" {
				stuck = append(stuck, StuckDisk{Mount: m.mount, Device: m.device, FSType: m.fstype, Err: word})
			}
			continue
		}
		if st.Blocks == 0 {
			continue
		}
		bsize := uint64(st.Bsize)
		total := st.Blocks * bsize
		free := st.Bavail * bsize
		used := (st.Blocks - st.Bfree) * bsize
		var usedPct float64
		if used+free > 0 {
			usedPct = float64(used) / float64(used+free) * 100
		}
		var inodePct float64
		if st.Files > 0 && st.Files >= st.Ffree {
			inodePct = float64(st.Files-st.Ffree) / float64(st.Files) * 100
		}
		out = append(out, Disk{
			Mount: m.mount, Device: m.device, FSType: m.fstype,
			Total: total, Used: used, Free: free,
			Percent: usedPct, InodePercent: inodePct,
		})
	}
	var folders []Folder
	for _, mnt := range c.tmpMounts {
		if n, ok := statfsUsed(mnt); ok && n >= 1<<20 {
			folders = append(folders, Folder{Mount: mnt, Used: n})
		}
	}
	sort.SliceStable(folders, func(i, j int) bool { return folders[i].Used > folders[j].Used })
	return out, stuck, folders
}

// diskCount is one disk's line of /proc/diskstats: bytes since boot, and
// the milliseconds it has spent with work to do.
type diskCount struct {
	read, written, busyMs uint64
}

// stackedDiskBytes reports block devices that aren't hardware: memory-backed
// ones, and ones built on other disks, whose work is counted there.
func stackedDiskBytes(name []byte) bool {
	switch {
	case len(name) >= 4 && (bytes.HasPrefix(name, []byte("loop")) || bytes.HasPrefix(name, []byte("zram"))):
		return true
	case len(name) >= 3 && (bytes.HasPrefix(name, []byte("ram")) || bytes.HasPrefix(name, []byte("dm-")) || bytes.HasPrefix(name, []byte("nbd"))):
		return true
	case len(name) >= 2 && (bytes.HasPrefix(name, []byte("md")) || bytes.HasPrefix(name, []byte("sr")) || bytes.HasPrefix(name, []byte("fd"))):
		return true
	}
	return false
}

// parseDiskstats reads /proc/diskstats, keeping the devices whole says
// are disks rather than partitions of one.
func parseDiskstats(data string, whole func(name string) bool) map[string]diskCount {
	out := map[string]diskCount{}
	parseDiskstatsBytes([]byte(data), whole, out)
	return out
}

func parseDiskstatsBytes(data []byte, whole func(name string) bool, out map[string]diskCount) {
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		_, rest, ok := nextField(line) // major
		if !ok {
			continue
		}
		_, rest, ok = nextField(rest) // minor
		if !ok {
			continue
		}
		nameB, rest, ok := nextField(rest) // name
		if !ok || stackedDiskBytes(nameB) {
			continue
		}
		name := string(nameB)
		if !whole(name) {
			continue
		}
		var readSec, writeSec, busyMs uint64
		valid := true
		for idx := 3; idx <= 12; idx++ {
			var tok []byte
			tok, rest, ok = nextField(rest)
			if !ok {
				valid = false
				break
			}
			switch idx {
			case 5:
				readSec = parseUintDirect(tok)
			case 9:
				writeSec = parseUintDirect(tok)
			case 12:
				busyMs = parseUintDirect(tok)
			}
		}
		if !valid {
			continue
		}
		// Sectors here are 512 bytes whatever the disk's own are.
		out[name] = diskCount{read: readSec * 512, written: writeSec * 512, busyMs: busyMs}
	}
}

func (c *Collector) isWholeDisk(name string) bool {
	if v, ok := c.wholeCache[name]; ok {
		return v
	}
	_, err := os.Stat("/sys/block/" + name)
	v := err == nil
	c.wholeCache[name] = v
	return v
}

func (c *Collector) diskIO(now time.Time) DiskIO {
	data, ok := c.readFD(c.fds.disk)
	if !ok {
		return DiskIO{}
	}
	if c.nextIO == nil {
		c.nextIO = make(map[string]diskCount, 4)
	} else {
		clear(c.nextIO)
	}
	parseDiskstatsBytes(data, c.isWholeDisk, c.nextIO)
	io := rates(c.prevIO, c.nextIO, now.Sub(c.prevIOAt))
	c.prevIO, c.nextIO = c.nextIO, c.prevIO
	c.prevIOAt = now
	return io
}

// rates compares two readings of the disks taken dt apart. A disk that
// wasn't in the first one, or whose counters went backwards, adds to the
// totals but not to the rates.
func rates(prev, cur map[string]diskCount, dt time.Duration) DiskIO {
	var io DiskIO
	for name, n := range cur {
		io.Devices = append(io.Devices, name)
		io.ReadTotal += n.read
		io.WriteTotal += n.written
		p, ok := prev[name]
		if !ok || dt <= 0 || n.read < p.read || n.written < p.written || n.busyMs < p.busyMs {
			continue
		}
		io.Ready = true
		io.ReadRate += float64(n.read-p.read) / dt.Seconds()
		io.WriteRate += float64(n.written-p.written) / dt.Seconds()
		io.Busy = max(io.Busy, min(float64(n.busyMs-p.busyMs)/(dt.Seconds()*1000)*100, 100))
	}
	sort.Strings(io.Devices)
	return io
}

// virtualInterface reports interfaces whose traffic is already counted on
// a physical one, or never leaves the machine.
func virtualInterface(name string) bool {
	if name == "lo" {
		return true
	}
	for _, prefix := range []string{"veth", "docker", "br-", "virbr", "cni", "flannel", "wg", "tun", "tailscale"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// netClass is where the kernel says what an interface is; tests replace it.
var netClass = "/sys/class/net"

// stackedFor is how long it's believed what an interface is made of.
const stackedFor = 30 * time.Second

// stacked reports whether an interface is made of others that are counted
// themselves, like a bond of two network cards, a bridge with one in it, or a
// VLAN on one: what it carries is what they do.
func (c *Collector) stacked(name string, now time.Time) bool {
	if now.Sub(c.stacksAt) > stackedFor || c.stacks == nil {
		c.stacks, c.stacksAt = map[string]bool{}, now
	}
	on, known := c.stacks[name]
	if !known {
		lower, _ := filepath.Glob(filepath.Join(netClass, name, "lower_*"))
		on = slices.ContainsFunc(lower, func(l string) bool {
			return !virtualInterface(strings.TrimPrefix(filepath.Base(l), "lower_"))
		})
		c.stacks[name] = on
	}
	return on
}

func (c *Collector) network(now time.Time) Net {
	data, ok := c.readFD(c.fds.net)
	if !ok {
		return Net{}
	}
	var n Net
	// Skip the two header lines of /proc/net/dev.
	for lineNo := 0; len(data) > 0; lineNo++ {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		if lineNo < 2 {
			continue
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		nameB := bytes.TrimSpace(line[:colon])
		if len(nameB) == 0 {
			continue
		}
		name := string(nameB)
		if virtualInterface(name) || c.stacked(name, now) {
			continue
		}
		rest := line[colon+1:]
		// Field 0 is rx_bytes, field 8 is tx_bytes.
		var rx, tx uint64
		for idx := 0; idx <= 8; idx++ {
			tok, next, ok := nextField(rest)
			if !ok {
				break
			}
			if idx == 0 {
				rx = parseUintDirect(tok)
			} else if idx == 8 {
				tx = parseUintDirect(tok)
			}
			rest = next
		}
		n.RxTotal += rx
		n.TxTotal += tx
		n.Interfaces = append(n.Interfaces, name)
	}
	if !c.prevAt.IsZero() {
		if dt := now.Sub(c.prevAt).Seconds(); dt > 0 && n.RxTotal >= c.prevRx && n.TxTotal >= c.prevTx {
			n.RxRate = float64(n.RxTotal-c.prevRx) / dt
			n.TxRate = float64(n.TxTotal-c.prevTx) / dt
			n.Ready = true
		}
	}
	c.prevRx, c.prevTx, c.prevAt = n.RxTotal, n.TxTotal, now
	return n
}

func (c *Collector) hostInfo(_ context.Context, now time.Time) Host {
	if !c.haveHost {
		hostname, _ := os.Hostname()
		var uts syscall.Utsname
		var kernel, arch string
		if syscall.Uname(&uts) == nil {
			kernel = int8String(uts.Release[:])
			arch = int8String(uts.Machine[:])
		}
		if arch == "" {
			arch = runtime.GOARCH
		}
		c.host = Host{
			Hostname:       hostname,
			OS:             prettyOS("", ""),
			Kernel:         kernel,
			Arch:           arch,
			Boot:           bootTime(),
			Virtualization: detectVirt(),
		}
		c.haveHost = true
	}
	h := c.host
	if !h.Boot.IsZero() {
		h.Uptime = now.Sub(h.Boot)
	}
	return h
}

func int8String[T ~int8 | ~uint8](b []T) string {
	out := make([]byte, 0, len(b))
	for _, c := range b {
		if c == 0 {
			break
		}
		out = append(out, byte(c))
	}
	return string(out)
}

// detectVirt identifies common Linux virtualization guests from sysfs/procfs
// without spawning subprocesses or importing gopsutil.
func detectVirt() string {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "docker"
	}
	for _, path := range []string{"/sys/class/dmi/id/product_name", "/sys/class/dmi/id/sys_vendor", "/sys/hypervisor/type"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		s := strings.ToLower(strings.TrimSpace(string(data)))
		switch {
		case strings.Contains(s, "kvm"), strings.Contains(s, "qemu"):
			return "kvm"
		case strings.Contains(s, "vmware"):
			return "vmware"
		case strings.Contains(s, "virtualbox"):
			return "vbox"
		case strings.Contains(s, "xen"):
			return "xen"
		case strings.Contains(s, "microsoft"):
			return "hyperv"
		case strings.Contains(s, "bochs"):
			return "bochs"
		case strings.Contains(s, "hetzner"), strings.Contains(s, "digitalocean"), strings.Contains(s, "google"), strings.Contains(s, "amazon"):
			return "kvm"
		}
	}
	return ""
}

// prettyOS prefers os-release's PRETTY_NAME, like "Debian GNU/Linux 13 (trixie)".
func prettyOS(platform, version string) string {
	if f, err := os.Open("/etc/os-release"); err == nil {
		defer f.Close()
		var id, ver string
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := scanner.Text()
			if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
				return strings.Trim(v, `"'`)
			}
			if v, ok := strings.CutPrefix(line, "ID="); ok {
				id = strings.Trim(v, `"'`)
			}
			if v, ok := strings.CutPrefix(line, "VERSION_ID="); ok {
				ver = strings.Trim(v, `"'`)
			}
		}
		if platform == "" {
			platform, version = id, ver
		}
	}
	return strings.TrimSpace(platform + " " + version)
}

// sessions lists logged-in users. Newer systems (Debian 13 and later) have
// no utmp, so systemd-logind is asked first; it's cached briefly because it
// means running loginctl.
func (c *Collector) sessions(ctx context.Context, now time.Time) []Session {
	ago := now.Sub(c.sessionsAt)
	if ago < 10*time.Second {
		return c.sessionsCache
	}
	// systemd has a file for each session. While they're the same ones
	// there's nothing to ask, but once a minute it's asked all the same.
	open := openSessions("/run/systemd/sessions")
	if open != "" && open == c.sessionsOpen && ago < time.Minute {
		return c.sessionsCache
	}
	list := Sessions(ctx)
	c.sessionsCache, c.sessionsAt, c.sessionsOpen = list, now, open
	return list
}

// openSessions are the names of the sessions' files, or "" without any.
func openSessions(dir string) string {
	list, _ := os.ReadDir(dir)
	var out strings.Builder
	for _, e := range list {
		out.WriteString(e.Name() + " ")
	}
	return out.String()
}

// Sessions are the logged-in users, asked for now.
func Sessions(ctx context.Context) []Session {
	list, err := logindSessions(ctx)
	if err != nil {
		list = utmpSessions(ctx)
	}
	return list
}

func logindSessions(ctx context.Context) ([]Session, error) {
	if list, err := logindSessionsDBus(ctx); err == nil {
		return list, nil
	}
	out, err := exec.CommandContext(ctx, "loginctl", "list-sessions", "--json=short").Output()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Session string `json:"session"`
		Class   string `json:"class"`
	}
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range rows {
		if r.Class == "user" {
			ids = append(ids, r.Session)
		}
	}
	if len(ids) == 0 {
		return []Session{}, nil
	}
	args := append([]string{"show-session"}, ids...)
	args = append(args, "-p", "Id", "-p", "Name", "-p", "TTY", "-p", "RemoteHost", "-p", "Service", "-p", "Type", "-p", "Timestamp")
	out, err = exec.CommandContext(ctx, "loginctl", args...).Output()
	if err != nil {
		return nil, err
	}
	return parseLogind(string(out)), nil
}

var wantSessionProps = map[string]bool{
	"Class":      true,
	"Id":         true,
	"Name":       true,
	"TTY":        true,
	"RemoteHost": true,
	"Service":    true,
	"Type":       true,
	"Timestamp":  true,
}

func logindSessionsDBus(ctx context.Context) ([]Session, error) {
	reply, err := dbus.System().Call(ctx, dbus.CallSpec{
		Dest:      "org.freedesktop.login1",
		Path:      "/org/freedesktop/login1",
		Interface: "org.freedesktop.login1.Manager",
		Member:    "ListSessions",
	})
	if err != nil {
		return nil, err
	}
	dec := dbus.NewDecoder(reply.Body, reply.Order)
	end, err := dec.ArrayStart(8)
	if err != nil {
		return nil, err
	}
	var paths []dbus.ObjectPath
	for dec.Pos() < end {
		if err := dec.Align(8); err != nil {
			return nil, err
		}
		if _, err := dec.String(); err != nil { // id
			return nil, err
		}
		if _, err := dec.Uint32(); err != nil { // uid
			return nil, err
		}
		if _, err := dec.String(); err != nil { // user
			return nil, err
		}
		if _, err := dec.String(); err != nil { // seat
			return nil, err
		}
		path, err := dec.String()
		if err != nil {
			return nil, err
		}
		paths = append(paths, dbus.ObjectPath(path))
	}
	if len(paths) == 0 {
		return []Session{}, nil
	}
	var arg dbus.Encoder
	arg.String("org.freedesktop.login1.Session")
	body := arg.Bytes()
	specs := make([]dbus.CallSpec, len(paths))
	for i, p := range paths {
		specs[i] = dbus.CallSpec{
			Dest:      "org.freedesktop.login1",
			Path:      p,
			Interface: "org.freedesktop.DBus.Properties",
			Member:    "GetAll",
			Signature: "s",
			Body:      body,
		}
	}
	replies, err := dbus.System().CallBatch(ctx, specs)
	if err != nil {
		return nil, err
	}
	list := []Session{}
	for _, r := range replies {
		if r.Err != nil {
			continue
		}
		p, err := dbus.NewDecoder(r.Body, r.Order).PropMap(wantSessionProps)
		if err != nil {
			continue
		}
		if cls, _ := p["Class"].(string); cls != "user" {
			continue
		}
		typ, _ := p["Type"].(string)
		switch typ {
		case "tty", "x11", "wayland", "mir":
		default:
			continue
		}
		id, _ := p["Id"].(string)
		name, _ := p["Name"].(string)
		tty, _ := p["TTY"].(string)
		remote, _ := p["RemoteHost"].(string)
		svc, _ := p["Service"].(string)
		s := Session{ID: id, User: name, Terminal: tty, From: remote}
		if s.Terminal == "" {
			s.Terminal = svc
		}
		if ts, ok := p["Timestamp"].(uint64); ok && ts > 0 {
			s.Started = time.UnixMicro(int64(ts))
		}
		list = append(list, s)
	}
	return list, nil
}

// parseLogind reads `loginctl show-session` output for several sessions,
// which comes as blocks separated by blank lines. Sessions without a
// terminal (background jobs, lingering services) are skipped, like who does.
func parseLogind(out string) []Session {
	list := []Session{}
	for _, chunk := range strings.Split(strings.TrimSpace(out), "\n\n") {
		props := map[string]string{}
		for _, line := range strings.Split(chunk, "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				props[k] = v
			}
		}
		switch props["Type"] {
		case "tty", "x11", "wayland", "mir":
		default:
			continue
		}
		s := Session{ID: props["Id"], User: props["Name"], Terminal: props["TTY"], From: props["RemoteHost"]}
		if s.Terminal == "" {
			s.Terminal = props["Service"]
		}
		if t, err := time.Parse("Mon 2006-01-02 15:04:05 MST", props["Timestamp"]); err == nil {
			s.Started = t
		}
		list = append(list, s)
	}
	return list
}

// utmpSessions reads Linux /var/run/utmp records (384-byte struct utmp on
// 64-bit Linux) as a fallback on systems without systemd-logind.
func utmpSessions(_ context.Context) []Session {
	const (
		recSize     = 384
		userProcess = 7
	)
	data, err := os.ReadFile("/var/run/utmp")
	if err != nil || len(data) < recSize {
		return nil
	}
	cstr := func(b []byte) string {
		if i := bytes.IndexByte(b, 0); i >= 0 {
			b = b[:i]
		}
		return string(b)
	}
	var out []Session
	for off := 0; off+recSize <= len(data); off += recSize {
		rec := data[off : off+recSize]
		if binary.LittleEndian.Uint16(rec[0:2]) != userProcess {
			continue
		}
		term := cstr(rec[8:40])
		user := cstr(rec[44:76])
		host := cstr(rec[76:332])
		sec := int64(binary.LittleEndian.Uint32(rec[340:344]))
		if user == "" {
			continue
		}
		out = append(out, Session{User: user, Terminal: term, From: host, Started: time.Unix(sec, 0)})
	}
	return out
}

func countProcs() int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if name := e.Name(); e.IsDir() && name[0] >= '0' && name[0] <= '9' {
			n++
		}
	}
	return n
}
