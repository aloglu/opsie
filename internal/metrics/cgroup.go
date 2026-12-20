package metrics

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

// cgroupRoot is where the kernel shows control groups; tests point it
// elsewhere.
var cgroupRoot = "/sys/fs/cgroup"

// readSmallFile reads a small sysfs/cgroup file into buf using a single
// open/read/close sequence with zero heap allocations.
func readSmallFile(path string, buf []byte) ([]byte, bool) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, false
	}
	defer syscall.Close(fd)
	n := 0
	for n < len(buf) {
		k, err := syscall.Read(fd, buf[n:])
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, false
		}
		if k == 0 {
			return buf[:n], true
		}
		n += k
	}
	return buf[:n], true
}

// ContainerCPU is the CPU time, in microseconds, a container has used
// since it started, read from its control group: cheaper than asking
// Docker, which takes seconds to measure. It knows where Docker puts
// containers with the systemd and the cgroupfs drivers, on both versions
// of control groups.
func ContainerCPU(id string) (uint64, bool) {
	var buf [4096]byte
	for _, dir := range []string{
		filepath.Join(cgroupRoot, "system.slice", "docker-"+id+".scope"),
		filepath.Join(cgroupRoot, "docker", id),
	} {
		if data, ok := readSmallFile(dir+"/cpu.stat", buf[:]); ok {
			if v, ok := usageUsec(data); ok {
				return v, true
			}
		}
	}
	// Version 1 counts nanoseconds in a file of its own.
	for _, dir := range []string{
		filepath.Join(cgroupRoot, "cpu,cpuacct", "system.slice", "docker-"+id+".scope"),
		filepath.Join(cgroupRoot, "cpu,cpuacct", "docker", id),
		filepath.Join(cgroupRoot, "cpuacct", "docker", id),
	} {
		if data, ok := readSmallFile(dir+"/cpuacct.usage", buf[:]); ok {
			if ns, ok := parseTrimmedUint(data); ok {
				return ns / 1000, true
			}
		}
	}
	return 0, false
}

func usageUsec(stat []byte) (uint64, bool) {
	for len(stat) > 0 {
		line := stat
		if nl := bytes.IndexByte(stat, '\n'); nl >= 0 {
			line, stat = stat[:nl], stat[nl+1:]
		} else {
			stat = nil
		}
		if bytes.HasPrefix(line, []byte("usage_usec ")) {
			return parseTrimmedUint(line[len("usage_usec "):])
		}
	}
	return 0, false
}

func parseTrimmedUint(b []byte) (uint64, bool) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] < '0' || b[0] > '9' {
		return 0, false
	}
	var n uint64
	for _, ch := range b {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		n = n*10 + uint64(ch-'0')
	}
	return n, true
}

// ContainerUse is what a container uses now, read from its control group.
type ContainerUse struct {
	// CPU is the CPU time it has used since it started, in microseconds.
	CPU uint64
	// Mem is the memory it holds, without the files the kernel only keeps
	// in case they're read again, as Docker counts it. Limit is the most
	// it may have, or 0 when nothing but the server limits it.
	Mem, Limit uint64
	// Read and Written are bytes from and to the disks.
	Read, Written uint64
	PIDs          int
	// PID is one of its processes, for reading its network.
	PID int
}

// cgroupDirCache remembers which cgroup layout a running container uses so
// we don't probe both systemd and cgroupfs paths every second. Capped so
// ephemeral containers cannot grow it without bound in long-running daemons.
var (
	cgroupDirCache      sync.Map
	cgroupDirCacheCount atomic.Int32
)

const cgroupDirCacheMax = 512

func storeCgroupDir(id, dir string) {
	if cgroupDirCacheCount.Load() >= cgroupDirCacheMax {
		cgroupDirCache.Clear()
		cgroupDirCacheCount.Store(0)
	}
	if _, loaded := cgroupDirCache.LoadOrStore(id, dir); !loaded {
		cgroupDirCacheCount.Add(1)
	}
}

func deleteCgroupDir(id string) {
	if _, loaded := cgroupDirCache.LoadAndDelete(id); loaded {
		cgroupDirCacheCount.Add(-1)
	}
}

