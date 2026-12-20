package systemd

import (
	"bytes"
	"strings"
	"syscall"
	"time"
)

// Use is what a service uses: the CPU time in all, and the memory now.
type Use struct {
	CPU    time.Duration
	Memory uint64
}

// groups is where the kernel keeps its control groups.
var groups = "/sys/fs/cgroup"

func readSmall(path string, buf []byte) ([]byte, bool) {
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

// Uses reads what the running services use straight from the kernel, which
// is where systemd has it from too. It takes about a millisecond, where
// asking systemd takes a hundred. Services it can't read aren't in it.
func Uses(units []Unit) map[string]Use {
	out := make(map[string]Use, len(units))
	var buf [4096]byte
	for _, u := range units {
		if !u.Running() || u.Group == "" || u.Group == "/" || strings.Contains(u.Group, "..") {
			continue
		}
		memData, ok := readSmall(groups+u.Group+"/memory.current", buf[:])
		if !ok {
			continue
		}
		n, ok := parseTrimmedUint(memData)
		if !ok {
			continue
		}
		stat, ok := readSmall(groups+u.Group+"/cpu.stat", buf[:])
		if !ok {
			continue
		}
		for len(stat) > 0 {
			line := stat
			if nl := bytes.IndexByte(stat, '\n'); nl >= 0 {
				line, stat = stat[:nl], stat[nl+1:]
			} else {
				stat = nil
			}
			if bytes.HasPrefix(line, []byte("usage_usec ")) {
				if us, ok := parseTrimmedUint(line[len("usage_usec "):]); ok {
					out[u.Name] = Use{CPU: time.Duration(us) * time.Microsecond, Memory: n}
				}
				break
			}
		}
	}
	return out
}
