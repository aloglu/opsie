package tui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/aloglu/opsie/internal/term"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/backup"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/cron"
	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/mcp"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/speedtest"
	"github.com/aloglu/opsie/internal/systemd"
	"github.com/aloglu/opsie/internal/update"
	"github.com/aloglu/opsie/internal/watch"
)

func testModel(t testing.TB) *Model {
	t.Helper()
	t.Setenv("HOME", "/home/debian") // where the made-up server has its apps, whoever runs this
	env := &app.Env{Version: "dev", Dev: true, Config: config.Default(), Paths: app.Paths{State: t.TempDir(), Config: t.TempDir(), Backups: "/home/debian/opsie-backups-dev"}}
	m := &Model{env: env, th: newTheme(), now: time.Date(2026, 11, 10, 13, 20, 5, 0, time.UTC)}
	snap := metrics.Snapshot{
		CPU: 37, Cores: 2, Load: [3]float64{0.42, 0.38, 0.3},
		Mem:  metrics.Memory{Total: 4 << 30, Used: 3 << 30, Available: 1 << 30, Percent: 75},
		Swap: metrics.Memory{Total: 1 << 30, Used: 700 << 20, Percent: 68},
		Disks: []metrics.Disk{
			{Mount: "/", Device: "/dev/sda1", FSType: "ext4", Total: 40 << 30, Used: 37 << 30, Free: 3 << 30, Percent: 92},
			{Mount: "/var/lib/a-rather-long-mount-name", Device: "/dev/sdb1", Total: 100 << 30, Used: 10 << 30, Percent: 10},
		},
		IO:   metrics.DiskIO{Ready: true, ReadRate: 2.5e5, WriteRate: 4.2e6, ReadTotal: 80 << 30, WriteTotal: 170 << 30, Busy: 12, Devices: []string{"sda", "sdb"}},
		Net:  metrics.Net{Ready: true, RxRate: 1.5e6, TxRate: 3e4, RxTotal: 12 << 30, TxTotal: 3 << 30, Interfaces: []string{"ens3"}},
		Host: metrics.Host{Hostname: "a-very-long-hostname.example.com", OS: "Debian GNU/Linux 13 (trixie)", Kernel: "6.12.115+deb13.1-cloud-amd64", Uptime: 147 * time.Hour, Boot: time.Now().Add(-147 * time.Hour)},
		Sessions: []metrics.Session{{ID: "60", User: "debian", Terminal: "pts/0", From: "203.0.113.50", Started: time.Now()},
			{ID: "12", User: "debian", Terminal: "pts/1", From: "198.51.100.24", Started: time.Now().Add(-6 * 24 * time.Hour)}},
		Procs: 213,
	}
	for i := 0; i < 200; i++ {
		m.cpu.push(float64(i % 100))
		m.mem.push(60)
		m.swap.push(68)
		m.rx.push(float64(i * 1000))
		m.tx.push(500)
		m.rd.push(float64(i%40) * 5e4)
		m.wr.push(float64(i%7) * 9e5)
	}
	m.snap, m.haveSnap = snap, true
	m.facts = facts.Facts{
		RebootRequired: true, RebootPackages: []string{"linux-image-6.12.116+deb13-cloud-amd64"},
		FailedUnits:      []string{"a-service-with-a-really-long-name-for-testing.service"},
		Time:             facts.TimeSync{Known: true, NTP: true, Synced: false, Timezone: "Europe/Istanbul"},
		PasswordlessSudo: true,
		Admin:            facts.Admin{Available: true},
		SSHD:             map[string]string{"passwordauthentication": "yes", "permitrootlogin": "yes", "port": "22"},
		Firewall:         priv.Firewall{Tool: "ufw", Active: false},
		Containers: []priv.Container{
			{Name: "web", State: "running", Health: "unhealthy", Image: "nginx:1.27", Project: "site", Service: "web", Started: time.Now().Add(-2 * time.Hour),
				WorkingDir: "/home/debian/apps/site", ConfigFiles: "/home/debian/apps/site/compose.yaml", Ports: []string{"127.0.0.1:8080 → 80/tcp"}, Policy: "unless-stopped"},
			{Name: "site-database-with-a-long-name", State: "running", Health: "healthy", Image: "postgres:17", Project: "site", Service: "db", Started: time.Now().Add(-50 * time.Hour)},
			{Name: "worker", State: "exited", Exit: 1, Image: "app", Finished: time.Now().Add(-3 * time.Minute)},
			{Name: "init", State: "exited", Exit: 0, Image: "busybox", Project: "site", Service: "init"},
		},
		Keys: []priv.KeySet{
			{User: "debian", File: "/home/debian/.ssh/authorized_keys", Keys: []priv.AuthorizedKey{
				{Type: "ssh-ed25519", Comment: "phone-termius-with-a-long-comment", Fingerprint: "SHA256:24zRnbKRJ19wQ5mHB7jiO1axVccfHWsToUojIeLv2j0"},
				{Type: "ssh-rsa", Fingerprint: "SHA256:AAAAbbbbCCCCddddEEEEffffGGGGhhhhIIIIjjjjKKK"},
			}},
			{User: "root", File: "/root/.ssh/authorized_keys", Keys: []priv.AuthorizedKey{}},
		},
		SessionKey: "SHA256:24zRnbKRJ19wQ5mHB7jiO1axVccfHWsToUojIeLv2j0",
		User:       "debian",
		Session:    facts.Session{ID: "60", IP: "203.0.113.50", Port: "50532"},
		Rules: priv.RuleSet{Installed: true, Active: true, Default: "deny (incoming), allow (outgoing), deny (routed)", Rules: []priv.Rule{
			{Num: 1, To: "22/tcp", Action: "ALLOW IN", From: "Anywhere"},
			{Num: 2, To: "Anywhere", Action: "DENY IN", From: "198.51.100.0/24"},
			{Num: 3, To: "22/tcp (v6)", Action: "ALLOW IN", From: "Anywhere (v6)", V6: true},
		}},
		Listen: []priv.Listener{
			{Proto: "tcp", Port: 22, Addrs: []string{"0.0.0.0", "::"}, Process: "sshd", Public: true},
			{Proto: "udp", Port: 27015, Addrs: []string{"203.0.113.50"}, Process: "docker-proxy", Public: true, Docker: true},
			{Proto: "tcp", Port: 5355, Addrs: []string{"0.0.0.0"}, Process: "systemd-resolve", Public: true},
			{Proto: "tcp", Port: 8040, Addrs: []string{"127.0.0.1"}, Process: "docker-proxy", Docker: true},
		},
		Failures: priv.Failures{Total: 786, IPs: 120, Users: []string{"root", "admin", "ubuntu"}, Top: []priv.IPCount{
			{IP: "192.0.2.168", Count: 231, Last: time.Now().Add(-3 * time.Hour)},
			{IP: "2001:db8:aaaa:bbbb:cccc:dddd:eeee:ffff", Count: 12, Last: time.Now().Add(-time.Minute)},
		}},
		Sudo: priv.SudoState{Sources: []string{"/etc/sudoers.d/90-debian-nopasswd"}, HasPassword: true},
		Apt: priv.AptState{AutoInstalled: true, AutoOn: false, ListsAt: time.Now().Add(-10 * 24 * time.Hour), Free: 20 << 30, Packages: []priv.Package{
			{Name: "libssl3t64", From: "3.5.4-1~deb13u1", To: "3.5.4-1~deb13u2", Suite: "stable-security", Security: true},
			{Name: "linux-image-6.12.117+deb13-cloud-amd64-with-a-long-name", From: "", To: "6.12.117-1", Suite: "stable"},
		}},
		Stale: []priv.Stale{{Unit: "ssh.service", Libs: []string{"/usr/lib/x86_64-linux-gnu/libz.so.1.3.1"}, PIDs: []int{734}},
			{Unit: "systemd", Libs: []string{"/usr/lib/x86_64-linux-gnu/libz.so.1.3.1"}, PIDs: []int{1}}},
	}
	m.haveFacts = true
	m.admin = nil
	m.dock.stats = map[string]priv.Stats{
		"web":                            {Name: "web", CPU: 12.5, MemUsed: 120 << 20, MemLimit: 4 << 30, MemPct: 3, NetIO: "1MB / 2MB", BlockIO: "0B / 0B", PIDs: 4},
		"site-database-with-a-long-name": {Name: "site-database-with-a-long-name", CPU: 0.4, MemUsed: 300 << 20},
	}
	m.dock.df = []priv.DiskUsage{
		{Type: "Images", Total: 17, Active: 8, Size: "7.2GB", Reclaimable: "3.2GB (44%)"},
		{Type: "Build Cache", Total: 29, Size: "5.2GB", Reclaimable: "2.5GB"},
	}
	m.dock.preflight = map[string]preflightState{"site": {p: priv.Preflight{Free: 20 << 30, Images: 2 << 30, MemAvailable: 2 << 30}}}
	now := time.Now()
	m.svc = svcState{loaded: true, units: []systemd.Unit{
		{Name: "a-service-with-a-really-long-name-for-testing.service", Active: "failed", Sub: "failed", Result: "exit-code", FileState: "enabled", Since: now.Add(-time.Hour)},
		{Name: "ssh.service", Description: "OpenBSD Secure Shell server", Active: "active", Sub: "running", FileState: "enabled", MainPID: 734, Memory: 9 << 20, HaveMemory: true, CPU: 8 * time.Minute, Tasks: 1, Since: now.Add(-6 * 24 * time.Hour), CanReload: true, CanStop: true, Fragment: "/usr/lib/systemd/system/ssh.service"},
		{Name: "docker.service", Active: "active", Sub: "running", FileState: "enabled", Memory: 80 << 20, HaveMemory: true, Restarts: 4, CanStop: true, Since: now.Add(-time.Hour)},
		{Name: "cron.service", Active: "inactive", Sub: "dead", FileState: "enabled", CanStop: true},
		{Name: "apt-daily.service", Active: "inactive", Sub: "dead", FileState: "static", TriggeredBy: "apt-daily.timer"},
	}, timers: []systemd.Timer{
		{Name: "apt-daily.timer", Activates: "apt-daily.service", Next: now.Add(3 * time.Hour), Last: now.Add(-9 * time.Hour)},
		{Name: "never.timer", Activates: "never.service"},
	}}
	m.cron = cronState{at: now, tab: priv.CronTable{Installed: true,
		Jobs: []cron.Job{
			{Schedule: "30 3 * * 0", User: "root", Command: "test -e /run/systemd/system || SERVICE_MODE=1 /usr/libexec/e2fsprogs/e2scrub_all_cron", Source: "/etc/cron.d/e2scrub_all", Line: 1},
			{Schedule: "*/15 * * * *", User: "debian", Command: "$HOME/bin/a-backup-script-with-a-long-name.sh --quiet", Source: "/var/spool/cron/crontabs/debian", Line: 3},
		},
		Periodic: []priv.CronFolder{{Every: "daily", Path: "/etc/cron.daily", Scripts: []string{"apt-compat", "dpkg", "man-db"}}},
	}}
	m.procs = procState{loaded: true, list: []metrics.Proc{
		{PID: 1, Name: "systemd", Cmd: "/sbin/init", User: "root", State: "S", RSS: 12 << 20, Started: now.Add(-147 * time.Hour)},
		{PID: 2, Name: "kthreadd", Kernel: true, User: "root"},
		{PID: 734, PPID: 1, Name: "sshd", Cmd: "sshd: /usr/sbin/sshd -D [listener] 0 of 10-100 startups", User: "root", State: "S", RSS: 9 << 20, Unit: "ssh.service", Start: 456},
		{PID: 4242, PPID: 1, Name: "postgres", Cmd: "postgres: checkpointer with a long command line to see how it wraps", User: "999", State: "R", CPU: 87.5, RSS: 300 << 20, Container: "abc123", Threads: 4, Start: 9999, Started: now.Add(-50 * time.Hour)},
		{PID: 5000, PPID: 1, Name: "node", Cmd: "node server.js", User: "debian", State: "S", CPU: 3.2, RSS: 1 << 30, Nice: 10, Start: 10000, Started: now.Add(-time.Hour)},
	}}
	m.facts.Containers[1].ID = "abc123def"
	m.watcher = health.Watcher{Installed: true, HaveStatus: true, Version: "v0.1.0", Mine: "dev", Every: 30, Checked: now.Add(-10 * time.Second),
		ConfigPath: "/home/debian/.config/opsie/config.toml", Notify: config.Notify{NtfyURL: "https://ntfy.sh/x"}}
	m.haveWatcher = true
	m.history = []watch.Event{
		{At: now.Add(-time.Hour), ID: "disk:/", Title: "Disk /", Summary: "96% · 1.2G free", Status: health.Crit, Kind: "problem"},
		{At: now.Add(-48 * time.Hour), ID: "ctr:web", Title: "web", Status: health.OK, Kind: "recovered"},
	}
	m.facts.Tunnels = []priv.Tunnel{{Kind: "container", Name: "cloudflared-tunnel-with-a-long-name", Running: true, Since: now.Add(-6 * 24 * time.Hour),
		TunnelID: "a3039a3f-329c-452f-a3ef-48afa025b95b", Version: "2026.10.7", Ready: 4, HaveReady: true,
		Locations: []string{"fra03", "fra08", "fra14", "fra17"}, Requests: 25713, Errors: 93, Statuses: map[string]uint64{"2xx": 20000, "5xx": 7},
		Remote: true, Routes: []priv.Route{
			{Host: "site.example.com", Service: "http://web:80"},
			{Host: "a-very-long-subdomain-name.example.com", Path: "/api", Service: "http://site-database-with-a-long-name:5432"},
			{Host: "elsewhere.example.com", Service: "http://10.0.0.5:8080"},
		},
		Origins: []priv.OriginError{{Host: "site.example.com", Count: 40, Recent: 3, Last: now.Add(-5 * time.Minute), Error: "nothing is listening on the app's port"}},
		Drops:   3, LastDrop: now.Add(-6 * time.Hour)}}
	m.facts.Sites = []sites.Result{
		{URL: "https://site.example.com", Host: "site.example.com", Route: true, Status: 502, At: now},
		{URL: "https://a-very-long-subdomain-name.example.com/api", Host: "a-very-long-subdomain-name.example.com", Route: true, Status: 200, Took: 180 * time.Millisecond, At: now, CertExpires: now.Add(60 * 24 * time.Hour)},
		{URL: "https://status.elsewhere-with-a-long-name.example.org/health", Host: "status.elsewhere-with-a-long-name.example.org", Status: 200, Took: 2 * time.Second, At: now},
	}
	m.hist.samples = make([]history.Sample, 0, 7*24*12)
	for i := 7*24*60 - 5; i >= 0; i -= 5 {
		at := m.now.Add(-time.Duration(i) * time.Minute)
		wave := float64((i / 60) % 24)
		m.hist.samples = append(m.hist.samples, history.Sample{At: at, CPU: 10 + wave*3, Mem: 60 + wave, Load: 0.2, Rx: 1e5 * wave, Tx: 2e4 * wave, IO: []float64{3e4 * wave, 5e5 * wave},
			Disks: map[string]float64{"/": 80 + float64(i)/10080*-10}})
	}
	m.hist.at = time.Now()
	m.facts.ImageChecks = []registry.Check{{Container: "web", Ref: "nginx:1.27", Newer: true, Remote: "sha256:abc", At: now}}
	m.dock.apps = []appFolder{
		{name: "site", dir: "/home/debian/apps/site", compose: "/home/debian/apps/site/compose.yaml"},
		{name: "a-sleeping-app-with-a-long-name", dir: "/home/debian/apps/a-sleeping-app-with-a-long-name", compose: "/home/debian/apps/a-sleeping-app-with-a-long-name/docker-compose.yml"},
	}
	m.facts.At = now
	m.updateVersion = "v9.9.9"
	m.evaluate()
	return m
}

