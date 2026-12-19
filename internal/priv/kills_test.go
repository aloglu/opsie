package priv

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The lines are as Linux 6 writes them (mm/oom_kill.c, mm/memcontrol.c).
func TestParseKills(t *testing.T) {
	id := strings.Repeat("0123456789abcdef", 4)
	scope := "/system.slice/docker-" + id + ".scope"
	start := time.Date(2026, 11, 10, 3, 0, 0, 0, time.UTC)
	var b strings.Builder
	say := func(after time.Duration, text string) {
		msg, _ := json.Marshal(text)
		fmt.Fprintf(&b, `{"__REALTIME_TIMESTAMP":"%d","MESSAGE":%s}`+"\n", start.Add(after).UnixMicro(), msg)
	}
	// A container at its own limit.
	say(0, "memory: usage 524288kB, limit 524288kB, failcnt 1893")
	say(0, "oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=docker-"+id+".scope,mems_allowed=0,oom_memcg="+scope+",task_memcg="+scope+",task=java (x), y,pid=4242,uid=1000")
	say(0, "Memory cgroup out of memory: Killed process 4242 (java (x), y) total-vm:7340032kB, anon-rss:520192kB, file-rss:1024kB, shmem-rss:0kB, UID:1000 pgtables:9000kB oom_score_adj:0")
	// The server ran out, and a service paid for it.
	say(time.Hour, "oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=/,mems_allowed=0,global_oom,task_memcg=/system.slice/db.service,task=dbd,pid=77,uid=0")
	say(time.Hour, "Out of memory: Killed process 77 (dbd) total-vm:100kB, anon-rss:10kB, file-rss:0kB, shmem-rss:0kB, UID:0 pgtables:1kB oom_score_adj:0")
	// An older kernel doesn't say where.
	say(2*time.Hour, "Out of memory: Killed process 78 (old) total-vm:100kB, anon-rss:10kB, file-rss:0kB, shmem-rss:0kB")
	say(3*time.Hour, "Memory cgroup out of memory: Killed process 79 (sh), UID 0, total-vm:100kB, anon-rss:10kB, file-rss:0kB, shmem-rss:0kB")
	say(4*time.Hour, "oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=/,mems_allowed=0,global_oom,task_memcg=/user.slice/user-1000.slice/user@1000.service/app.slice/x.scope,task=node,pid=80,uid=1000")
	say(4*time.Hour, "Out of memory: Killed process 80 (node) total-vm:100kB, anon-rss:10kB, file-rss:0kB, shmem-rss:0kB, UID:1000 pgtables:1kB oom_score_adj:0")
	b.WriteString("not json\n")

	want := []Kill{
		{At: start, Process: "java (x), y", PID: 4242, Container: id, Held: 521216 << 10, Own: true, Limit: 512 << 20},
		{At: start.Add(time.Hour), Process: "dbd", PID: 77, Unit: "db.service", Held: 10 << 10},
		{At: start.Add(2 * time.Hour), Process: "old", PID: 78, Held: 10 << 10},
		{At: start.Add(3 * time.Hour), Process: "sh", PID: 79, Held: 10 << 10, Own: true},
		{At: start.Add(4 * time.Hour), Process: "node", PID: 80, Held: 10 << 10},
	}
	got := ParseKills([]byte(b.String()))
	if len(got) != len(want) {
		t.Fatalf("%d kills, want %d: %+v", len(got), len(want), got)
	}
	for i, k := range got {
		if !k.At.Equal(want[i].At) {
			t.Errorf("%d was at %v", i, k.At)
		}
		k.At = want[i].At
		if k != want[i] {
			t.Errorf("kill %d is %+v, want %+v", i, k, want[i])
		}
	}
	if got := ParseKills(nil); got == nil || len(got) != 0 {
		t.Errorf("no lines are %v", got)
	}
}
