package metrics

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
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