// checkFrame fails unless every line is exactly as wide as the terminal
// and there are exactly as many lines as it is tall.
func checkFrame(t *testing.T, name string, frame string, w, h int) {
	t.Helper()
	lines := strings.Split(frame, "\n")
	if len(lines) != h {
		t.Errorf("%s at %dx%d: %d lines, want %d", name, w, h, len(lines), h)
	}
	for i, line := range lines {
		if got := tea.Width(line); got != w {
			t.Errorf("%s at %dx%d: line %d is %d wide: %q", name, w, h, i, got, line)
			return
		}
	}
}

var sizes = [][2]int{
	{30, 10}, {34, 20}, {40, 24}, {45, 32}, {50, 40}, {60, 20}, {71, 30},
	{72, 30}, {90, 40}, {109, 30}, {110, 30}, {130, 45}, {200, 60},
}

// newTabs fills in what the Storage, Network and Agents tabs show.
func newTabs(m *Model) {
	now := time.Now()
	m.du = map[string]duEntry{"/": {at: now, u: priv.DirUsage{Path: "/", Size: 37 << 30, Children: []priv.DirSize{
		{Path: "/var", Size: 20 << 30}, {Path: "/home/a-user-with-a-very-long-name-indeed", Size: 9 << 30}, {Path: "/usr", Size: 3 << 30}, {Path: "/etc", Size: 4 << 10},
	}}}}
	m.clean = cleanState{at: now, c: priv.Cleanable{Journal: 2 << 30, AptCache: 300 << 20, Autoremove: []string{"libfoo1"}, AutoremoveSize: 40 << 20}}
	m.dock.unused = []priv.UnusedImage{{Ref: "ghcr.io/someone/an-app-with-a-long-name:1.0.0-beta.7", ID: "sha256:aa", Size: 400 << 20}, {ID: "sha256:bb", Size: 30 << 20}}
	m.net = netState{loaded: true,
		ifaces: []metrics.Interface{{Name: "ens3", Up: true, Addrs: []string{"203.0.113.50", "2001:db8:701:1100:aaaa:bbbb:cccc:45f"}, RxBytes: 125 << 30, TxBytes: 8 << 30}, {Name: "veth1", Virtual: true}},
		results: []speedtest.Result{
			{At: now.Add(-time.Hour), Down: 9.4e8, Up: 4.1e7, Ping: 12 * time.Millisecond, Jitter: 900 * time.Microsecond, Server: "FRA", Moved: 600 << 20},
			{At: now.Add(-30 * time.Hour), Down: 8.1e5, Up: 2.2e9, Ping: 140 * time.Millisecond, Jitter: 30 * time.Millisecond},
		}}
	m.agents = agentsState{at: now, list: []agents.Agent{
		{ID: "claude", Name: "Claude Code", Version: "2.9.1", Model: "claude-fable-5-2", LastActive: now.Add(-time.Minute),
			Today: agents.Tokens{Input: 1200, Output: 45000, CacheRead: 8 << 20, CacheWrite: 300000}, Week: agents.Tokens{Input: 9000, Output: 400000, CacheRead: 190 << 20},
			Daily: [agents.Days]uint64{0, 5 << 20, 90 << 20, 0, 60 << 20, 30 << 20, 8 << 20}, SessionsToday: 1, SessionsWeek: 7,
			Models: map[string]uint64{"claude-fable-5-2": 180 << 20, "claude-haiku-5-5": 10 << 20}, LogSource: "~/.claude/projects", LimitsNote: "Claude Code doesn't write its plan limits to disk."},
		{ID: "codex", Name: "Codex", Version: "0.167.2", Plan: "plus", Model: "gpt-6.1-with-a-long-name", LastActive: now.Add(-9 * time.Hour),
			Week: agents.Tokens{Input: 5000, Output: 90000, CacheRead: 200 << 20}, Daily: [agents.Days]uint64{1 << 20, 0, 0, 0, 0, 0, 0}, SessionsWeek: 10,
			Models: map[string]uint64{"gpt-6.1-with-a-long-name": 200 << 20}, LogSource: "~/.codex/sessions", LimitsAt: now.Add(-9 * time.Hour),
			Limits: []agents.Window{{Name: "5 hours", Used: 0}, {Name: "Week", Used: 93, Resets: now.Add(50 * time.Hour)}}},
		{ID: "antigravity", Name: "Antigravity", Version: "1.5.27", Model: "gemini-4-neon-medium", LastActive: now.Add(-2 * time.Minute),
			Today: agents.Tokens{Input: 25000, Output: 4000, CacheRead: 120000}, Week: agents.Tokens{Input: 80000, Output: 12000, CacheRead: 400000},
			Daily: [agents.Days]uint64{0, 0, 0, 100000, 0, 240000, 149000}, SessionsToday: 2, SessionsWeek: 4,
			Models: map[string]uint64{"gemini-4-neon-medium": 492000}, LogSource: "~/.gemini/antigravity-cli", LimitsSource: "agy usage", LimitsAt: now.Add(-time.Minute),
			Limits: []agents.Window{{Name: "Gemini, 5h", Used: 3, Resets: now.Add(3 * time.Hour)}, {Name: "Gemini, Week", Used: 48, Resets: now.Add(72 * time.Hour)}}},
	}}
}

// services gives the Agents tab two keys, the second with nothing left.
func services(m *Model) {
	m.env.Config.Agents.OpenRouterKey = config.Keys{{Secret: "sk-or-v1-test"}, {Secret: "sk-or-v1-spent"}}
	m.agents.servicesAt = time.Now()
	m.agents.services = []agents.Service{
		{ID: "openrouter", Name: "OpenRouter", Label: "sk-or-v1-abc...123", HaveSpend: true, Today: 0.0042, Week: 3.1, Month: 12.4, AllTime: 25.75,
			HaveLimit: true, Limit: 50, Remaining: 4.25, Reset: "monthly", HaveCredits: true, Bought: 100.5, Used: 25.75, FreeUsed: 12, FreeLimit: 1000},
		{ID: "openrouter", Name: "OpenRouter", N: 1, Tail: "pent", HaveSpend: true, Month: 2, Blocked: true},
	}
}

