package priv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Kill is a process the kernel ended because there was no memory left.
type Kill struct {
	At      time.Time `json:"at"`
	Process string    `json:"process"`
	PID     int       `json:"pid"`
	// Container is the ID of the container it was in, or Unit the service,
	// if either.
	Container string `json:"container,omitempty"`
	Unit      string `json:"unit,omitempty"`
	// Held is the memory it had when it was killed.
	Held uint64 `json:"held,omitempty"`
	// Own is set when it was a limit of its own that was reached, which is
	// Limit if the kernel said; otherwise the whole server ran out.
	Own   bool   `json:"own,omitempty"`
	Limit uint64 `json:"limit,omitempty"`
}

// killsSince is how far back kills are looked for.
const killsSince = "-7 days"

// killLines are the lines of the kernel's log that say so.
const killLines = "^(oom-kill:constraint|Memory cgroup out of memory|Out of memory:|memory: usage)"

func opMemoryKills(ctx context.Context, _ map[string]string) (any, error) {
	out, err := outputBytes(ctx, "journalctl", "_TRANSPORT=kernel", "--since", killsSince, "--grep", killLines, "--case-sensitive=yes",
		"--output", "json", "--output-fields", "MESSAGE,__REALTIME_TIMESTAMP", "--no-pager", "--quiet")
	// With nothing found journalctl fails without a word.
	if quiet := new(exec.ExitError); err != nil && !(errors.As(err, &quiet) && len(out) == 0) {
		return nil, err
	}
	return ParseKills(out), nil
}

var (
	killedRe = regexp.MustCompile(`^(Memory cgroup out|Out) of memory.*: Killed process (\d+) \((.*)\),? (?:UID \d+, )?total-vm:`)
	heldRe   = regexp.MustCompile(`(?:anon|file|shmem)-rss:(\d+)kB`)
	usageRe  = regexp.MustCompile(`^memory: usage \d+kB, limit (\d+)kB`)
	taskOfRe = regexp.MustCompile(`,task_memcg=(.*),task=(.*),pid=(\d+),uid=\d+`)
	dockerRe = regexp.MustCompile(`(?:docker-|/docker/)([0-9a-f]{64})`)
	unitOfRe = regexp.MustCompile(`/([^/]+\.service)(?:/|$)`)
)

// ParseKills reads the kernel's lines about running out of memory, as
// journalctl's JSON, oldest first. For each kill there's one that says where
// the process was ("oom-kill:…", from Linux 5.0 on) and then one that it was
// killed; before them, how much the limit was, if it was one.
func ParseKills(out []byte) []Kill {
	list := []Kill{}
	var limit uint64
	var group string
	var said time.Time
	for line := range bytes.Lines(out) {
		var e struct {
			Message string `json:"MESSAGE"`
			Time    string `json:"__REALTIME_TIMESTAMP"`
		}
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		micros, _ := strconv.ParseInt(e.Time, 10, 64)
		at := time.UnixMicro(micros)
		if at.Sub(said) > 5*time.Second {
			limit, group = 0, "" // that was about another one
		}
		if m := usageRe.FindStringSubmatch(e.Message); m != nil {
			kb, _ := strconv.ParseUint(m[1], 10, 64)
			limit, group, said = kb<<10, "", at
			continue
		}
		if strings.HasPrefix(e.Message, "oom-kill:") {
			if m := taskOfRe.FindStringSubmatch(e.Message); m != nil {
				group, said = m[1], at
			}
			continue
		}
		m := killedRe.FindStringSubmatch(e.Message)
		if m == nil {
			continue
		}
		// A whole group may be killed together: the lines before the first
		// are about all of them.
		said = at
		k := Kill{At: at, Process: m[3], Own: m[1] != "Out"}
		k.PID, _ = strconv.Atoi(m[2])
		for _, part := range heldRe.FindAllStringSubmatch(e.Message, -1) {
			kb, _ := strconv.ParseUint(part[1], 10, 64)
			k.Held += kb << 10
		}
		if k.Own {
			k.Limit = limit
		}
		if c := dockerRe.FindStringSubmatch(group); c != nil {
			k.Container = c[1]
		} else if strings.Contains(group, "/user@") {
			// What someone runs in their own session isn't a service of
			// the server: the process says more.
		} else if s := unitOfRe.FindStringSubmatch(group); s != nil {
			k.Unit = s[1]
		}
		list = append(list, k)
	}
	return list
}
