package metrics

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/user"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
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

type procDirFD struct{ fd int }

func (d *procDirFD) close() {
	if d.fd >= 0 {
		_ = syscall.Close(d.fd)
	}
}

// ProcSampler lists processes; CPU use is measured between samples.
type ProcSampler struct {
	// NoKernel is set by who doesn't care for what the kernel's own threads
	// use. There are more of them than of all else, so they're then only
	// looked at now and then.
	NoKernel bool

	mu     sync.Mutex
	prev   map[int]procTime
	next   map[int]procTime
	at     time.Time
	users  map[uint32]string
	boot   time.Time
	page   uint64
	procFD *procDirFD
	// round counts the samples, and room/pids/getdents are scratch buffers.
	round int
	room  []byte
	dbuf  []byte
	pids  []int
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
	fd, err := syscall.Open("/proc", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		fd = -1
	}
	dir := &procDirFD{fd: fd}
	s := &ProcSampler{
		prev:   map[int]procTime{},
		next:   map[int]procTime{},
		users:  map[uint32]string{},
		boot:   bootTime(),
		page:   uint64(os.Getpagesize()),
		procFD: dir,
		room:   make([]byte, 4096),
		dbuf:   make([]byte, 32<<10),
	}
	runtime.AddCleanup(s, func(d *procDirFD) { d.close() }, dir)
	return s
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
	pids := s.listPIDs()
	clear(s.next)
	procs := make([]Proc, 0, len(pids))
	s.round++
	for _, pid := range pids {
		prev, known := s.prev[pid]
		// The rounds the kernel's threads are read in are spread.
		if s.NoKernel && known && prev.proc.Kernel && (s.round+pid)%knownFor != 0 {
			s.next[pid] = prev
			procs = append(procs, prev.proc)
			continue
		}
		p, ticks, ok := s.read(pid, prev, known)
		if !ok {
			continue
		}
		s.next[pid] = procTime{proc: p, ticks: ticks}
		if known && prev.proc.Start == p.Start && elapsed > 0 && ticks >= prev.ticks && !(s.NoKernel && p.Kernel) {
			p.CPU = float64(ticks-prev.ticks) / clockTicks / elapsed * 100
		}
		procs = append(procs, p)
	}
	s.prev, s.next = s.next, s.prev
	s.at = now
	return procs
}