var screens = map[string]func(m *Model){
	"overview":          func(m *Model) {},
	"storage":           func(m *Model) { newTabs(m); m.switchTab(tabStorage) },
	"storage-measuring": func(m *Model) { m.switchTab(tabStorage) },
	"storage-last":      func(m *Model) { newTabs(m); m.switchTab(tabStorage); m.move(1 << 20) },
	"volume":            func(m *Model) { newTabs(m); m.switchTab(tabStorage); m.openItem(tabStorage, "vol:/") },
	"network":           func(m *Model) { newTabs(m); m.switchTab(tabNetwork) },
	"network-empty":     func(m *Model) { m.switchTab(tabNetwork) },
	"speedtest":         func(m *Model) { newTabs(m); m.switchTab(tabNetwork); m.openItem(tabNetwork, "speedtest") },
	"speedtest-running": func(m *Model) {
		newTabs(m)
		m.switchTab(tabNetwork)
		m.runSpeedTest(speedFix)
	},
	"agents":          func(m *Model) { newTabs(m); m.switchTab(tabAgents) },
	"agents-none":     func(m *Model) { m.agents.at = time.Now(); m.switchTab(tabAgents) },
	"agents-services": func(m *Model) { newTabs(m); services(m); m.switchTab(tabAgents); m.move(1 << 20) },
	"service": func(m *Model) {
		newTabs(m)
		services(m)
		m.switchTab(tabAgents)
		m.openItem(tabAgents, "service:openrouter")
	},
	"agents-keys": func(m *Model) {
		newTabs(m)
		services(m)
		m.env.Config.Agents.OpenRouterKey = config.Keys{{Secret: "sk-or-v1-test"}, {Name: "side project", Secret: "sk-or-v1-other7777"}, {Secret: "sk-or-v1-third8888"}}
		m.agents.services = append(m.agents.services[:1:1],
			agents.Service{ID: "openrouter", Name: "OpenRouter", N: 1, KeyName: "side project", Tail: "7777", Label: "sk-or-v1-def...456", HaveSpend: true, Today: 1.2, Week: 6.5, Month: 31, AllTime: 80, FreeUsed: 3, FreeLimit: 50},
			agents.Service{ID: "openrouter", Name: "OpenRouter", N: 2, Tail: "8888", Err: "the key was refused"},
			m.agents.services[1])
		m.switchTab(tabAgents)
		m.move(1 << 20)
	},
	"service-refused": func(m *Model) {
		newTabs(m)
		services(m)
		m.agents.services[1] = agents.Service{ID: "openrouter", Name: "OpenRouter", N: 1, Err: "the key was refused"}
		m.switchTab(tabAgents)
	},
	"agent":        func(m *Model) { newTabs(m); m.switchTab(tabAgents); m.openItem(tabAgents, "agent:claude") },
	"agent-limits": func(m *Model) { newTabs(m); m.switchTab(tabAgents); m.openItem(tabAgents, "agent:codex") },
	"prune-unused": func(m *Model) { newTabs(m); m.switchTab(tabStorage); m.openItem(tabStorage, "prune") },
	"detail":       func(m *Model) { m.openSelected() },
	"confirm": func(m *Model) {
		m.openItem(tabSettings, "restart")
		m.chooseFix(m.detailFor(m.modal.key).fixes[0])
	},
	"help":      func(m *Model) { m.openKeys() },
	"docker":    func(m *Model) { m.switchTab(tabServices) },
	"container": func(m *Model) { m.switchTab(tabServices); m.openItem(tabServices, "ctr:web") },
	"project":   func(m *Model) { m.switchTab(tabServices); m.openItem(tabServices, "proj:site") },
	"prune":     func(m *Model) { m.switchTab(tabServices); m.openItem(tabServices, "prune") },
	"tunnel": func(m *Model) {
		m.switchTab(tabNetwork)
		m.openItem(tabNetwork, "tunnel:cloudflared-tunnel-with-a-long-name")
	},
	"route": func(m *Model) {
		m.switchTab(tabNetwork)
		m.openItem(tabNetwork, "route:a-very-long-subdomain-name.example.com/api")
	},
	"app": func(m *Model) {
		m.switchTab(tabServices)
		m.openItem(tabServices, "app:/home/debian/apps/a-sleeping-app-with-a-long-name")
	},
	"docker-last": func(m *Model) { m.switchTab(tabServices); m.move(1 << 20) },
	"logs":        func(m *Model) { m.openLog(ownLog) },
	"logs-everything": func(m *Model) {
		m.openLog("")
		m.Update(logsMsg{lines: logEntries(madeUpLog(m.now)), missing: "a-container-with-quite-a-long-name's", more: true})
	},
	"logs-container": func(m *Model) {
		logOfWeb(m, "2026-11-10T13:00:00.000000000Z GET / 200 "+strings.Repeat("very long line ", 20)+"\n2026-11-10T13:00:01Z ERROR something broke\nno timestamp here\n")
	},
	"logs-held": func(m *Model) {
		logOfWeb(m, strings.Repeat("2026-11-10T13:00:00Z line\n2026-11-10T13:00:00Z other\n", 100))
		m.move(-20)
	},
	"logs-typing": func(m *Model) { logOfWeb(m, "2026-11-10T13:00:00Z line\n"); press(m, "fnothing") },
	"menu":        func(m *Model) { newTabs(m); m.toggleMenu() },
	"keys":        func(m *Model) { m.openKeys() },
	"thresholds": func(m *Model) {
		m.switchTab(tabSettings)
		in, _ := m.inSection(tabSettings, "set:thresholds.load_crit")
		m.modal = in
	},
	"security": func(m *Model) { m.switchTab(tabSecurity) },
	"settings": func(m *Model) { m.switchTab(tabSettings) },
	"settings-last": func(m *Model) {
		m.switchTab(tabSettings)
		m.move(1 << 20)
	},
	"section":        func(m *Model) { m.switchTab(tabSettings); m.openItem(tabSettings, "sec:backups") },
	"setting-choice": func(m *Model) { m.switchTab(tabSettings); m.openItem(tabSettings, "set:design") },
	"setting-input": func(m *Model) {
		m.switchTab(tabSettings)
		m.openItem(tabSettings, "set:notify.ntfy_url")
		m.chooseFix(m.detailFor(m.modal.key).fixes[0])
	},
	"updates": func(m *Model) { m.switchTab(tabSecurity) },
	"security-last": func(m *Model) {
		m.switchTab(tabSecurity)
		m.move(1 << 20)
	},
	"key": func(m *Model) {
		m.switchTab(tabSecurity)
		m.openItem(tabSecurity, "key:debian:SHA256:AAAAbbbbCCCCddddEEEEffffGGGGhhhhIIIIjjjjKKK")
	},
	"key-add": func(m *Model) { m.switchTab(tabSecurity); m.openItem(tabSecurity, "do:keyadd:debian") },
	"key-typed": func(m *Model) {
		m.switchTab(tabSecurity)
		m.openItem(tabSecurity, "do:keyadd:debian")
		m.modal.input.SetValue("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGthEC3exNQSmVGJF5mrLIKNsnnnFtMLZKfIOeAzHOfD me@laptop")
	},
	"port":      func(m *Model) { m.switchTab(tabNetwork); m.openItem(tabNetwork, "port:tcp:5355:systemd-resolve") },
	"pkg":       func(m *Model) { m.switchTab(tabSettings); m.openItem(tabSettings, "pkg:libssl3t64") },
	"stale":     func(m *Model) { m.switchTab(tabSettings); m.openItem(tabSettings, "stale:systemd") },
	"services":  func(m *Model) { m.switchTab(tabServices) },
	"unit":      func(m *Model) { m.switchTab(tabServices); m.openItem(tabServices, "unit:ssh.service") },
	"timer":     func(m *Model) { m.switchTab(tabServices); m.openItem(tabServices, "timer:apt-daily.timer") },
	"procs":     func(m *Model) { m.switchTab(tabCPU) },
	"procs-mem": func(m *Model) { m.switchTab(tabMemory) },
	"proc":      func(m *Model) { m.switchTab(tabCPU); m.openItem(tabCPU, "pid:4242") },
}

// logOfWeb shows the log of a container on the Logs page.
func logOfWeb(m *Model, text string) {
	m.openLog("ctr:web")
	m.Update(logsMsg{source: "ctr:web", lines: parseLogs(text)})
}

func TestEveryScreenFitsEverySize(t *testing.T) {
	for _, size := range sizes {
		w, h := size[0], size[1]
		for name, setup := range screens {
			m := testModel(t)
			m.width, m.height = w, h
			setup(m)
			checkFrame(t, name, m.render(), w, h)
		}
	}
}

func TestTooSmallSaysSo(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 20, 8
	if !strings.Contains(m.render(), "bigger") {
		t.Fatal("tiny terminals should ask for more room")
	}
}

func TestWorstResultIsSelectedFirst(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40 // on a phone nothing is lit
	m.syncLists()
	if got := m.selectedID(); got != "need:"+m.alerts()[0].ID {
		t.Fatalf("selected %s first, want the worst", got)
	}
}

func TestSelectionFollowsResultAcrossUpdates(t *testing.T) {
	m := testModel(t)
	id := "also:" + m.notes()[len(m.notes())-1].ID
	m.lists[tabNow].pick(id, m.items(tabNow))
	m.facts.FailedUnits = nil // results shift
	m.evaluate()
	m.syncLists()
	if got := m.selectedID(); got != id {
		t.Fatalf("selection moved to %s, want %s", got, id)
	}
}

func TestPhoneLayoutScrollsToSelection(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 40, 16
	m.render()
	m.move(1 << 20) // last
	frame := m.render()
	if m.lists[tabNow].scroll == 0 {
		t.Fatal("expected the page to scroll to the last result")
	}
	if !strings.Contains(ansi.Strip(frame), "Passed checks") {
		t.Fatal("the selected row should be on screen")
	}
}

func TestTapOpensResult(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 45, 40
	m.render()
	worst := m.alerts()[0]
	x, y := find(t, m.render(), worst.Title[:20])
	m.handleMouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.modal == nil || m.modal.key != "result:"+worst.ID {
		t.Fatalf("a tap should open it, got %v", m.modal)
	}
}

func TestDangerousFixNeedsConfirmAndCountdown(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40 // on a phone nothing is lit
	m.openItem(tabSettings, "restart")
	fixes := m.detailFor(m.modal.key).fixes
	if len(fixes) == 0 {
		t.Fatal("reboot result missing")
	}
	if cmd := m.chooseFix(fixes[0]); cmd != nil {
		t.Fatal("a dangerous fix must not run before it's confirmed")
	}
	if m.modal.stage != stageConfirm {
		t.Fatalf("stage %v, want confirm", m.modal.stage)
	}
	if !asks(m) {
		t.Fatal("Cancel should be lit so Enter alone doesn't reboot")
	}
	m.confirmFix()
	if m.modal.stage != stageCountdown || m.modal.count != 10 {
		t.Fatalf("stage %v count %d, want a 10s countdown", m.modal.stage, m.modal.count)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.modal.stage != stageView {
		t.Fatal("esc should cancel the countdown")
	}
	if cmd := m.countdownTick(m.modal.countID); cmd != nil {
		t.Fatal("a cancelled countdown must not keep going")
	}
}

// find is where text is in a frame.
func find(t *testing.T, frame, text string) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(frame), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			return tea.Width(before), y
		}
	}
	t.Fatalf("%q isn't drawn:\n%s", text, ansi.Strip(frame))
	return 0, 0
}

