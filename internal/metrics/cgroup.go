package metrics

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// cgroupRoot is where the kernel shows control groups; tests point it
// elsewhere.
var cgroupRoot = "/sys/fs/cgroup"

// ContainerCPU is the CPU time, in microseconds, a container has used
// since it started, read from its control group: cheaper than asking
// Docker, which takes seconds to measure. It knows where Docker puts
// containers with the systemd and the cgroupfs drivers, on both versions
// of control groups.
func ContainerCPU(id string) (uint64, bool) {
	for _, dir := range []string{
		filepath.Join(cgroupRoot, "system.slice", "docker-"+id+".scope"),
		filepath.Join(cgroupRoot, "docker", id),
	} {
		if data, err := os.ReadFile(filepath.Join(dir, "cpu.stat")); err == nil {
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
		if data, err := os.ReadFile(filepath.Join(dir, "cpuacct.usage")); err == nil {
			if ns, err := strconv.ParseUint(string(bytes.TrimSpace(data)), 10, 64); err == nil {
				return ns / 1000, true
			}
		}
	}
	return 0, false
}

func usageUsec(stat []byte) (uint64, bool) {
	sc := bufio.NewScanner(bytes.NewReader(stat))
	for sc.Scan() {
		name, val, ok := bytes.Cut(sc.Bytes(), []byte{' '})
		if ok && string(name) == "usage_usec" {
			v, err := strconv.ParseUint(string(val), 10, 64)
			return v, err == nil
		}
	}
	return 0, false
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

// ReadContainer reads a container's control group. It knows version 2 of
// control groups; ok is false on version 1, and for a container that has
// stopped.
func ReadContainer(id string) (u ContainerUse, ok bool) {
	for _, dir := range []string{
		filepath.Join(cgroupRoot, "system.slice", "docker-"+id+".scope"),
		filepath.Join(cgroupRoot, "docker", id),
	} {
		mem, ok := readNumber(filepath.Join(dir, "memory.current"))
		if !ok {
			continue
		}
		stat, err := os.ReadFile(filepath.Join(dir, "cpu.stat"))
		if err != nil {
			continue
		}
		if u.CPU, ok = usageUsec(stat); !ok {
			continue
		}
		if data, err := os.ReadFile(filepath.Join(dir, "memory.stat")); err == nil {
			idle := field(data, "inactive_file")
			mem -= min(idle, mem)
		}
		u.Mem = mem
		u.Limit, _ = readNumber(filepath.Join(dir, "memory.max")) // "max" isn't a number: no limit
		pids, _ := readNumber(filepath.Join(dir, "pids.current"))
		u.PIDs = int(pids)
		if data, err := os.ReadFile(filepath.Join(dir, "io.stat")); err == nil {
			u.Read, u.Written = ioBytes(data)
		}
		u.PID = firstPID(dir)
		return u, true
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
	var walk func(dir string)
	walk = func(dir string) {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			name, path := e.Name(), filepath.Join(dir, e.Name())
			if strings.HasSuffix(name, ".slice") {
				walk(path)
				continue
			}
			// What's inside a service, such as those of a user, is part of it.
			short, ok := strings.CutSuffix(name, ".service")
			if !ok {
				continue
			}
			mem, ok := readNumber(filepath.Join(path, "memory.current"))
			if !ok {
				continue
			}
			stat, err := os.ReadFile(filepath.Join(path, "cpu.stat"))
			if err != nil {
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

func readNumber(path string) (uint64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseUint(string(bytes.TrimSpace(data)), 10, 64)
	return n, err == nil
}

// field is the number after a name in a file of "name number" lines.
func field(data []byte, want string) uint64 {
	for line := range bytes.Lines(data) {
		if name, val, ok := bytes.Cut(bytes.TrimSpace(line), []byte{' '}); ok && string(name) == want {
			n, _ := strconv.ParseUint(string(val), 10, 64)
			return n
		}
	}
	return 0
}

// ioBytes adds up io.stat, which has a line for each disk.
func ioBytes(data []byte) (read, written uint64) {
	for _, f := range bytes.Fields(data) {
		name, val, ok := bytes.Cut(f, []byte{'='})
		if !ok {
			continue
		}
		n, _ := strconv.ParseUint(string(val), 10, 64)
		switch string(name) {
		case "rbytes":
			read += n
		case "wbytes":
			written += n
		}
	}
	return read, written
}

// firstPID is a process in the group, or in a group inside it, which is
// where containers that run systemd keep theirs.
func firstPID(dir string) int {
	if data, err := os.ReadFile(filepath.Join(dir, "cgroup.procs")); err == nil {
		if f := bytes.Fields(data); len(f) > 0 {
			n, _ := strconv.Atoi(string(f[0]))
			return n
		}
	}
	inside, _ := filepath.Glob(filepath.Join(dir, "*", "cgroup.procs"))
	for _, path := range inside {
		if pid := firstPID(filepath.Dir(path)); pid != 0 {
			return pid
		}
	}
	return 0
}
