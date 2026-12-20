package metrics

import (
	"bytes"
	"os"
	"sort"
	"strings"
	"syscall"
)

// MemParts is where the memory goes, from /proc/meminfo. The parts add up
// to Total: what the processes hold, files kept in memory, the kernel's
// own, the cache it gives back when it's needed, what's free, and the
// rest (drivers, huge pages and the like).
type MemParts struct {
	Total uint64
	// Programs is what processes have of their own (anonymous memory):
	// what the process list adds up, give or take what they share.
	Programs uint64
	// Files is files kept in memory: tmpfs folders like /tmp and /dev/shm,
	// and shared memory. They aren't any process's, and stay until they're
	// deleted.
	Files uint64
	// Kernel is the kernel's own, which it can't give back.
	Kernel uint64
	// Cache is files read from disk and kept in case they're read again.
	// It's given back the moment something needs it.
	Cache uint64
	Free  uint64
	// Other is what's left: drivers, huge pages, the video card.
	Other uint64
	// InMemory are the tmpfs folders with something in them, biggest
	// first.
	InMemory []Folder
}

// Folder is a file system kept in memory and how much is in it.
type Folder struct {
	Mount string
	Used  uint64
}

// memInfoAll holds everything opsie needs from a single pass over /proc/meminfo.
type memInfoAll struct {
	mem   Memory
	swap  Memory
	parts MemParts
	ok    bool
}

// ReadMemParts reads where the memory goes.
func ReadMemParts() (MemParts, bool) {
	data, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return MemParts{}, false
	}
	p, ok := parseMemParts(data)
	if !ok {
		return p, false
	}
	if mounts, err := os.ReadFile("/proc/self/mounts"); err == nil {
		p.InMemory = memFolders(mounts, statfsUsed)
	}
	return p, true
}

func statfsUsed(path string) (uint64, bool) {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return 0, false
	}
	return (st.Blocks - st.Bfree) * uint64(st.Bsize), true
}

func parseMemParts(data []byte) (MemParts, bool) {
	all := parseMemInfoAll(data)
	return all.parts, all.ok
}

// parseMemInfoAll parses /proc/meminfo in a single zero-allocation byte pass.
func parseMemInfoAll(data []byte) memInfoAll {
	var (
		memTotal, memFree, memAvail          uint64
		buffers, cached, anonPages, shmem    uint64
		sReclaimable, sUnreclaim             uint64
		kernelStack, pageTables, secPT, pcpu uint64
		swapTotal, swapFree                  uint64
	)
	for len(data) > 0 {
		line := data
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			line, data = data[:nl], data[nl+1:]
		} else {
			data = nil
		}
		colon := bytes.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		key := line[:colon]
		rest := line[colon+1:]
		val, ok := parseFirstUintBytes(rest)
		if !ok {
			continue
		}
		val *= 1024
		switch key[0] {
		case 'M':
			switch string(key) {
			case "MemTotal":
				memTotal = val
			case "MemFree":
				memFree = val
			case "MemAvailable":
				memAvail = val
			}
		case 'B':
			if string(key) == "Buffers" {
				buffers = val
			}
		case 'C':
			if string(key) == "Cached" {
				cached = val
			}
		case 'A':
			if string(key) == "AnonPages" {
				anonPages = val
			}
		case 'S':
			switch string(key) {
			case "Shmem":
				shmem = val
			case "SReclaimable":
				sReclaimable = val
			case "SUnreclaim":
				sUnreclaim = val
			case "SwapTotal":
				swapTotal = val
			case "SwapFree":
				swapFree = val
			case "SecPageTables":
				secPT = val
			}
		case 'K':
			if string(key) == "KernelStack" {
				kernelStack = val
			}
		case 'P':
			switch string(key) {
			case "PageTables":
				pageTables = val
			case "Percpu":
				pcpu = val
			}
		}
	}
	if memTotal == 0 {
		return memInfoAll{}
	}
	p := MemParts{
		Total:    memTotal,
		Free:     memFree,
		Programs: anonPages,
		Files:    shmem,
		Kernel:   sUnreclaim + kernelStack + pageTables + secPT + pcpu,
	}
	allCached := cached + buffers + sReclaimable
	// Files kept in memory are counted in Cached, but can't be given back.
	if allCached > p.Files {
		p.Cache = allCached - p.Files
	}
	if sum := p.Programs + p.Files + p.Kernel + p.Cache + p.Free; sum < p.Total {
		p.Other = p.Total - sum
	} else {
		// The counts are read a moment apart; what's over comes off the
		// cache, the least certain of them.
		p.Cache -= min(p.Cache, sum-p.Total)
	}
	avail := memAvail
	if avail == 0 {
		avail = memFree + buffers + cached
	}
	used := memTotal - min(avail, memTotal)
	swapUsed := swapTotal - min(swapFree, swapTotal)
	return memInfoAll{
		mem:   Memory{Total: memTotal, Used: used, Available: avail, Percent: percent(used, memTotal)},
		swap:  Memory{Total: swapTotal, Used: swapUsed, Available: swapFree, Percent: percent(swapUsed, swapTotal)},
		parts: p,
		ok:    true,
	}
}

// parseFirstUintBytes parses the first decimal uint64 after leading spaces/tabs.
func parseFirstUintBytes(b []byte) (uint64, bool) {
	i := 0
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	if i >= len(b) || b[i] < '0' || b[i] > '9' {
		return 0, false
	}
	var n uint64
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		n = n*10 + uint64(b[i]-'0')
		i++
	}
	return n, true
}

// memFolders are the tmpfs mounts in a mounts file with something in
// them, biggest first.
func memFolders(mounts []byte, used func(string) (uint64, bool)) []Folder {
	var out []Folder
	seen := map[string]bool{}
	for len(mounts) > 0 {
		line := mounts
		if nl := bytes.IndexByte(mounts, '\n'); nl >= 0 {
			line, mounts = mounts[:nl], mounts[nl+1:]
		} else {
			mounts = nil
		}
		_, rest, ok := nextField(line)
		if !ok {
			continue
		}
		mntB, rest, ok := nextField(rest)
		if !ok {
			continue
		}
		fsB, _, ok := nextField(rest)
		if !ok || string(fsB) != "tmpfs" {
			continue
		}
		mnt := string(mntB)
		if seen[mnt] {
			continue
		}
		seen[mnt] = true
		if strings.Contains(mnt, `\040`) {
			mnt = strings.ReplaceAll(mnt, `\040`, " ")
		}
		if n, ok := used(mnt); ok && n >= 1<<20 {
			out = append(out, Folder{Mount: mnt, Used: n})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Used > out[j].Used })
	return out
}

// nextField returns the next whitespace-separated token in b and the remainder.
func nextField(b []byte) (tok, rest []byte, ok bool) {
	i := 0
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\r' || b[i] == '\n') {
		i++
	}
	if i >= len(b) {
		return nil, nil, false
	}
	start := i
	for i < len(b) && b[i] != ' ' && b[i] != '\t' && b[i] != '\r' && b[i] != '\n' {
		i++
	}
	return b[start:i], b[i:], true
}