func TestTabsSwitchByKeyAndTap(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 130, 40
	for _, tb := range tabs {
		press(m, tb.key)
		if m.tab != tb.id {
			t.Fatalf("%s should open %s", tb.key, tb.name)
		}
	}
	// On a phone the main pages are at the bottom, three rows tall for a
	// thumb; wider, they're all in the top row.
	m.width, m.height = 45, 30
	x, _ := find(t, m.render(), "Services")
	for y := m.height - 3; y < m.height; y++ {
		m.switchTab(tabNow)
		m.render()
		m.handleMouse(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
		if m.tab != tabServices {
			t.Fatalf("tapping Services on row %d should go there", y)
		}
	}
	for _, width := range []int{90, 130} {
		m.width = width
		m.switchTab(tabNow)
		x, y := find(t, m.render(), "Services")
		m.handleMouse(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
		if y != 0 || m.tab != tabServices {
			t.Fatalf("width %d: tapping Services should open it", width)
		}
	}
}

func TestAppsAreItems(t *testing.T) {
	m := testModel(t)
	got := strings.Join(m.items(tabServices), " ")
	for _, want := range []string{"proj:site", "ctr:worker", "app:/home/debian/apps/a-sleeping-app-with-a-long-name"} {
		if !strings.Contains(" "+got+" ", " "+want+" ") {
			t.Errorf("no %s: %s", want, got)
		}
	}
	if strings.Contains(got, " ctr:web ") {
		t.Error("an app is one row, whatever its containers")
	}
	// What's down comes first.
	if rows := m.appRows(); rows[0].row.Level == design.Calm {
		t.Errorf("first is %+v", rows[0])
	}
}

func TestContainerActionsFitState(t *testing.T) {
	m := testModel(t)
	m.tab = tabServices
	labels := func(key string) string {
		var out []string
		for _, f := range m.detailFor(key).fixes {
			out = append(out, f.Label)
		}
		return strings.Join(out, ",")
	}
	if got := labels("ctr:web"); got != "Logs,Shell,Restart,Stop" {
		t.Errorf("running container: %s", got)
	}
	if got := labels("ctr:worker"); got != "Logs,Start,Remove" {
		t.Errorf("stopped container: %s", got)
	}
	for _, f := range m.detailFor("ctr:web").fixes {
		if (f.Label == "Stop") != f.Danger {
			t.Errorf("%s: danger=%v", f.Label, f.Danger)
		}
	}
}

func TestProjectUpdateRespectsRoom(t *testing.T) {
	m := testModel(t)
	has := func(label string) bool {
		for _, f := range m.detailFor("proj:site").fixes {
			if f.Label == label {
				return true
			}
		}
		return false
	}
	if !has("Update") || !has("Rebuild") {
		t.Fatal("plenty of room should offer pull and rebuild")
	}
	m.dock.preflight["site"] = preflightState{p: priv.Preflight{Free: 1 << 30, Images: 2 << 30, MemAvailable: 2 << 30}}
	if has("Update") || !has("Clean up") {
		t.Fatal("no room: don't offer the pull, offer to free space")
	}
	m.dock.preflight["site"] = preflightState{p: priv.Preflight{Free: 20 << 30, Images: 2 << 30, MemAvailable: 256 << 20}}
	if !has("Update") || has("Rebuild") {
		t.Fatal("low memory: pulling is fine, building isn't")
	}
	m.dock.preflight["site"] = preflightState{loading: true}
	if has("Update") {
		t.Fatal("wait for the check before offering an update")
	}
}

func TestRoom(t *testing.T) {
	const g = 1 << 30
	for _, c := range []struct {
		p              priv.Preflight
		build          bool
		blocked, warns bool
	}{
		{priv.Preflight{Free: 50 * g, Images: 2 * g}, false, false, false},
		{priv.Preflight{Free: 4 * g, Images: 2 * g}, false, false, true},
		{priv.Preflight{Free: 2 * g, Images: 2 * g}, false, true, false},
		{priv.Preflight{Free: 50 * g, Images: 2 * g, MemAvailable: 1 * g}, true, false, true},
		{priv.Preflight{Free: 50 * g, Images: 2 * g, MemAvailable: 100 << 20}, true, true, false},
	} {
		blocked, warn := ops.Room(c.p, c.build)
		if (blocked != "") != c.blocked || (warn != "") != c.warns {
			t.Errorf("%+v build=%v: blocked=%q warn=%q", c.p, c.build, blocked, warn)
		}
	}
}

func TestParseLogs(t *testing.T) {
	lines := parseLogs("2026-11-10T13:00:00.123456789Z \x1b[31mred\x1b[0m text\r\nplain\tline\n\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines", len(lines))
	}
	if lines[0].at.IsZero() || lines[0].text != "red text" {
		t.Errorf("first: %+v", lines[0])
	}
	if !lines[1].at.IsZero() || lines[1].text != "plain    line" {
		t.Errorf("second: %+v", lines[1])
	}
}

// The Logs page follows the newest line until another is selected, and
// stays on that line while new ones come in.
func TestLogsFollowAndScroll(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 45, 20
	var text strings.Builder
	line := func(i int) string {
		return m.now.Add(time.Duration(i)*time.Second).Format(time.RFC3339) + fmt.Sprintf(" line %d\n", i)
	}
	for i := range 100 {
		text.WriteString(line(i))
	}
	logOfWeb(m, text.String())
	hasAll(t, shown(m), "line 99")
	// The newest is at the top, under its day.
	_, today := find(t, shown(m), "Today")
	_, newest := find(t, shown(m), "line 99")
	if _, y := find(t, shown(m), "line 98"); today+1 != newest || y != newest+1 {
		t.Errorf("Today is in row %d, line 99 in %d and line 98 in %d", today, newest, y)
	}
	// The first step lights the newest, and a step up from it lets go.
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	if l, _ := m.logLine(); !m.logs.held || l.Say != "line 99" {
		t.Fatalf("the first ↓ went to %q, lit %v", l.Say, m.logs.held)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.logs.held {
		t.Fatal("↑ from the newest should follow again")
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyUp})
	if l, _ := m.logLine(); !m.logs.held || l.Say != "line 99" {
		t.Fatalf("↑ from the second went to %q, lit %v", l.Say, m.logs.held)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyDown})
	if l, _ := m.logLine(); !m.logs.held || l.Say != "line 98" {
		t.Fatalf("↓ went to %q", l.Say)
	}
	_, was := find(t, shown(m), "line 98")
	text.WriteString(line(100))
	m.Update(logsMsg{source: "ctr:web", lines: parseLogs(text.String())})
	if l, _ := m.logLine(); l.Say != "line 98" {
		t.Fatalf("a new line moved the selection to %q", l.Say)
	}
	if _, y := find(t, shown(m), "line 98"); y != was {
		t.Errorf("a new line moved what's read from row %d to %d", was, y)
	}
	press(m, "G")
	hasAll(t, shown(m), "line 0")
	press(m, "g")
	hasAll(t, shown(m), "Today", "line 100")
	if l, _ := m.logLine(); m.logs.held || l.Say != "line 100" {
		t.Fatalf("g should follow the newest, at %q", l.Say)
	}
	// Scrolled down without choosing a line, it stays there too.
	for range 5 {
		m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	_, was = find(t, shown(m), "line 88")
	text.WriteString(line(101))
	m.Update(logsMsg{source: "ctr:web", lines: parseLogs(text.String())})
	if _, y := find(t, shown(m), "line 88"); y != was {
		t.Errorf("a new line moved what's scrolled to from row %d to %d", was, y)
	}
	// What another source says doesn't land here.
	m.Update(logsMsg{source: "ctr:worker", lines: parseLogs(line(5))})
	if len(m.logs.lines) != 102 {
		t.Error("another log's lines came in")
	}
}

// The first tap on a log's line selects it, which shows all of it, also on
// a phone, and the second opens what wrote it: see the exceptions in
// docs/design.md.
func TestTapOnALogLineSelects(t *testing.T) {
	for _, width := range []int{45, 130} {
		m := testModel(t)
		m.width, m.height = width, 30
		at := m.now.Format(time.RFC3339)
		logOfWeb(m, at+" first\n"+at+" second\n"+at+" third\n")
		tap := func() {
			x, y := find(t, m.render(), "second")
			m.handleMouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		}
		tap()
		if l, _ := m.logLine(); m.tab != tabLogs || m.modal != nil || l.Say != "second" {
			t.Fatalf("width %d: a tap went to %q", width, l.Say)
		}
		tap()
		if m.modal == nil || m.modal.key != "ctr:web" {
			t.Fatalf("width %d: the second tap opened %v", width, m.modal)
		}
	}
}

// / is Find on every page, and the last row says so on each. On Logs f
// filters the lines, and typing a word doesn't do what its letters do.
func TestSlashFindsEverywhere(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 30
	logOfWeb(m, "2026-11-10T13:00:00Z GET /a 200\n2026-11-10T13:00:01Z ERROR it broke\n2026-11-10T13:00:02Z GET /b 200\n")
	press(m, "fget q")
	if m.find != nil || !m.logs.typing || m.logs.input.Value() != "get q" {
		t.Fatalf("f on Logs: find %v, %q", m.find, m.logs.input.Value())
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if f := shown(m); strings.Contains(f, "broke") || !strings.Contains(f, "GET /a") || !strings.Contains(f, "GET /b") {
		t.Errorf("filtered:\n%s", f)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	press(m, "v")
	if f := shown(m); !strings.Contains(f, "broke") || strings.Contains(f, "GET") {
		t.Errorf("only errors:\n%s", f)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	hasAll(t, shown(m), "broke", "GET /a")
	press(m, "e")
	if l, _ := m.logLine(); l.Say != "ERROR it broke" {
		t.Errorf("e went to %q", l.Say)
	}
	for _, tb := range tabs {
		m.switchTab(tb.id)
		for _, m.width = range []int{80, 100, 200} {
			if rows := strings.Split(shown(m), "\n"); !strings.HasSuffix(strings.TrimSpace(rows[m.height-1]), "/ find   ? keys") {
				t.Errorf("at %d %s doesn't end with Find and the keys: %s", m.width, tb.name, rows[m.height-1])
			}
		}
		m.openKeys()
		if rows := strings.Split(shown(m), "\n"); !strings.Contains(rows[m.height-1], "/ find   ? keys") {
			t.Errorf("with details open the last row is %s", rows[m.height-1])
		}
		m.modal = nil
		press(m, "/")
		if m.find == nil {
			t.Errorf("/ on %s should open Find", tb.name)
		}
		m.find = nil
	}
}

// The same line again and again is one, with how many, and a time isn't
// said twice.
func TestDrawnLog(t *testing.T) {
	got := drawnLog(parseLogs("2026-11-10T13:00:00Z tick\n2026-11-10T13:00:05Z tick\n2026-11-10T13:00:06Z 2026-11-10 16:00:06.404 +03 LOG x\n2026-11-10T13:00:07Z time=2026-11-10T13:00:07.1Z level=warn msg=y\n"))
	if len(got) != 3 || got[0].Times != 2 || got[0].When != "13:00:05" || got[1].Say != "LOG x" || got[2].Say != "level=warn msg=y" || got[2].Level != design.Warn {
		t.Errorf("%+v", got)
	}
}

func TestAddKeyGoesStraightToInput(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabSecurity)
	m.openItem(tabSecurity, "do:keyadd:debian")
	if m.modal == nil || m.modal.stage != stageInput {
		t.Fatal("Add a key should open the key field directly")
	}
	// Typing goes to the field, even keys that mean something elsewhere.
	for _, r := range "q1?" {
		m.handleKey(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if m.modal == nil || m.modal.input.Value() != "q1?" || m.tab != tabSecurity {
		t.Fatalf("keys leaked out of the field: %+v", m.modal)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.modal == nil || m.modal.err == "" || m.modal.stage != stageInput {
		t.Fatal("a bad key should be refused in place")
	}
	m.Update(tea.PasteMsg{Content: "ssh-ed25519 " + strings.Fields(testPubKey)[1] + " me@laptop"})
	m.modal.input.SetValue(strings.TrimPrefix(m.modal.input.Value(), "q1?"))
	if note, problem := checkInput("key", m.modal.input.Value()); problem != "" || !strings.Contains(note, "SHA256:") {
		t.Fatalf("pasted key not recognised: %q %q", note, problem)
	}
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.modal != nil {
		t.Fatal("esc should close a direct action")
	}
}

func TestInputArgsReachTheFix(t *testing.T) {
	m := testModel(t)
	m.switchTab(tabSecurity)
	m.openItem(tabSecurity, "do:fw:deny")
	m.modal.input.SetValue("198.51.100.7")
	m.submitInput()
	// No helper in tests, so it stops at "locked", but the fix carries the value.
	if m.modal.fix.Args["ip"] != "198.51.100.7" || m.modal.fix.Args["caller_ip"] != "203.0.113.50" {
		t.Fatalf("args %v", m.modal.fix.Args)
	}
}

func TestOwnSessionAndKeyAreProtected(t *testing.T) {
	m := testModel(t)
	b := func() *detailBuilder { return &detailBuilder{t: m.th} }
	if d, _ := m.securityDetail("sess:60", b()); len(d.fixes) != 0 {
		t.Fatal("offered to end your own session")
	}
	if d, _ := m.securityDetail("sess:12", b()); len(d.fixes) != 1 || !d.fixes[0].Danger {
		t.Fatal("other sessions should be endable, with a confirmation")
	}
	if d, _ := m.securityDetail("key:debian:SHA256:24zRnbKRJ19wQ5mHB7jiO1axVccfHWsToUojIeLv2j0", b()); len(d.fixes) != 0 {
		t.Fatal("offered to remove the key you're logged in with")
	}
}

func TestResultsMarkTheirTab(t *testing.T) {
	for id, want := range map[string]tabID{"ctr:web": tabServices, "ssh:passwords": tabSecurity, "updates:auto": tabSettings, "reboot": tabSettings, "load": tabCPU, "memory": tabMemory, "disk:/": tabStorage, "site:x": tabNetwork, "spend:x": tabAgents} {
		if got := resultTab(id); got != want {
			t.Errorf("%s: tab %d, want %d", id, got, want)
		}
	}
}

const testPubKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGthEC3exNQSmVGJF5mrLIKNsnnnFtMLZKfIOeAzHOfD"

func TestServicesGroupByState(t *testing.T) {
	m := testModel(t)
	ids := m.items(tabServices)
	const failed = "unit:a-service-with-a-really-long-name-for-testing.service"
	if i := slices.Index(ids, "result:"+failed); i < 0 || i > slices.Index(ids, "unit:ssh.service") {
		t.Errorf("what failed comes before what runs: %v", ids)
	}
	if slices.Contains(ids, failed) {
		t.Errorf("what failed is there twice: %v", ids)
	}
	for _, want := range []string{"unit:docker.service", "timer:apt-daily.timer", "cron:job:0", "cron:every:daily", "unit:cron.service"} {
		if !slices.Contains(ids, want) {
			t.Errorf("no %s: %v", want, ids)
		}
	}
}

func TestVitalServicesCantBeStopped(t *testing.T) {
	m := testModel(t)
	m.tab = tabServices
	labels := func(key string) string {
		var out []string
		for _, f := range m.detailFor(key).fixes {
			out = append(out, f.Label)
		}
		return strings.Join(out, ",")
	}
	if got := labels("unit:ssh.service"); got != "Logs,Reload,Restart" {
		t.Fatalf("ssh: %s", got)
	}
	if got := labels("unit:cron.service"); got != "Logs,Start,Disable" {
		t.Fatalf("cron: %s", got)
	}
	if f := fixCalled(t, m, "unit:docker.service", "Restart"); !f.Danger {
		t.Fatal("restarting docker should ask first")
	}
}

func TestProcsSortAndProtect(t *testing.T) {
	m := testModel(t)
	first := func(tab tabID) string {
		for _, id := range m.items(tab) {
			if strings.HasPrefix(id, "pid:") {
				return id
			}
		}
		return ""
	}
	if got := first(tabCPU); got != "pid:4242" {
		t.Fatalf("CPU is by CPU: %s", got)
	}
	if got := first(tabMemory); got != "pid:5000" {
		t.Fatalf("Memory is by memory: %s", got)
	}
	d := m.detailFor("pid:4242")
	if f := fixCalled(t, m, "pid:4242", "Stop"); f.Args["start"] != "9999" || !f.Danger {
		t.Fatalf("fixes %+v", d.fixes)
	}
	if !slices.Contains(d.opens(), "ctr:site-database-with-a-long-name") {
		t.Fatalf("no way to its container: %v", d.opens())
	}
	if d := m.detailFor("pid:1"); len(d.fixes) != 0 {
		t.Fatal("offered to stop PID 1")
	}
	if d := m.detailFor("pid:5000"); d.fixes[0].Label != "Normal priority" {
		t.Fatalf("niced process: %+v", d.fixes)
	}
}

func TestOpenLinksSwitchTabs(t *testing.T) {
	m := testModel(t)
	m.runFix(health.Fix{Special: "open:services:unit:ssh.service"})
	if m.tab != tabServices || m.modal == nil || m.modal.key != "unit:ssh.service" {
		t.Fatalf("tab %d modal %+v", m.tab, m.modal)
	}
}

func TestSingleContainerProjectIsOneItem(t *testing.T) {
	m := testModel(t)
	m.tab = tabServices
	m.facts.Containers = append(m.facts.Containers, priv.Container{Name: "blog-app", State: "running", Image: "ghost:5", Project: "blog", Service: "app",
		WorkingDir: "/home/debian/apps/blog", ConfigFiles: "/home/debian/apps/blog/compose.yaml", Started: time.Now().Add(-time.Hour)})
	m.dock.preflight["blog"] = preflightState{p: priv.Preflight{Free: 20 << 30, Images: 1 << 30, MemAvailable: 2 << 30}}
	ids := strings.Join(m.items(tabServices), " ")
	if !strings.Contains(ids, "proj:blog") || strings.Contains(ids, "ctr:blog-app") {
		t.Fatalf("items %s", ids)
	}
	var labels []string
	for _, f := range m.detailFor("proj:blog").fixes {
		labels = append(labels, f.Label)
	}
	if got := strings.Join(labels, ","); got != "Logs,Shell,Open folder,Backups,Restart,Stop,Update,Rebuild,Schedule updates" {
		t.Fatalf("actions %s", got)
	}
	// The container's row opens the project too.
	m.width, m.height = 45, 60
	m.switchTab(tabServices)
	x, y := find(t, m.render(), "  blog ")
	m.handleMouse(tea.MouseClickMsg{X: x + 3, Y: y, Button: tea.MouseLeft})
	if m.modal == nil || m.modal.key != "proj:blog" {
		t.Fatalf("tap opened %+v", m.modal)
	}
	for _, sz := range sizes {
		m.modal = nil
		m.width, m.height = sz[0], sz[1]
		checkFrame(t, "single", m.render(), sz[0], sz[1])
		m.openItem(tabServices, "proj:blog")
		checkFrame(t, "single-detail", m.render(), sz[0], sz[1])
	}
}

// Arrows go down through what opens and then what can be done, and back up,
// whether they're ↑↓ or ←→. Past the ends they scroll. Only tab goes to the
// way out, and round.
func TestArrowsGoDownTheChoices(t *testing.T) {
	for _, width := range []int{46, 120} {
		m := testModel(t)
		m.width, m.height = width, 40
		m.openItem(tabCPU, "pid:5000")
		m.render()
		d, n := m.modal, len(openButtons(m))
		if n < 4 || !m.opened(d).brief {
			t.Fatalf("not much of a card, with %d choices", n)
		}
		d.focus, d.link, d.arrived = 0, "", true
		for _, keys := range [][2]string{{"down", "up"}, {"right", "left"}, {"j", "k"}} {
			for i := 1; i < n+2; i++ {
				m.modalKey(keys[0])
				if want := min(i, n-2); d.focus != want {
					t.Fatalf("%d wide, %s: choice %d is lit, not %d", width, keys[0], d.focus, want)
				}
			}
			for i := n - 3; i >= -2; i-- {
				m.modalKey(keys[1])
				if want := max(i, 0); d.focus != want {
					t.Fatalf("%d wide, %s: choice %d is lit, not %d", width, keys[1], d.focus, want)
				}
			}
		}
		for i := 1; i <= n; i++ {
			m.modalKey("tab")
			if d.focus != i%n {
				t.Fatalf("%d wide, tab: choice %d is lit, not %d", width, d.focus, i%n)
			}
		}
		if m.modalKey("shift+tab"); d.focus != n-1 {
			t.Errorf("%d wide, shift+tab lit %d, not the way out", width, d.focus)
		}
	}
}

// fixCalled is the fix with that label.
func fixCalled(t *testing.T, m *Model, key, label string) health.Fix {
	t.Helper()
	fixes := m.detailFor(key).fixes
	i := slices.IndexFunc(fixes, func(f health.Fix) bool { return f.Label == label })
	if i < 0 {
		t.Fatalf("%s has no %q: %+v", key, label, fixes)
	}
	return fixes[i]
}

func TestDangerNeverStartsFocused(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 40
	m.switchTab(tabCPU)
	m.openItem(tabCPU, "pid:4242")
	m.render()
	if b := litButton(m); b.tone != design.Usual || m.modal.link != "" {
		t.Fatalf("opened with %q focused", b.label)
	}
	// Choose Stop on purpose: the question still starts on Cancel, and
	// digits can't skip past it.
	m.modal.focus, m.modal.arrived = slices.IndexFunc(openButtons(m), func(b button) bool { return b.label == "Stop" }), true
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.render()
	if !asks(m) {
		t.Fatalf("stage %d, choice %d", m.modal.stage, m.modal.pick)
	}
	press(m, "1")
	if !asks(m) {
		t.Fatal("a digit went ahead with the action")
	}
	// Enter cancels.
	m.handleKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.modal.stage != stageView || len(m.jobs) != 0 {
		t.Fatalf("after cancel: stage %d, %d jobs", m.modal.stage, len(m.jobs))
	}
}

func TestTunnelLinksAppsAndWarns(t *testing.T) {
	m := testModel(t)
	// The tunnel and the sites live with the network, not with Docker.
	net := strings.Join(m.items(tabNetwork), " ")
	for _, want := range []string{"tunnel:cloudflared-tunnel-with-a-long-name", "route:site.example.com", "site:https://status.elsewhere-with-a-long-name.example.org/health"} {
		if !strings.Contains(net, want) {
			t.Errorf("network items lack %s: %s", want, net)
		}
	}
	if resultTab("tunnel:x") != tabNetwork {
		t.Error("a tunnel warning should lead to the Network tab")
	}
	ids := strings.Join(m.items(tabServices), " ")
	if strings.Contains(ids, "tunnel:") || strings.Contains(ids, "route:") {
		t.Errorf("tunnel still listed under Docker: %s", ids)
	}
	// The running app isn't listed as not started.
	if strings.Contains(ids, "app:/home/debian/apps/site ") || strings.HasSuffix(ids, "app:/home/debian/apps/site") {
		t.Errorf("running app listed as idle: %s", ids)
	}

	routes := m.routesTo("site", "")
	if len(routes) != 2 {
		t.Fatalf("site routes %+v", routes)
	}
	m.width, m.height = 45, 200
	m.switchTab(tabServices)
	if page := ansi.Strip(m.render()); !strings.Contains(page, "Not started") {
		t.Errorf("page lacks idle apps:\n%s", page)
	}
	if body := bodyText(m.detailFor("proj:site")); !strings.Contains(body, "site.example.com") {
		t.Errorf("the app doesn't say where it's public:\n%s", body)
	}

	d := m.detailFor("route:site.example.com")
	if !strings.Contains(d.headline.text, "down") {
		t.Errorf("route headline %q", d.headline.text)
	}
	if !slices.Contains(d.opens(), "proj:site") {
		t.Errorf("no way from the route to its app: %v", d.opens())
	}
	// The checklist warns about the site that's down.
	var found bool
	for _, r := range m.results {
		if strings.HasPrefix(r.ID, "tunnel:") {
			found = r.Status == health.Warn && strings.Contains(r.Summary, "site.example.com")
		}
	}
	if !found {
		t.Error("no tunnel warning in the checklist")
	}
	// A stopped tunnel is a problem.
	m.facts.Tunnels[0].Running = false
	m.evaluate()
	for _, r := range m.results {
		if strings.HasPrefix(r.ID, "tunnel:") && r.Status != health.Crit {
			t.Errorf("stopped tunnel is %v", r.Status)
		}
	}
}

func TestIdleAppStarts(t *testing.T) {
	m := testModel(t)
	const app = "app:/home/debian/apps/a-sleeping-app-with-a-long-name"
	start := fixCalled(t, m, app, "Start")
	if "app:"+start.Args["dir"] != app || start.Op != "compose.up" || !start.Wanted {
		t.Fatalf("starting it is %+v", start)
	}
	fixCalled(t, m, app, "Open folder")
}

func TestMotdFitsAndNamesIssues(t *testing.T) {
	m := testModel(t)
	env := m.env
	now := time.Now()
	st := daemon.Status{Checked: now.Add(-20 * time.Second), Every: 30, Issues: []daemon.Issue{
		{Status: health.Crit, Title: "Disk /", Summary: "96% · 1.2G free"},
		{Status: health.Warn, Title: "Restart", Summary: "needed · new kernel"},
		{Status: health.Warn, Title: "Tunnel", Summary: "site.example.com is down"},
		{Status: health.Warn, Title: "Updates", Summary: "2 waiting"},
	}}
	for _, w := range []int{30, 45, 80, 200} {
		text := ansi.Strip(motdText(m.th, env, m.snap, st, true, true, now, w))
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		for _, l := range lines {
			if tea.Width(l) > w {
				t.Errorf("at %d: %q is too wide", w, l)
			}
		}
		if !(strings.Contains(lines[0], "attention") || strings.Contains(lines[0], "4 issues")) || !strings.Contains(text, "Disk /") || !strings.Contains(text, "and 1 more") {
			t.Errorf("at %d:\n%s", w, text)
		}
	}
	// Without the service, it says so instead of claiming all is well.
	text := ansi.Strip(motdText(m.th, env, m.snap, daemon.Status{}, false, false, now, 80))
	if !strings.Contains(text, "Background checks are off") {
		t.Errorf("no service:\n%s", text)
	}
	// A stale status is called out.
	st.Checked = now.Add(-2 * time.Hour)
	if text := ansi.Strip(motdText(m.th, env, m.snap, st, true, true, now, 80)); !strings.Contains(text, "may have stopped") {
		t.Errorf("stale:\n%s", text)
	}
}

func TestSettingsSaveToTheFile(t *testing.T) {
	m := testModel(t)
	m.env.Paths.Config = t.TempDir()
	path := m.env.Paths.ConfigFile()
	m.switchTab(tabSettings)

	// A choice saves straight away and applies.
	m.openItem(tabSettings, "set:notify.level")
	for _, f := range m.detailFor(m.modal.key).fixes {
		if f.Label == "crit" {
			m.chooseFix(f)
		}
	}
	if m.env.Config.Notify.Level != "crit" {
		t.Fatalf("not applied: %s", m.env.Config.Notify.Level)
	}

	// A typed value is checked first.
	m.openItem(tabSettings, "set:notify.ntfy_url")
	m.chooseFix(m.detailFor(m.modal.key).fixes[0])
	if m.modal.stage != stageInput {
		t.Fatal("no input")
	}
	m.modal.input.SetValue("ntfy.sh/topic")
	m.submitInput()
	if m.modal == nil || m.modal.err == "" {
		t.Fatal("a bad URL was accepted")
	}
	m.modal.input.SetValue("https://ntfy.sh/a-long-secret-topic")
	m.submitInput()
	if m.env.Config.Notify.NtfyURL != "https://ntfy.sh/a-long-secret-topic" {
		t.Fatalf("not saved: %+v", m.env.Config.Notify)
	}
	// Numbers keep their type, and out-of-range ones are refused.
	m.openItem(tabSettings, "set:check_seconds")
	m.chooseFix(m.detailFor(m.modal.key).fixes[0])
	m.modal.input.SetValue("2")
	m.submitInput()
	if m.modal == nil || m.modal.err == "" {
		t.Fatal("2 seconds was accepted")
	}
	m.modal.input.SetValue("60")
	m.submitInput()
	if m.env.Config.CheckSeconds != 60 {
		t.Fatalf("check_seconds %d", m.env.Config.CheckSeconds)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{`level = "crit"`, "check_seconds = 60\n", `ntfy_url = "https://ntfy.sh/a-long-secret-topic"`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("file lacks %q:\n%s", want, data)
		}
	}
	// Clearing removes it from the file.
	m.openItem(tabSettings, "set:notify.ntfy_url")
	fixes := m.detailFor(m.modal.key).fixes
	if fixes[len(fixes)-1].Special != "config:unset" {
		t.Fatalf("no clear: %+v", fixes)
	}
	m.chooseFix(fixes[len(fixes)-1])
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "ntfy_url") {
		t.Errorf("not cleared:\n%s", data)
	}
}

func TestSecretsAreMasked(t *testing.T) {
	m := testModel(t)
	m.env.Config.Notify.TelegramToken = "123456:ABCDEFGHIJKLMNOP"
	m.width, m.height = 60, 200
	m.switchTab(tabSettings)
	atSetting(t, m, "set:notify.telegram_token")
	page := ansi.Strip(m.render())
	if strings.Contains(page, "ABCDEFGH") || !strings.Contains(page, "••••MNOP") {
		t.Errorf("token shown:\n%s", page)
	}
	m.openItem(tabSettings, "set:notify.telegram_token")
	f := m.detailFor(m.modal.key).fixes[0]
	if f.Input == nil || !f.Input.Secret || f.Input.Value != "" {
		t.Errorf("input %+v", f.Input)
	}
}

func TestDiskExplorer(t *testing.T) {
	m := testModel(t)
	m.du = map[string]duEntry{"/var": {at: time.Now(), u: priv.DirUsage{Path: "/var", Size: 12 << 30, Files: 8192, Children: []priv.DirSize{
		{Path: "/var/lib", Size: 11 << 30}, {Path: "/var/log", Size: 75 << 20}, {Path: "/var/mail", Size: 4096},
	}}}}
	d := m.detailFor("du:/var")
	var labels []string
	for _, f := range d.fixes {
		labels = append(labels, f.Special)
	}
	got := strings.Join(append(labels, d.opens()...), " ")
	if !strings.Contains(got, "du:/var/lib") || !strings.Contains(got, "du:/var/log") || strings.Contains(got, "mail") || !strings.Contains(got, "explore:/") {
		t.Errorf("explorer opens: %s", got)
	}
	if body := bodyText(d); !strings.Contains(body, "1 smaller") || !strings.Contains(body, "lib/ 11G · 92%") {
		t.Errorf("folders and their shares:\n%s", body)
	}
	// Docker's folder points at Docker's clean-up instead of deleting.
	m.du["/var/lib/docker"] = duEntry{at: time.Now(), u: priv.DirUsage{Path: "/var/lib/docker", Size: 5 << 30}}
	if d := m.detailFor("du:/var/lib/docker"); d.fixes[0].Special != "open:prune" {
		t.Errorf("docker folder fixes %+v", d.fixes)
	}
	// Without admin access it says so rather than hanging.
	m.du = nil
	m.runFix(health.Fix{Special: "explore:/home"})
	if m.modal == nil || !strings.Contains(bodyText(m.detailFor(m.modal.key)), "admin access") {
		t.Error("locked explorer")
	}
}

func TestCleanUpOffersOnlySafeThings(t *testing.T) {
	m := testModel(t)
	m.clean = cleanState{at: time.Now(), c: priv.Cleanable{Journal: 2 << 30, AptCache: 300 << 20, Autoremove: []string{"linux-image-6.1.0-old", "libfoo1"}, AutoremoveSize: 400 << 20}}
	d := m.detailFor("clean")
	byLabel := map[string]health.Fix{}
	for _, f := range d.fixes {
		byLabel[f.Label] = f
	}
	if f := byLabel["Trim logs"]; f.Op != "journal.vacuum" || !f.Danger {
		t.Errorf("journal %+v", f)
	}
	if f := byLabel["Clear cache"]; f.Op != "apt.clean" {
		t.Errorf("apt clean %+v", f)
	}
	if f := byLabel["Remove unused"]; f.Op != "apt.autoremove" || !f.Danger || f.Args["expect"] != "linux-image-6.1.0-old libfoo1" || !strings.Contains(f.Confirm, "libfoo1") {
		t.Errorf("autoremove %+v", f)
	}
	// Small amounts aren't worth offering.
	m.clean.c = priv.Cleanable{Journal: 50 << 20, AptCache: 1 << 20}
	for _, f := range m.detailFor("clean").fixes {
		if f.Op != "" {
			t.Errorf("offered %s for almost nothing", f.Label)
		}
	}
}

// What's recorded is charted in details: a day of it, an hour or a week
// with the button that says so, and on the pages.
func TestHistoryCharts(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 45, 60
	m.openItem(tabStorage, "result:disk:/")
	if body := bodyText(m.detailFor(m.modal.key)); !strings.Contains(body, "avg") || !strings.Contains(body, "high 8") {
		t.Errorf("the disk's chart:\n%s", body)
	}
	for _, id := range []string{"history:net", "history:io", "result:memory", "result:load"} {
		m.modal = &modal{key: id}
		d := m.detailFor(id)
		if len(d.body.charts) == 0 || len(d.body.charts[0].Values) == 0 {
			t.Errorf("%s has no chart", id)
			continue
		}
		i := slices.IndexFunc(d.fixes, func(f health.Fix) bool { return f.Special == "span" })
		if i < 0 {
			t.Errorf("%s: no other stretch to see: %+v", id, d.fixes)
			continue
		}
		seen := map[time.Duration]bool{}
		for range 3 {
			m.chooseFix(m.detailFor(id).fixes[i])
			seen[m.modal.span.d] = true
		}
		if len(seen) != 3 {
			t.Errorf("%s: the stretches are %v", id, seen)
		}
	}
	hasAll(t, bodyText(m.detailFor("history:io")), "Busy", "12% of the time", "Read", "Written", "avg")
	m.modal = nil
	for tab, want := range map[tabID][]string{
		tabCPU: {"CPU", "Cores"}, tabMemory: {"Memory", "Breakdown"}, tabNetwork: {"In", "Out"}, tabStorage: {"Used on /", "Activity"},
	} {
		m.switchTab(tab)
		var names []string
		for _, c := range m.pageCharts() {
			names = append(names, c.Name)
		}
		for _, w := range want {
			if !slices.Contains(names, w) && !(w == "Cores" && len(m.snap.PerCore) == 0) && !(w == "Breakdown" && m.snap.MemParts.Total == 0) {
				t.Errorf("%s has %v, not %s", tabs[tab].name, names, w)
			}
		}
	}
}

func TestContainerNetworkSpeed(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 200, 60
	at := time.Now()
	m.dock.trackNet([]priv.Stats{{Name: "web", NetRx: 1000, NetTx: 500, HaveNet: true}}, at)
	if m.dock.net["web"].ready {
		t.Fatal("one reading can't give a speed")
	}
	m.dock.trackNet([]priv.Stats{{Name: "web", NetRx: 1000 + 5*2048, NetTx: 500 + 5*100, HaveNet: true}}, at.Add(5*time.Second))
	if n := m.dock.net["web"]; !n.ready || n.rxRate != 2048 || n.txRate != 100 {
		t.Fatalf("speed %+v", n)
	}
	st := m.dock.stats["web"]
	st.HaveNet, st.NetRx, st.NetTx = true, 1<<20, 2<<20
	m.dock.stats["web"] = st
	body := bodyText(m.detailFor("ctr:web"))
	if !strings.Contains(body, "↓ 2.0K/s  ↑ 100B/s") || !strings.Contains(body, "↓ 1.0M  ↑ 2.0M") {
		t.Errorf("detail:\n%s", body)
	}
	// A restarted container starts counting again from zero.
	m.dock.trackNet([]priv.Stats{{Name: "web", NetRx: 10, NetTx: 10, HaveNet: true}}, at.Add(10*time.Second))
	if m.dock.net["web"].ready {
		t.Error("counts went down, but a speed was shown")
	}
}

func TestBackups(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 45, 70
	created := m.now.Add(-26 * time.Hour)
	dir := m.backupDir()
	plainFile, lockedFile := dir+"/site-20261109-112005.tar.gz", dir+"/site-20261108-112005.tar.gz.age"
	_, public, _ := backup.NewKey()
	m.bk = backupsState{at: time.Now(), b: priv.Backups{Dir: dir, Free: 20 << 30, List: []priv.BackupInfo{
		{Manifest: backup.Manifest{Project: "site", Created: created, Folder: "/home/debian/apps/site", Volumes: []string{"site_db"}, Stopped: true}, Path: plainFile, Size: 12 << 20},
		{Manifest: backup.Manifest{Project: "site", Created: created.Add(-24 * time.Hour), Folder: "/home/debian/apps/site", Recipient: public}, Path: lockedFile, Size: 11 << 20},
	}, Aside: []priv.SetAside{{Project: "site", At: m.now.Add(-time.Hour), Paths: []string{"/home/debian/apps/site.before-restore-20261110-122005"}, Size: 3 << 20}}}}
	for i := range m.facts.Containers {
		if m.facts.Containers[i].Project == "site" {
			m.facts.Containers[i].WorkingDir = "/home/debian/apps/site"
			m.facts.Containers[i].Mounts = []priv.Mount{{Type: "volume", Name: "site_db"}, {Type: "bind", Source: "/srv/uploads"}}
		}
	}

	d := m.detailFor("backup:site")
	body := strings.Join(strings.Fields(bodyText(d)), " ")
	for _, want := range []string{"site_db", "/srv/uploads", "Encryption", "Set aside by a restore", "keeps the last 5"} {
		if !strings.Contains(body, want) {
			t.Errorf("backup detail: missing %q:\n%s", want, body)
		}
	}
	var labels []string
	for _, f := range d.fixes {
		labels = append(labels, f.Label)
	}
	if got := strings.Join(labels, ","); !strings.HasPrefix(got, "Live backup,Back up,") {
		t.Fatalf("fixes %v", labels)
	}
	if stops := fixCalled(t, m, "backup:site", "Back up"); !stops.Danger || stops.Args["stop"] != "1" || fixCalled(t, m, "backup:site", "Live backup").Args["stop"] != "" {
		t.Error("stopping the app has to be confirmed")
	}
	for _, f := range d.fixes {
		if f.Op == "backup.discard" && !f.Danger {
			t.Error("deleting the set-aside data has to be confirmed")
		}
	}

	// An encrypted backup without its key here asks for it, then confirms.
	m.modal = &modal{key: "bfile:" + lockedFile}
	d = m.detailFor(m.modal.key)
	restore := fixCalled(t, m, m.modal.key, "Restore")
	if restore.Op != "backup.restore" || restore.Input == nil || !restore.Input.Secret || !restore.Danger {
		t.Fatalf("restore %+v", restore)
	}
	m.chooseFix(restore)
	secret, _, _ := backup.NewKey()
	m.modal.input.SetValue(secret[:20] + " " + secret[20:])
	m.submitInput()
	if m.modal.stage != stageConfirm || m.modal.pick != m.firstPick() || m.modal.fix.Args["identity"] == "" {
		t.Fatalf("after the key: stage %v choice %d", m.modal.stage, m.modal.pick)
	}
	if audit.RedactArgs(m.modal.fix.Args)["identity"] != "(hidden)" {
		t.Error("the secret key would be logged")
	}

	// With the key file here, no typing.
	m.env.Config.Backup.EncryptTo = public
	if cmd := m.runFix(health.Fix{Special: "backupkey:new"}); cmd == nil {
		t.Fatal("no key made")
	}
	if m.modal == nil || m.modal.key != "backupkey" {
		t.Fatal("the new key isn't shown")
	}
	keyBody := bodyText(m.detailFor("backupkey"))
	if ids, err := backup.ParseIdentities(keyBody); err != nil || len(ids) != 1 {
		t.Errorf("key not shown:\n%s", keyBody)
	}
	newPublic := m.env.Config.Backup.EncryptTo
	if newPublic == public || !strings.HasPrefix(newPublic, "age1") {
		t.Fatalf("encrypt_to is %q", newPublic)
	}
	m.bk.b.List[1].Recipient = newPublic
	if f := fixCalled(t, m, "bfile:"+lockedFile, "Restore"); f.Input != nil || f.Args["keyfile"] != m.env.Paths.BackupKey() {
		t.Errorf("restore with key file %+v", f)
	}
	if info, err := os.Stat(m.env.Paths.BackupKey()); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("key file %v %v", info, err)
	}
	if m.encryptionWord() != "on · key on this server" {
		t.Errorf("encryption %q", m.encryptionWord())
	}
	if testing.Verbose() {
		m.modal = &modal{key: "backup:site"}
		t.Log("\n" + ansi.Strip(m.render()))
		m.modal = &modal{key: "set:encryption"}
		t.Log("\n" + ansi.Strip(m.render()))
	}
}

func TestCronSaysWhetherItRuns(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 71, 60
	m.switchTab(tabServices)
	hasAll(t, shown(m), "Scheduled jobs", "cron isn't running", "e2scrub_all", "doesn't run")
	page := rowsText(m.tables(tabServices))
	for _, want := range []string{"e2scrub_all_cron", "a-backup-script-with-a-long-name.sh", "cron.daily", "isn't running"} {
		if !strings.Contains(page, want) {
			t.Errorf("stopped cron: missing %q:\n%s", want, page)
		}
	}
	for i := range m.svc.units {
		if m.svc.units[i].Name == "cron.service" {
			m.svc.units[i].Active, m.svc.units[i].Sub = "active", "running"
		}
	}
	page = rowsText(m.tables(tabServices))
	for _, want := range []string{"e2scrub_all_cron   in ", "a-backup-script-with-a-long-name.sh   in "} {
		if !strings.Contains(page, want) {
			t.Errorf("running cron: missing %q:\n%s", want, page)
		}
	}
	m.openItem(tabServices, "cron:job:0")
	body := bodyText(m.detailFor(m.modal.key))
	for _, want := range []string{"every Sunday at 03:30", "Sun 15 Nov 03:30", "/etc/cron.d/e2scrub_all:1", "root"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail: missing %q:\n%s", want, body)
		}
	}
	m.cron.tab.Installed = false
	if body := bodyText(m.detailFor("cron:every:daily")); !strings.Contains(body, "isn't installed") || !strings.Contains(body, "man-db") {
		t.Errorf("no cron:\n%s", body)
	}
}

func TestNewImagesAreNewsNotProblems(t *testing.T) {
	m := testModel(t)
	var r health.Result
	for _, x := range m.results {
		if x.ID == "images" {
			r = x
		}
	}
	if r.Status != health.Info || !strings.Contains(strings.Join(r.Detail, " "), "nginx:1.27") {
		t.Fatalf("result %+v", r)
	}
	m.width, m.height = 60, 120
	m.switchTab(tabServices)
	for i := range m.facts.Containers {
		if c := &m.facts.Containers[i]; c.Project == "site" && c.State == "running" {
			c.Health = "healthy"
		}
	}
	if row, _ := rowOf(m, tabServices, "proj:site"); row.Tag.Text != "update" {
		t.Errorf("no mark on the project: %+v", row)
	}
	if body := bodyText(m.detailFor("proj:site")); !strings.Contains(body, "A new image is out for web") || strings.Contains(body, "1 A new") {
		t.Errorf("project detail: %s", body)
	}
}

func TestRestartAtATypedTimeConfirmsIt(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 120, 40 // on a phone nothing is lit
	m.openItem(tabSettings, "restart")
	var later health.Fix
	for _, f := range m.detailFor(m.modal.key).fixes {
		if f.Input != nil {
			later = f
		}
	}
	m.chooseFix(later)
	m.modal.input.SetValue("25:00")
	m.submitInput()
	if m.modal.stage != stageInput || m.modal.err == "" {
		t.Fatal("25:00 was accepted")
	}
	m.modal.input.SetValue("03:30")
	m.submitInput()
	if m.modal.stage != stageConfirm || !strings.Contains(m.modal.fix.Confirm, "03:30") || m.modal.fix.Args["at"] != "03:30" || m.modal.pick != 0 {
		t.Fatalf("stage %v confirm %q choice %d", m.modal.stage, m.modal.fix.Confirm, m.modal.pick)
	}
}

// Docker's clean-up says what each button frees, and the one that frees
// the images no container uses asks first.
func TestPruneOffersUnusedImages(t *testing.T) {
	m := testModel(t)
	if d := m.detailFor("prune"); len(d.fixes) != 2 {
		t.Fatalf("with no unused images there's nothing more to offer: %+v", d.fixes)
	}
	newTabs(m)
	d := m.detailFor("prune")
	if len(d.fixes) != 3 {
		t.Fatalf("fixes %+v", d.fixes)
	}
	safe, unused, deep := d.fixes[0], d.fixes[1], d.fixes[2]
	if safe.Danger || safe.Args["mode"] != "safe" {
		t.Errorf("clean up %+v", safe)
	}
	if !unused.Danger || unused.Args["mode"] != "unused" || !strings.Contains(unused.Confirm, "an-app-with-a-long-name:1.0.0-beta.7") {
		t.Errorf("unused %+v", unused)
	}
	if !deep.Danger || deep.Args["mode"] != "all" {
		t.Errorf("deep %+v", deep)
	}
	// The leftover layer and the build cache are what the safe one frees;
	// the layer has no name to list.
	body := strings.Join(strings.Fields(bodyText(d)), " ")
	if !strings.Contains(body, "about 2.4G") || strings.Contains(body, "sha256:bb") {
		t.Errorf("body:\n%s", body)
	}
}

func TestNewTabsOpenTheirItems(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 130, 40
	for tab, want := range map[tabID][]string{
		tabStorage: {"vol:/", "du:/var", "clean:apt", "prune:unused"},
		tabNetwork: {"tunnel:cloudflared-tunnel-with-a-long-name", "speedtest"},
		tabAgents:  {"agent:claude", "agent:codex", "agent:antigravity"},
	} {
		m.switchTab(tab)
		m.render()
		ids := strings.Join(m.items(tab), " ")
		for _, id := range want {
			if !strings.Contains(" "+ids+" ", " "+id+" ") {
				t.Errorf("tab %s lacks %s: %s", tabs[tab].name, id, ids)
				continue
			}
			m.modal = nil
			m.openItem(tab, id)
			if m.modal == nil || m.detailFor(m.modal.key).title == "Gone" {
				t.Errorf("%s on %s opens nothing", id, tabs[tab].name)
			}
		}
	}
	// A limit that's nearly used up is the color of a problem.
	if limitLevel(93) != design.Bad || limitLevel(72) != design.Warn || limitLevel(40) != design.Calm {
		t.Error("93% of a limit should be red")
	}
	// The Claude limits are only asked for when the setting is on.
	if a, _ := m.agent("claude"); !strings.Contains(a.LimitsNote, "can ask Anthropic") {
		t.Errorf("note %q", a.LimitsNote)
	}
	m.env.Config.Agents.ClaudeLimits = true
	m.agents.limits = map[string]liveLimits{
		"claude":      {at: time.Now(), plan: "max", source: "Anthropic", limits: []agents.Window{{Name: "Week", Used: 40}}},
		"antigravity": {at: time.Now(), version: "1.5.27", source: "agy usage", limits: []agents.Window{{Name: "Gemini, 5h", Used: 12}}},
	}
	if a, _ := m.agent("claude"); len(a.Limits) != 1 || a.Plan != "max" || a.LimitsSource != "Anthropic" || a.LimitsNote != "" {
		t.Errorf("agent %+v", a)
	}
	if a, _ := m.agent("antigravity"); len(a.Limits) != 1 || a.LimitsSource != "agy usage" || a.Version != "1.5.27" {
		t.Errorf("antigravity %+v", a)
	}
}

func TestServicesOnAgentsTab(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.width, m.height = 130, 50
	m.switchTab(tabAgents)
	// With no keys, the tab offers to add each service.
	ids := strings.Join(m.items(tabAgents), " ")
	if !strings.Contains(ids, "set:agents.openrouter_key") {
		t.Fatalf("items %s", ids)
	}
	m.openItem(tabAgents, "set:agents.openrouter_key")
	if f := m.detailFor(m.modal.key).fixes; len(f) == 0 || f[0].Input == nil || !f[0].Input.Secret {
		t.Fatalf("adding a key should ask for it, hidden: %+v", f)
	}
	m.modal = nil
	services(m)
	ids = strings.Join(m.items(tabAgents), " ")
	if !strings.Contains(ids, "set:agents.openrouter_key") || !strings.Contains(ids, "service:openrouter ") || !strings.Contains(ids, "service:openrouter#2") {
		t.Fatalf("items with keys: %s", ids)
	}
	page := ansi.Strip(m.render()) + rowsText(m.tables(tabAgents))
	for _, want := range []string{"$4.25 left of $50.00", "nothing left: requests are refused"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// The key itself is never drawn.
	if strings.Contains(page, "sk-or-v1-test") || strings.Contains(page, "sk-or-v1-spent") {
		t.Error("a key is on the page")
	}
	d := m.detailFor("service:openrouter")
	if body := bodyText(d); !strings.Contains(body, "$25.75") || !strings.Contains(body, "12 of 1000 requests") || strings.Contains(body, "sk-or-v1-test") {
		t.Errorf("detail:\n%s", body)
	}
}

func TestSeveralOpenRouterKeys(t *testing.T) {
	m := testModel(t)
	newTabs(m)
	m.env.Paths.Config = t.TempDir()
	m.width, m.height = 130, 50
	m.switchTab(tabAgents)
	fix := func(key, label string) health.Fix {
		t.Helper()
		for _, f := range m.detailFor(key).fixes {
			if strings.HasPrefix(f.Label, label) {
				return f
			}
		}
		t.Fatalf("%s has no %q", key, label)
		return health.Fix{}
	}
	add := func(label, key string) {
		t.Helper()
		m.openItem(tabAgents, "set:agents.openrouter_key")
		f := fix(m.modal.key, label)
		if f.Input == nil || !f.Input.Secret {
			t.Fatalf("a key should be asked for, hidden: %+v", f)
		}
		m.chooseFix(f)
		m.modal.input.SetValue(key)
		m.submitInput()
	}
	add("Add key", "sk-or-v1-first1111")
	add("Add key", "sk-or-v1-second2222")
	add("Add key", "sk-or-v1-first1111") // again: not kept twice
	if got := m.env.Config.Agents.OpenRouterKey; !slices.Equal(got, config.Keys{{Secret: "sk-or-v1-first1111"}, {Secret: "sk-or-v1-second2222"}}) {
		t.Fatalf("keys %q", got)
	}

	// Each key has its own card; one that failed is told apart by its end.
	m.agents.loading, m.agents.servicesAt = false, time.Now()
	m.agents.services = []agents.Service{
		{ID: "openrouter", Name: "OpenRouter", N: 0, Tail: "1111", Label: "sk-or-v1-fir...111", HaveSpend: true, Month: 12.4},
		{ID: "openrouter", Name: "OpenRouter", N: 1, Tail: "2222", Err: "the key was refused"},
	}

	// A key can be given a name, which the file keeps with it.
	m.openItem(tabAgents, "service:openrouter")
	m.chooseFix(fix(m.modal.key, "Rename"))
	m.modal.input.SetValue("work")
	m.submitInput()
	if got := m.env.Config.Agents.OpenRouterKey; len(got) != 2 || got[0].Name != "work" || got[0].Secret != "sk-or-v1-first1111" {
		t.Fatalf("named: %+v", got)
	}
	m.agents.loading = false
	m.agents.services[0].KeyName = "work"

	// The refused key is on the checklist, and stops being once it's gone.
	m.evaluate()
	if i := slices.IndexFunc(m.results, func(r health.Result) bool { return r.ID == "spend:openrouter:2222" }); i < 0 || m.results[i].Status != health.Warn || m.results[i].Title != "OpenRouter key ••••2222" {
		t.Fatalf("the refused key isn't on the checklist: %+v", m.results)
	}
	ids := strings.Join(m.items(tabAgents), " ")
	for _, want := range []string{"service:openrouter ", "service:openrouter#2", "set:agents.openrouter_key"} {
		if !strings.Contains(ids+" ", want) {
			t.Errorf("items lack %q: %s", want, ids)
		}
	}
	page := rowsText(m.tables(tabAgents))
	for _, want := range []string{"work", "••••2222", "$12.40", "Add OpenRouter key"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// What's drawn has at most OpenRouter's own name for it, "sk-or-v1-fir...111".
	if drawn := ansi.Strip(m.render()); strings.Contains(page, "sk-or-v1") || strings.Contains(drawn, "first1111") || strings.Contains(drawn, "second2222") {
		t.Error("a key is on the page")
	}

	// Removing asks first, and takes only that key.
	m.openItem(tabAgents, "service:openrouter#2")
	remove := fix(m.modal.key, "Remove")
	m.chooseFix(remove)
	if m.modal == nil || m.modal.stage != stageConfirm {
		t.Fatal("removing a key should ask first")
	}
	m.runFix(remove)
	if got := m.env.Config.Agents.OpenRouterKey; !slices.Equal(got, config.Keys{{Name: "work", Secret: "sk-or-v1-first1111"}}) {
		t.Fatalf("keys after removing one: %q", got)
	}
	m.switchTab(tabSettings)
	m.openItem(tabSettings, "set:agents.openrouter_key")
	m.runFix(fix(m.modal.key, "Remove work"))
	m.evaluate()
	if slices.ContainsFunc(m.results, func(r health.Result) bool { return strings.HasPrefix(r.ID, "spend") }) {
		t.Error("with no keys left, the checklist still talks about spending")
	}
	if got := m.env.Config.Agents.OpenRouterKey; len(got) != 0 {
		t.Fatalf("keys after removing both: %q", got)
	}
}

func TestVersionInSettings(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 60, 200
	m.switchTab(tabSettings)
	if page := ansi.Strip(m.render()); !strings.Contains(page, "dev build") {
		t.Fatalf("a dev build should say so:\n%s", page)
	}
	// An installed release says where it stands, and offers the update
	// only once a newer one is known.
	m.env.Dev, m.env.Version = false, "v1.0.0"
	m.openItem(tabSettings, "set:version")
	d := m.detailFor(m.modal.key)
	if body := bodyText(d); !strings.Contains(body, "v1.0.0") || !strings.Contains(body, "never") {
		t.Errorf("before a check:\n%s", body)
	}
	if len(d.fixes) != 1 || d.fixes[0].Special != "update:check" {
		t.Fatalf("fixes %+v", d.fixes)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tag_name":"v1.1.0"}`))
	}))
	defer srv.Close()
	old := update.APIBase
	update.APIBase = srv.URL
	defer func() { update.APIBase = old }()
	// The answer comes after the note that says it's being asked.
	answer := func(cmd tea.Cmd) tea.Msg { return cmd().(tea.BatchMsg)[1]() }
	cmd := m.chooseFix(d.fixes[0])
	if m.modal == nil || !strings.Contains(m.flash.text, "Asking") {
		t.Fatal("the details should stay open for the answer")
	}
	m.Update(answer(cmd))
	if m.modal == nil || m.modal.stage != stageView || m.updateVersion != "v1.1.0" {
		t.Fatalf("after the check: %+v, update %q", m.modal, m.updateVersion)
	}
	d = m.detailFor(m.modal.key)
	if len(d.fixes) != 2 || d.fixes[1].Special != "update" || !d.fixes[1].Wanted || !strings.Contains(d.headline.text, "v1.1.0 is out") {
		t.Errorf("a newer version should suggest the update: %q %+v", d.headline.text, d.fixes)
	}
	if page := ansi.Strip(m.render()); !strings.Contains(page, "v1.1.0 is out") {
		t.Errorf("the list should say a newer one is out:\n%s", page)
	}
	// A check that fails says so in the popup.
	srv.Close()
	m.Update(answer(m.chooseFix(d.fixes[0])))
	if m.modal == nil || !strings.Contains(m.modal.err, "Couldn't check") {
		t.Errorf("a failed check: %+v", m.modal)
	}
}

// writePasskey is one that was added in a browser.
func writePasskey(t *testing.T, m *Model) {
	t.Helper()
	keys, _ := json.Marshal(mcp.Passkeys{Origin: "https://mcp.example.com", User: []byte("u"), Seal: make([]byte, 32), Keys: []mcp.Passkey{{Name: "1Password", Added: m.now.Add(-time.Hour)}}})
	if err := os.WriteFile(filepath.Join(m.env.Paths.State, "passkeys.json"), keys, 0o600); err != nil {
		t.Fatal(err)
	}
}

// Passkeys are added through a link that opens where opsie is on the web, which
// it finds by itself, and nothing can be made to need one that isn't there.
func TestPasskeysInSettings(t *testing.T) {
	was := mcpServiceInstalled
	mcpServiceInstalled = func() bool { return true }
	defer func() { mcpServiceInstalled = was }()
	m := testModel(t)
	m.env.Paths.Config, m.env.Paths.State = t.TempDir(), t.TempDir()
	m.env.Config.MCP.Listen = mcpDefaultUnix
	m.facts.Tunnels = nil
	m.tab = tabSettings
	fix := func(d detail, label string) health.Fix {
		t.Helper()
		for _, f := range d.fixes {
			if f.Label == label {
				return f
			}
		}
		t.Fatalf("%s has no %q: %+v", d.title, label, d.fixes)
		return health.Fix{}
	}

	if d := m.detailFor("set:mcp-passkeys"); len(d.fixes) != 0 || !strings.Contains(bodyText(d), "Set Web address first") {
		t.Errorf("without an address: %q %+v", bodyText(d), d.fixes)
	}
	m.facts.Tunnels = []priv.Tunnel{{Kind: "container", Name: "cloudflared", Running: true, Routes: []priv.Route{{Host: "blog.example.com", Service: "http://blog:80"}, {Host: "mcp.example.com", Service: mcpDefaultUnix}}}}
	if got := m.mcpAddress(); got != "https://mcp.example.com" {
		t.Fatalf("the tunnel leads to %q", got)
	}

	// Nothing could be approved with a passkey that isn't there.
	m.runFix(fix(m.detailFor("set:mcp.confirm_approvals"), "on"))
	if m.env.Config.MCP.ConfirmApprovals {
		t.Error("approvals take a passkey, and there is none")
	}

	m.modal = &modal{key: "set:mcp-passkeys"}
	m.runFix(fix(m.detailFor("set:mcp-passkeys"), "Add passkey"))
	d := m.detailFor("set:mcp-passkeys")
	if !strings.HasPrefix(m.passkeyLink.url, "https://mcp.example.com/passkey/") || !strings.Contains(strings.Join(strings.Fields(bodyText(d)), ""), m.passkeyLink.url) {
		t.Fatalf("no link: %q", bodyText(d))
	}
	fix(d, "Copy link")
	m.now = m.passkeyLink.until.Add(time.Second)
	fix(m.detailFor("set:mcp-passkeys"), "Add passkey")
	m.now = time.Now()

	// Once it's used, the passkey is there instead of the link.
	writePasskey(t, m)
	d = m.detailFor("set:mcp-passkeys")
	if body := bodyText(d); !strings.Contains(body, "1Password") || strings.Contains(body, "/passkey/") || m.passkeysWord() != "1Password" {
		t.Errorf("%q", body)
	}
	if f := fix(d, "Remove 1Password"); !f.Danger || !strings.Contains(f.Confirm, "the only one") {
		t.Errorf("%+v", f)
	}
	before, _ := m.passkeys()
	m.runFix(fix(m.detailFor("set:mcp-passkeys"), "Disconnect apps"))
	if after, err := m.passkeys(); err != nil || len(after.Keys) != 1 || bytes.Equal(before.Seal, after.Seal) {
		t.Errorf("the apps aren't disconnected: %v", err)
	}
	m.runFix(fix(m.detailFor("set:mcp.confirm_approvals"), "on"))
	if !m.env.Config.MCP.ConfirmApprovals {
		t.Error("approvals can't be made to take the passkey")
	}

	// They're for one address.
	m.env.Config.MCP.PublicURL = "https://other.example.com"
	if d = m.detailFor("set:mcp-passkeys"); !strings.Contains(bodyText(d), "They only work at") {
		t.Errorf("%q", bodyText(d))
	}
	for _, f := range d.fixes {
		if f.Label == "Add passkey" {
			t.Error("a passkey can be added for another address")
		}
	}
}

func TestMCPSettingsTab(t *testing.T) {
	origInstalled := mcpServiceInstalled
	installed := false
	mcpServiceInstalled = func() bool { return installed }
	defer func() { mcpServiceInstalled = origInstalled }()

	m := testModel(t)
	m.env.Paths.Config = t.TempDir()
	m.env.Dev = false
	m.tab = tabSettings

	// While remote access is off, what's about it is hidden.
	ids := settingItems(m)
	for _, want := range []string{"set:mcp-service", "set:mcp.allow_mutate", "set:mcp.allow_destructive"} {
		if !slices.Contains(ids, want) {
			t.Errorf("Settings tab missing %q", want)
		}
	}
	for _, hidden := range []string{"set:mcp.listen", "set:mcp.public_url", "set:mcp-passkeys", "set:mcp.confirm_approvals"} {
		if slices.Contains(ids, hidden) {
			t.Errorf("Settings tab should hide %q while remote access is off", hidden)
		}
	}

	// Auto-detection picks Unix socket for Docker cloudflared, TCP otherwise.
	if got := mcpDefaultListen([]priv.Tunnel{{Kind: "container"}}); got != mcpDefaultUnix {
		t.Errorf("Docker cloudflared default=%q, want %q", got, mcpDefaultUnix)
	}
	if got := mcpDefaultListen([]priv.Tunnel{{Kind: "service"}}); got != mcpDefaultTCP {
		t.Errorf("host cloudflared default=%q, want %q", got, mcpDefaultTCP)
	}
	if got := mcpDefaultListen(nil); got != mcpDefaultTCP {
		t.Errorf("no tunnel default=%q, want %q", got, mcpDefaultTCP)
	}

	// Loopback validation rejects public addresses.
	if _, err := checkInput("loopback", "0.0.0.0:7337"); err == "" {
		t.Error("expected 0.0.0.0:7337 to be rejected")
	}
	if _, err := checkInput("loopback", "127.0.0.1:7337"); err != "" {
		t.Errorf("expected 127.0.0.1:7337 to be accepted, got %q", err)
	}

	// Remote access modal when off asks a direct question with [ Turn on ].
	d := m.detailFor("set:mcp-service")
	if len(d.fixes) != 1 || d.fixes[0].Special != "mcp:turnon" || !strings.Contains(bodyText(d), "Turn on remote MCP access?") {
		t.Fatalf("expected direct Turn on question when off, got body=%q fixes=%+v", bodyText(d), d.fixes)
	}

	// Listen address "Use the default" resets to the detected Docker cloudflared default, not 127.0.0.1:7337.
	m.facts.Tunnels = []priv.Tunnel{{Kind: "container", Name: "cloudflared"}}
	m.env.Config.MCP.Listen = "127.0.0.1:8888"
	ld := m.detailFor("set:mcp.listen")
	if len(ld.fixes) != 2 || ld.fixes[1].Args["value"] != mcpDefaultUnix {
		t.Fatalf("expected Use the default to target %q, got %+v", mcpDefaultUnix, ld.fixes)
	}
	m.env.Config.MCP.Listen = mcpDefaultUnix
	ld = m.detailFor("set:mcp.listen")
	if len(ld.fixes) != 1 {
		t.Fatalf("expected Use the default to be hidden when already on detected default, got %+v", ld.fixes)
	}
	m.facts.Tunnels = nil
	m.env.Config.MCP.Listen = mcpDefaultTCP

	// Turn on changes nothing while admin access is locked.
	m.runFix(health.Fix{Special: "mcp:turnon"})
	if _, err := os.Stat(m.env.Paths.ConfigFile()); err == nil {
		t.Fatal("turning remote access on wrote settings while admin is locked")
	}

	// The MCP restart a setting starts runs as a job, and ending it
	// doesn't close the detail view that's open.
	m.modal = &modal{key: "set:mcp-passkeys"}
	j := m.jobFor(health.Fix{Label: "Restart", Op: "unit.restart", Args: map[string]string{"unit": priv.MCPServiceUnit}}, nil)
	j.state = runDone
	m.jobs = append(m.jobs, j)
	m.Update(jobDoneMsg{j})
	if m.modal == nil || m.modal.key != "set:mcp-passkeys" {
		t.Fatalf("the MCP restart's end closed the open modal: %+v", m.modal)
	}

	// Once remote access is on, rows appear in chronological order:
	// Remote access, how it's reached, how apps connect, and what they may do.
	installed = true
	ids = settingItems(m)
	wantOrder := []string{"set:mcp-service", "set:mcp-passkeys", "set:mcp.allow_mutate", "set:mcp.allow_destructive", "set:mcp.confirm_approvals"}
	pos := -1
	for _, want := range wantOrder {
		idx := slices.Index(ids, want)
		if idx < 0 {
			t.Fatalf("Settings tab missing %q when remote access is on", want)
		}
		if idx <= pos {
			t.Fatalf("MCP settings out of order: %q at %d after %d (%v)", want, idx, pos, ids)
		}
		pos = idx
	}

	// Without a passkey no app can connect, and Remote access says so.
	if got := m.mcpServiceWord(); got != "on · passkey needed" || !strings.Contains(bodyText(m.detailFor("set:mcp-service")), "No app can connect") {
		t.Errorf("remote access without a passkey: %q", got)
	}
	writePasskey(t, m)

	// Remote access modal when on shows only [ Restart ] [ Turn off ] with no prose.
	d = m.detailFor("set:mcp-service")
	if len(d.fixes) != 2 || d.fixes[0].Op != "unit.restart" || d.fixes[1].Op != "mcp.service-remove" || bodyText(d) != "" {
		t.Fatalf("expected clean on modal with Restart / Turn off, got body=%q fixes=%+v", bodyText(d), d.fixes)
	}

	// With unix socket + Docker cloudflared missing the mount, shows "on · mount needed" and Mount in cloudflared button.
	m.env.Config.MCP.Listen = mcpDefaultUnix
	m.facts.Tunnels = []priv.Tunnel{{
		Kind:    "container",
		Name:    "cloudflared-cloudflared-1",
		Running: true,
		Project: "cloudflared",
		Service: "cloudflared",
		Mounts:  []priv.Mount{{Source: "/home/debian/apps/ntfy/run", Destination: "/run/ntfy"}},
	}}
	if got := m.mcpServiceWord(); got != "on · mount needed" {
		t.Fatalf("mcpServiceWord=%q, want %q", got, "on · mount needed")
	}
	d = m.detailFor("set:mcp-service")
	if mount := fixCalled(t, m, "set:mcp-service", "Connect tunnel"); len(d.fixes) != 3 || !mount.Wanted || mount.Op != "compose.mount" || mount.Args["dir"] != "/run/opsie-mcp" {
		t.Fatalf("expected compose.mount fix when mount is missing, got %+v", d.fixes)
	}

	// Once /run/opsie-mcp is mounted, warning and button disappear.
	m.facts.Tunnels[0].Mounts = append(m.facts.Tunnels[0].Mounts, priv.Mount{Source: "/run/opsie-mcp", Destination: "/run/opsie-mcp"})
	if got := m.mcpServiceWord(); got != "on" {
		t.Fatalf("mcpServiceWord=%q, want on after mount", got)
	}
	d = m.detailFor("set:mcp-service")
	if len(d.fixes) != 2 || d.fixes[0].Op != "unit.restart" {
		t.Fatalf("expected mount fix to disappear once mounted, got %+v", d.fixes)
	}
}
