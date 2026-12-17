package metrics

import (
	"bufio"
	"bytes"
	"os"
	"sort"
	"strconv"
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
		p.InMemory = memFolders(mounts, func(path string) (uint64, bool) {
			var st syscall.Statfs_t
			if syscall.Statfs(path, &st) != nil {
				return 0, false
			}
			return (st.Blocks - st.Bfree) * uint64(st.Bsize), true
		})
	}
	return p, true
}

func parseMemParts(data []byte) (MemParts, bool) {
	kb := map[string]uint64{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		if v, err := strconv.ParseUint(f[0], 10, 64); err == nil {
			kb[name] = v * 1024
		}
	}
	p := MemParts{Total: kb["MemTotal"], Free: kb["MemFree"], Programs: kb["AnonPages"], Files: kb["Shmem"]}
	if p.Total == 0 {
		return p, false
	}
	p.Kernel = kb["SUnreclaim"] + kb["KernelStack"] + kb["PageTables"] + kb["SecPageTables"] + kb["Percpu"]
	cached := kb["Cached"] + kb["Buffers"] + kb["SReclaimable"]
	// Files kept in memory are counted in Cached, but can't be given back.
	if cached > p.Files {
		p.Cache = cached - p.Files
	}
	if sum := p.Programs + p.Files + p.Kernel + p.Cache + p.Free; sum < p.Total {
		p.Other = p.Total - sum
	} else {
		// The counts are read a moment apart; what's over comes off the
		// cache, the least certain of them.
		p.Cache -= min(p.Cache, sum-p.Total)
	}
	return p, true
}

// memFolders are the tmpfs mounts in a mounts file with something in
// them, biggest first.
func memFolders(mounts []byte, used func(string) (uint64, bool)) []Folder {
	var out []Folder
	seen := map[string]bool{}
	for _, line := range strings.Split(string(mounts), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || f[2] != "tmpfs" || seen[f[1]] {
			continue
		}
		seen[f[1]] = true
		mount := strings.ReplaceAll(f[1], `\040`, " ")
		if n, ok := used(mount); ok && n >= 1<<20 {
			out = append(out, Folder{Mount: mount, Used: n})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Used > out[j].Used })
	return out
}
