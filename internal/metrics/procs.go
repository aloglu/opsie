package metrics

import (
	"bytes"
	"os"
	"os/user"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Proc is one process.
type Proc struct {
	PID, PPID int
	Name      string // the kernel's short name
	Cmd       string // full command line
	User      string
	State     string
	RSS       uint64
	// CPU is percent of one core since the last sample, like top.
	CPU     float64
	Nice    int
	Threads int
	// Start is the start time in clock ticks after boot; with the PID it
	// names this process even after the PID is reused.
	Start   uint64
	Started time.Time
	Kernel  bool
	// Unit is the systemd service it belongs to, Container the Docker
	// container ID, Scope the session or other cgroup.
	Unit, Container string
}

const clockTicks = 100 // USER_HZ, 100 on every Linux opsie runs on

// ProcSampler lists processes; CPU use is measured between samples.
type ProcSampler struct {
	// NoKernel is set by who doesn't care for what the kernel's own threads
	// use. There are more of them than of all else, so they're then only
	// looked at now and then.
	NoKernel bool

	mu    sync.Mutex
	prev  map[int]procTime
	at    time.Time
	users map[uint32]string
	boot  time.Time
	page  uint64
	// round counts the samples, and room is what files are read into.
	round int
	room  []byte
}

// procTime is a process as it was last read, without its CPU use, and the
// CPU time it had used.
type procTime struct {
	proc  Proc
	ticks uint64
}

// knownFor is how many samples what hardly changes is kept for.
const knownFor = 10

// NewProcSampler makes a sampler.
func NewProcSampler() *ProcSampler {
	return &ProcSampler{prev: map[int]procTime{}, users: map[uint32]string{}, boot: bootTime(), page: uint64(os.Getpagesize())}
}

func bootTime() time.Time {
	data, _ := os.ReadFile("/proc/stat")
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "btime "); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return time.Unix(n, 0)
		}
	}
	return time.Time{}
}

// Sample reads every process.
func (s *ProcSampler) Sample() []Proc {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(s.at).Seconds()
	pids := pidsOf("/proc")
	next := make(map[int]procTime, len(pids))
	procs := make([]Proc, 0, len(pids))
	s.round++
	for _, pid := range pids {
		prev, known := s.prev[pid]
		// The rounds the kernel's threads are read in are spread.
		if s.NoKernel && known && prev.proc.Kernel && (s.round+pid)%knownFor != 0 {
			next[pid] = prev
			procs = append(procs, prev.proc)
			continue
		}
		p, ticks, ok := s.read(pid, prev, known)
		if !ok {
			continue
		}
		next[pid] = procTime{proc: p, ticks: ticks}
		if known && prev.proc.Start == p.Start && elapsed > 0 && ticks >= prev.ticks && !(s.NoKernel && p.Kernel) {
			p.CPU = float64(ticks-prev.ticks) / clockTicks / elapsed * 100
		}
		procs = append(procs, p)
	}
	s.prev, s.at = next, now
	return procs
}

// pidsOf lists the processes in a /proc.
func pidsOf(dir string) []int {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	names, _ := f.Readdirnames(-1)
	out := make([]int, 0, len(names))
	for _, n := range names {
		if n[0] >= '1' && n[0] <= '9' {
			if pid, err := strconv.Atoi(n); err == nil {
				out = append(out, pid)
			}
		}
	}
	slices.Sort(out)
	return out
}

// file reads a small file of /proc into the sampler's own room, until the
// next one. These are hundreds a second, and os.ReadFile makes more calls
// than are needed for what's always there at once.
func (s *ProcSampler) file(path string) ([]byte, bool) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, false
	}
	defer syscall.Close(fd)
	if s.room == nil {
		s.room = make([]byte, 4096)
	}
	n := 0
	for {
		if n == len(s.room) {
			s.room = append(s.room, make([]byte, len(s.room))...)
		}
		k, err := syscall.Read(fd, s.room[n:])
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, false
		}
		if k == 0 {
			return s.room[:n], true
		}
		n += k
	}
}

// read reads one process. Its command line, its user and where it belongs
// hardly ever change: for one that's known they're read again only now and
// then, or when it became another program.
func (s *ProcSampler) read(pid int, was procTime, known bool) (Proc, uint64, bool) {
	dir := "/proc/" + strconv.Itoa(pid)
	stat, ok := s.file(dir + "/stat")
	if !ok {
		return Proc{}, 0, false
	}
	p, ticks, ok := ParseStat(stat)
	if !ok || p.PID != pid {
		return Proc{}, 0, false
	}
	p.Started = s.boot.Add(time.Duration(p.Start) * time.Second / clockTicks)
	p.RSS *= s.page
	if old := was.proc; known && old.Start == p.Start && old.Name == p.Name && (s.round+pid)%knownFor != 0 {
		p.User, p.Cmd, p.Unit, p.Container = old.User, old.Cmd, old.Unit, old.Container
		return p, ticks, true
	}
	if info, err := os.Stat(dir); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			p.User = s.userName(st.Uid)
		}
	}
	if !p.Kernel {
		if cmd, ok := s.file(dir + "/cmdline"); ok {
			p.Cmd = strings.TrimSpace(string(bytes.ReplaceAll(cmd, []byte{0}, []byte{' '})))
		}
		if cg, ok := s.file(dir + "/cgroup"); ok {
			p.Unit, p.Container = ParseCgroup(string(cg))
		}
	}
	return p, ticks, true
}

func (s *ProcSampler) userName(uid uint32) string {
	if name, ok := s.users[uid]; ok {
		return name
	}
	name := strconv.Itoa(int(uid))
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	s.users[uid] = name
	return name
}

// ParseStat reads /proc/PID/stat. ticks is user plus system CPU time. RSS
// is in pages.
func ParseStat(data []byte) (Proc, uint64, bool) {
	text := string(data)
	open, close := strings.IndexByte(text, '('), strings.LastIndexByte(text, ')')
	if open < 0 || close < open {
		return Proc{}, 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(text[:open]))
	if err != nil {
		return Proc{}, 0, false
	}
	f := strings.Fields(text[close+1:])
	if len(f) < 22 {
		return Proc{}, 0, false
	}
	num := func(i int) uint64 { n, _ := strconv.ParseUint(f[i], 10, 64); return n }
	p := Proc{PID: pid, Name: text[open+1 : close], State: f[0]}
	p.PPID = int(num(1))
	nice, _ := strconv.Atoi(f[16])
	p.Nice = nice
	p.Threads = int(num(17))
	p.Start = num(19)
	p.RSS = num(21)
	// Kernel threads are children of kthreadd (PID 2), or kthreadd itself.
	p.Kernel = pid == 2 || p.PPID == 2
	return p, num(11) + num(12), true
}

var (
	cgServiceRe = regexp.MustCompile(`/system\.slice/(?:[^/]+\.slice/)*([^/]+\.service)(?:/|$)`)
	cgDockerRe  = regexp.MustCompile(`docker[-/]([0-9a-f]{64})(?:\.scope)?`)
)

// ParseCgroup finds the service or container a process runs in.
func ParseCgroup(cg string) (unit, container string) {
	for _, line := range strings.Split(strings.TrimSpace(cg), "\n") {
		if !strings.HasPrefix(line, "0::") {
			continue
		}
		path := line[3:]
		if m := cgDockerRe.FindStringSubmatch(path); m != nil {
			return "", m[1]
		}
		if m := cgServiceRe.FindStringSubmatch(path); m != nil {
			return m[1], ""
		}
	}
	return "", ""
}
