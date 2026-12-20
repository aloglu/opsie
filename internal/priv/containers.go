package priv

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aloglu/opsie/internal/metrics"
)

// What containers use, read straight from the kernel. `docker stats` takes
// two seconds to answer because it waits between two readings of these
// same files; the helper remembers the last reading instead, so it answers
// at once.

const (
	// namesFor is how long the names of the running containers are
	// reused; one that stopped is noticed right away, as its control group
	// is gone.
	namesFor = 5 * time.Second
	// firstWait is between the two readings the first answer needs.
	firstWait = 200 * time.Millisecond
	// shortest and longest are how far apart two readings may be for the
	// CPU use between them to be what's used now.
	shortest = 150 * time.Millisecond
	longest  = 15 * time.Second
)

// containerCounts is a container's CPU time, as read at a moment, and the
// use worked out from it.
type containerCounts struct {
	cpu  uint64
	at   time.Time
	used float64
}

type containerReader struct {
	mu      sync.Mutex
	names   map[string]string // by ID
	namesAt time.Time
	last    map[string]containerCounts
}

var containers containerReader

func opDockerStats(ctx context.Context, _ map[string]string) (any, error) {
	list, ok, err := containers.read(ctx)
	if err != nil {
		return nil, err
	}
	if ok {
		return list, nil
	}
	// This server keeps its control groups some other way: Docker knows.
	out, err := output(ctx, "docker", "stats", "--no-stream", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	if list = ParseStats(out); list == nil {
		list = []Stats{}
	}
	containerNet(ctx, list)
	return list, nil
}

// read is what every running container uses; ok is false when none of
// their control groups can be read.
func (r *containerReader) read(ctx context.Context) (list []Stats, ok bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if time.Since(r.namesAt) > namesFor {
		if err := r.list(ctx); err != nil {
			return nil, false, err
		}
	}
	now := time.Now()
	for id := range r.names {
		if prev, ok := r.last[id]; !ok || now.Sub(prev.at) > longest {
			r.measure()
			select {
			case <-time.After(firstWait):
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
			break
		}
	}
	list, all := r.measure()
	if !all {
		// One has stopped since they were listed, or is only starting.
		if err := r.list(ctx); err != nil {
			return nil, false, err
		}
		list, _ = r.measure()
	}
	return list, len(list) > 0 || len(r.names) == 0, nil
}

// list asks Docker for the running containers.
func (r *containerReader) list(ctx context.Context) error {
	if list, err := listContainers(ctx, false); err == nil {
		r.names, r.namesAt = map[string]string{}, time.Now()
		for _, c := range list {
			if c.name != "" {
				r.names[c.id] = c.name
			}
		}
		r.forget()
		return nil
	}
	out, err := output(ctx, "docker", "ps", "--no-trunc", "--format", "{{.ID}} {{.Names}}")
	if err != nil {
		return err
	}
	r.names, r.namesAt = map[string]string{}, time.Now()
	for _, line := range strings.Split(out, "\n") {
		if id, names, ok := strings.Cut(strings.TrimSpace(line), " "); ok {
			// Links give a container more names, as other/name; its own
			// has no slash.
			for _, name := range strings.Split(names, ",") {
				if !strings.Contains(name, "/") {
					r.names[id] = name
					break
				}
			}
		}
	}
	r.forget()
	return nil
}

// forget drops the last readings of containers that are gone.
func (r *containerReader) forget() {
	for id := range r.last {
		if _, ok := r.names[id]; !ok {
			delete(r.last, id)
		}
	}
}

var (
	hostMemOnce sync.Once
	hostMemSize uint64
	hostNSOnce  sync.Once
	hostNetNS   string
)

func cachedMemTotal() uint64 {
	hostMemOnce.Do(func() {
		if data, err := os.ReadFile("/proc/meminfo"); err == nil {
			hostMemSize = memTotal(string(data))
		}
	})
	return hostMemSize
}

func cachedHostNetNS() string {
	hostNSOnce.Do(func() {
		hostNetNS, _ = os.Readlink("/proc/1/ns/net")
	})
	return hostNetNS
}

// measure reads every container once; all is false when one couldn't be.
func (r *containerReader) measure() (list []Stats, all bool) {
	if r.last == nil {
		r.last = map[string]containerCounts{}
	}
	total := cachedMemTotal()
	hostNS := cachedHostNetNS()
	list, all = make([]Stats, 0, len(r.names)), true
	for id, name := range r.names {
		u, ok := metrics.ReadContainer(id)
		if !ok {
			all = false
			continue
		}
		now := time.Now()
		next := containerCounts{cpu: u.CPU, at: now}
		if prev, ok := r.last[id]; ok && u.CPU >= prev.cpu {
			if took := now.Sub(prev.at); took < shortest {
				next = prev // too soon to tell
			} else if took <= longest {
				next.used = float64(u.CPU-prev.cpu) / float64(took.Microseconds()) * 100
			}
		}
		r.last[id] = next
		st := Stats{Name: name, CPU: next.used, MemUsed: u.Mem, MemLimit: u.Limit, PIDs: u.PIDs,
			BlockIO: pair(u.Read, u.Written)}
		if st.MemLimit == 0 || total > 0 && st.MemLimit > total {
			st.MemLimit = total
		}
		if st.MemLimit > 0 {
			st.MemPct = float64(st.MemUsed) / float64(st.MemLimit) * 100
		}
		if u.PID > 0 {
			st.readNet(strconv.Itoa(u.PID), hostNS)
		}
		st.NetIO = pair(st.NetRx, st.NetTx)
		list = append(list, st)
	}
	sortStats(list)
	return list, all
}

// readNet fills in the counts of a container's own network, as one of its
// processes sees it.
func (s *Stats) readNet(pid, hostNS string) {
	if ns, err := os.Readlink("/proc/" + pid + "/ns/net"); err == nil && ns == hostNS {
		s.HostNet = true
		return
	}
	data, err := os.ReadFile("/proc/" + pid + "/net/dev")
	if err != nil {
		return
	}
	s.NetRx, s.NetTx, s.HaveNet = ParseNetDev(string(data))
}

// ContainerNet is what a container has received and sent since it started,
// as one of its processes sees it. ok is false for one that shares the
// server's network, which has no counts of its own. It needs root.
func ContainerNet(pid int) (rx, tx uint64, ok bool) {
	var s Stats
	s.readNet(strconv.Itoa(pid), cachedHostNetNS())
	return s.NetRx, s.NetTx, s.HaveNet
}

func memTotal(meminfo string) uint64 {
	for _, line := range strings.Split(meminfo, "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			if f := strings.Fields(rest); len(f) > 0 {
				kb, _ := strconv.ParseUint(f[0], 10, 64)
				return kb << 10
			}
		}
	}
	return 0
}

// pair writes two sizes the way Docker does: "1.2MB / 648B".
func pair(a, b uint64) string { return dockerSize(a) + " / " + dockerSize(b) }

func dockerSize(n uint64) string {
	v := float64(n)
	units := []string{"B", "kB", "MB", "GB", "TB"}
	i := 0
	for v >= 999.5 && i < len(units)-1 {
		v /= 1000
		i++
	}
	return fmt.Sprintf("%.3g%s", v, units[i])
}