// listPIDs reads /proc using getdents64 on the cached /proc dirfd with zero
// string allocations.
func (s *ProcSampler) listPIDs() []int {
	s.pids = s.pids[:0]
	if s.procFD == nil || s.procFD.fd < 0 {
		return pidsOf("/proc")
	}
	if _, err := syscall.Seek(s.procFD.fd, 0, 0); err != nil {
		return pidsOf("/proc")
	}
	if len(s.dbuf) == 0 {
		s.dbuf = make([]byte, 32<<10)
	}
	for {
		n, err := syscall.ReadDirent(s.procFD.fd, s.dbuf)
		if err != nil {
			break
		}
		if n <= 0 {
			break
		}
		buf := s.dbuf[:n]
		for len(buf) > 0 {
			// linux_dirent64: d_ino(8), d_off(8), d_reclen(2), d_type(1), d_name(...)
			if len(buf) < 19 {
				break
			}
			reclen := int(binary.NativeEndian.Uint16(buf[16:18]))
			if reclen <= 0 || reclen > len(buf) {
				break
			}
			name := buf[19:reclen]
			if len(name) > 0 && name[0] >= '1' && name[0] <= '9' {
				pid := 0
				ok := true
				for _, ch := range name {
					if ch == 0 {
						break
					}
					if ch < '0' || ch > '9' {
						ok = false
						break
					}
					pid = pid*10 + int(ch-'0')
				}
				if ok && pid > 0 {
					s.pids = append(s.pids, pid)
				}
			}
			buf = buf[reclen:]
		}
	}
	slices.Sort(s.pids)
	return s.pids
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

// openatProc opens "<pid>/<suffix>" relative to /proc with zero heap allocations.
func (s *ProcSampler) openatProc(pid int, suffix string) (int, bool) {
	var path [64]byte
	b := strconv.AppendInt(path[:0], int64(pid), 10)
	if suffix != "" {
		b = append(b, '/')
		b = append(b, suffix...)
	}
	b = append(b, 0)
	var dirfd uintptr
	if s.procFD != nil && s.procFD.fd >= 0 {
		dirfd = uintptr(s.procFD.fd)
	} else {
		var full [80]byte
		fb := append(full[:0], "/proc/"...)
		fb = append(fb, b...)
		// ^uintptr(99) is Linux AT_FDCWD (-100).
		fd, _, errno := syscall.Syscall6(syscall.SYS_OPENAT, ^uintptr(99), uintptr(unsafe.Pointer(&fb[0])), syscall.O_RDONLY|syscall.O_CLOEXEC, 0, 0, 0)
		if errno != 0 {
			return -1, false
		}
		return int(fd), true
	}
	fd, _, errno := syscall.Syscall6(syscall.SYS_OPENAT, dirfd, uintptr(unsafe.Pointer(&b[0])), syscall.O_RDONLY|syscall.O_CLOEXEC, 0, 0, 0)
	if errno != 0 {
		return -1, false
	}
	return int(fd), true
}

// readProcFile reads /proc/<pid>/<suffix> into s.room without allocating.
func (s *ProcSampler) readProcFile(pid int, suffix string) ([]byte, bool) {
	fd, ok := s.openatProc(pid, suffix)
	if !ok {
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
	stat, ok := s.readProcFile(pid, "stat")
	if !ok {
		return Proc{}, 0, false
	}
	oldName := ""
	if known {
		oldName = was.proc.Name
	}
	p, ticks, ok := parseStatInto(stat, oldName)
	if !ok || p.PID != pid {
		return Proc{}, 0, false
	}
	p.Started = s.boot.Add(time.Duration(p.Start) * time.Second / clockTicks)
	p.RSS *= s.page
	if old := was.proc; known && old.Start == p.Start && old.Name == p.Name && (s.round+pid)%knownFor != 0 {
		p.User, p.Cmd, p.Unit, p.Container = old.User, old.Cmd, old.Unit, old.Container
		return p, ticks, true
	}
	if fd, ok := s.openatProc(pid, ""); ok {
		var st syscall.Stat_t
		if syscall.Fstat(fd, &st) == nil {
			p.User = s.userName(st.Uid)
		}
		_ = syscall.Close(fd)
	}
	if !p.Kernel {
		if cmd, ok := s.readProcFile(pid, "cmdline"); ok && len(cmd) > 0 {
			for i, b := range cmd {
				if b == 0 {
					cmd[i] = ' '
				}
			}
			trimmed := bytes.TrimSpace(cmd)
			if known && string(trimmed) == was.proc.Cmd {
				p.Cmd = was.proc.Cmd
			} else {
				p.Cmd = string(trimmed)
			}
		}
		if cg, ok := s.readProcFile(pid, "cgroup"); ok {
			p.Unit, p.Container = parseCgroupBytes(cg)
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

func stateStr(b byte) string {
	switch b {
	case 'R':
		return "R"
	case 'S':
		return "S"
	case 'D':
		return "D"
	case 'Z':
		return "Z"
	case 'T':
		return "T"
	case 't':
		return "t"
	case 'I':
		return "I"
	}
	return string(b)
}

func parseIntBytes(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	neg := false
	if b[0] == '-' {
		neg = true
		b = b[1:]
	}
	v := int(parseUintDirect(b))
	if neg {
		return -v
	}
	return v
}

// ParseStat reads /proc/PID/stat. ticks is user plus system CPU time. RSS
// is in pages.
func ParseStat(data []byte) (Proc, uint64, bool) {
	return parseStatInto(data, "")
}

// parseStatInto parses /proc/PID/stat directly on bytes, reusing oldName when
// unchanged to avoid string allocations on known processes.
func parseStatInto(data []byte, oldName string) (Proc, uint64, bool) {
	open := bytes.IndexByte(data, '(')
	close := bytes.LastIndexByte(data, ')')
	if open < 0 || close < open {
		return Proc{}, 0, false
	}
	pidBytes := bytes.TrimSpace(data[:open])
	if len(pidBytes) == 0 || pidBytes[0] < '0' || pidBytes[0] > '9' {
		return Proc{}, 0, false
	}
	pid := int(parseUintDirect(pidBytes))
	nameBytes := data[open+1 : close]
	name := oldName
	if len(oldName) != len(nameBytes) || string(nameBytes) != oldName {
		name = string(nameBytes)
	}
	rest := data[close+1:]
	var (
		state                    string
		ppid, nice, threads      int
		utime, stime, start, rss uint64
	)
	for idx := 0; idx <= 21; idx++ {
		tok, next, ok := nextField(rest)
		if !ok {
			return Proc{}, 0, false
		}
		switch idx {
		case 0:
			if len(tok) == 1 {
				state = stateStr(tok[0])
			} else {
				state = string(tok)
			}
		case 1:
			ppid = parseIntBytes(tok)
		case 11:
			utime = parseUintDirect(tok)
		case 12:
			stime = parseUintDirect(tok)
		case 16:
			nice = parseIntBytes(tok)
		case 17:
			threads = parseIntBytes(tok)
		case 19:
			start = parseUintDirect(tok)
		case 21:
			rss = parseUintDirect(tok)
		}
		rest = next
	}
	p := Proc{
		PID:     pid,
		PPID:    ppid,
		Name:    name,
		State:   state,
		Nice:    nice,
		Threads: threads,
		Start:   start,
		RSS:     rss,
		// Kernel threads are children of kthreadd (PID 2), or kthreadd itself.
		Kernel: pid == 2 || ppid == 2,
	}
	return p, utime + stime, true
}

func isHex64(b []byte) bool {
	if len(b) < 64 {
		return false
	}
	for i := range 64 {
		c := b[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// parseCgroupBytes finds the service or container a process runs in without
// regexes or allocations when matching.
func parseCgroupBytes(cg []byte) (unit, container string) {
	for len(cg) > 0 {
		line := cg
		if nl := bytes.IndexByte(cg, '\n'); nl >= 0 {
			line, cg = cg[:nl], cg[nl+1:]
		} else {
			cg = nil
		}
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte("0::")) {
			continue
		}
		path := line[3:]
		if id := findDockerID(path); len(id) == 64 {
			return "", string(id)
		}
		if svc := findSystemService(path); len(svc) > 0 {
			return string(svc), ""
		}
	}
	return "", ""
}

func findDockerID(path []byte) []byte {
	for i := 0; i+71 <= len(path); i++ {
		if path[i] == 'd' && bytes.HasPrefix(path[i:], []byte("docker")) && (path[i+6] == '-' || path[i+6] == '/') {
			if isHex64(path[i+7:]) {
				return path[i+7 : i+71]
			}
		}
	}
	return nil
}

func findSystemService(path []byte) []byte {
	const prefix = "/system.slice/"
	idx := bytes.Index(path, []byte(prefix))
	if idx < 0 {
		return nil
	}
	rest := path[idx+len(prefix):]
	for len(rest) > 0 {
		seg := rest
		if slash := bytes.IndexByte(rest, '/'); slash >= 0 {
			seg, rest = rest[:slash], rest[slash+1:]
		} else {
			rest = nil
		}
		if bytes.HasSuffix(seg, []byte(".slice")) {
			continue
		}
		if bytes.HasSuffix(seg, []byte(".service")) {
			return seg
		}
		return nil
	}
	return nil
}

// ParseCgroup finds the service or container a process runs in.
func ParseCgroup(cg string) (unit, container string) {
	for len(cg) > 0 {
		line := cg
		if nl := strings.IndexByte(cg, '\n'); nl >= 0 {
			line, cg = cg[:nl], cg[nl+1:]
		} else {
			cg = ""
		}
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "0::") {
			continue
		}
		path := line[3:]
		for i := 0; i+71 <= len(path); i++ {
			if path[i] == 'd' && strings.HasPrefix(path[i:], "docker") && (path[i+6] == '-' || path[i+6] == '/') {
				ok := true
				for j := range 64 {
					c := path[i+7+j]
					if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
						ok = false
						break
					}
				}
				if ok {
					return "", path[i+7 : i+71]
				}
			}
		}
		if idx := strings.Index(path, "/system.slice/"); idx >= 0 {
			rest := path[idx+len("/system.slice/"):]
			for len(rest) > 0 {
				seg := rest
				if slash := strings.IndexByte(rest, '/'); slash >= 0 {
					seg, rest = rest[:slash], rest[slash+1:]
				} else {
					rest = ""
				}
				if strings.HasSuffix(seg, ".slice") {
					continue
				}
				if strings.HasSuffix(seg, ".service") {
					return seg, ""
				}
				break
			}
		}
	}
	return "", ""
}
