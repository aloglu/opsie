package systemd

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Use is what a service uses: the CPU time in all, and the memory now.
type Use struct {
	CPU    time.Duration
	Memory uint64
}

// groups is where the kernel keeps its control groups.
var groups = "/sys/fs/cgroup"

// Uses reads what the running services use straight from the kernel, which
// is where systemd has it from too. It takes about a millisecond, where
// asking systemd takes a hundred. Services it can't read aren't in it.
func Uses(units []Unit) map[string]Use {
	out := map[string]Use{}
	for _, u := range units {
		if !u.Running() || u.Group == "" || u.Group == "/" || strings.Contains(u.Group, "..") {
			continue
		}
		mem, err := os.ReadFile(groups + u.Group + "/memory.current")
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(groups + u.Group + "/cpu.stat")
		if err != nil {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSpace(string(mem)), 10, 64)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(stat), "\n") {
			if v, ok := strings.CutPrefix(line, "usage_usec "); ok {
				if us, err := strconv.ParseInt(v, 10, 64); err == nil {
					out[u.Name] = Use{CPU: time.Duration(us) * time.Microsecond, Memory: n}
				}
			}
		}
	}
	return out
}