// ReadContainer reads a container's control group. It knows version 2 of
// control groups; ok is false on version 1, and for a container that has
// stopped.
func ReadContainer(id string) (u ContainerUse, ok bool) {
	var buf [4096]byte
	readFrom := func(dir string) (ContainerUse, bool) {
		var u ContainerUse
		memData, ok := readSmallFile(dir+"/memory.current", buf[:])
		if !ok {
			return u, false
		}
		mem, ok := parseTrimmedUint(memData)
		if !ok {
			return u, false
		}
		stat, ok := readSmallFile(dir+"/cpu.stat", buf[:])
		if !ok {
			return u, false
		}
		if u.CPU, ok = usageUsec(stat); !ok {
			return u, false
		}
		if data, ok := readSmallFile(dir+"/memory.stat", buf[:]); ok {
			idle := field(data, "inactive_file")
			mem -= min(idle, mem)
		}
		u.Mem = mem
		if data, ok := readSmallFile(dir+"/memory.max", buf[:]); ok {
			u.Limit, _ = parseTrimmedUint(data) // "max" isn't a number: no limit
		}
		if data, ok := readSmallFile(dir+"/pids.current", buf[:]); ok {
			pids, _ := parseTrimmedUint(data)
			u.PIDs = int(pids)
		}
		if data, ok := readSmallFile(dir+"/io.stat", buf[:]); ok {
			u.Read, u.Written = ioBytes(data)
		}
		u.PID = firstPID(dir, buf[:])
		return u, true
	}

	root := cgroupRoot
	if root == "/sys/fs/cgroup" {
		if cached, ok := cgroupDirCache.Load(id); ok {
			if u, ok := readFrom(cached.(string)); ok {
				return u, true
			}
			deleteCgroupDir(id)
		}
	}
	for _, dir := range []string{
		root + "/system.slice/docker-" + id + ".scope",
		root + "/docker/" + id,
	} {
		if u, ok := readFrom(dir); ok {
			if root == "/sys/fs/cgroup" {
				storeCgroupDir(id, dir)
			}
			return u, true
		}
	}
	return u, false
}

// ServiceUse is what one of the system's services uses now: its CPU time
// since it started, in microseconds, and its memory, both as systemd counts
// them.
type ServiceUse struct{ CPU, Mem uint64 }

// ReadServices reads the control groups of the services that run, by name
// without ".service". That's where systemd has its own numbers from, and
// costs far less than asking it. It knows version 2 of control groups, and
// finds nothing on version 1.
func ReadServices() map[string]ServiceUse {
	out := map[string]ServiceUse{}
	var buf [4096]byte
	var walk func(dir string)
	walk = func(dir string) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name := e.Name()
			if strings.HasSuffix(name, ".slice") {
				walk(dir + "/" + name)
				continue
			}
			// What's inside a service, such as those of a user, is part of it.
			short, ok := strings.CutSuffix(name, ".service")
			if !ok {
				continue
			}
			path := dir + "/" + name
			memData, ok := readSmallFile(path+"/memory.current", buf[:])
			if !ok {
				continue
			}
			mem, ok := parseTrimmedUint(memData)
			if !ok {
				continue
			}
			stat, ok := readSmallFile(path+"/cpu.stat", buf[:])
			if !ok {
				continue
			}
			if cpu, ok := usageUsec(stat); ok {
				out[short] = ServiceUse{CPU: cpu, Mem: mem}
			}
		}
	}
	walk(cgroupRoot)
	return out
}

// field is the number after a name in a file of "name number" lines.
func field(data []byte, want string) uint64 {
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		if len(line) > len(want) && line[len(want)] == ' ' && string(line[:len(want)]) == want {
			n, _ := parseTrimmedUint(line[len(want)+1:])
			return n
		}
	}
	return 0
}

// ioBytes adds up io.stat, which has a line for each disk.
func ioBytes(data []byte) (read, written uint64) {
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		rest := line
		for {
			tok, next, ok := nextField(rest)
			if !ok {
				break
			}
			rest = next
			if bytes.HasPrefix(tok, []byte("rbytes=")) {
				read += parseUintDirect(tok[7:])
			} else if bytes.HasPrefix(tok, []byte("wbytes=")) {
				written += parseUintDirect(tok[7:])
			}
		}
	}
	return read, written
}

// firstPID is a process in the group, or in a group inside it, which is
// where containers that run systemd keep theirs.
func firstPID(dir string, buf []byte) int {
	if data, ok := readSmallFile(dir+"/cgroup.procs", buf); ok {
		if tok, _, ok := nextField(data); ok {
			if n, err := strconv.Atoi(string(tok)); err == nil && n > 0 {
				return n
			}
		}
	}
	inside, _ := filepath.Glob(filepath.Join(dir, "*", "cgroup.procs"))
	for _, path := range inside {
		if pid := firstPID(filepath.Dir(path), buf); pid != 0 {
			return pid
		}
	}
	return 0
}
