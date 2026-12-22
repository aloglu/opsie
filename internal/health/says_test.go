package health

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
)

// What's wrong is said in a sentence that's understood on its own, and so is
// that it's over: an alert has no list around it.
func TestProblemsAreSentences(t *testing.T) {
	now := time.Now()
	f := baseFacts()
	f.At = now
	f.FailedUnits = []string{"nginx.service"}
	f.RebootRequired = true
	f.SSHD = map[string]string{"passwordauthentication": "yes", "permitrootlogin": "yes"}
	f.Firewall = priv.Firewall{}
	f.Time.Synced = false
	f.Apt.AutoOn = false
	f.Apt.ListsAt = now.Add(-9 * 24 * time.Hour)
	f.Apt.Packages = []priv.Package{{Name: "openssl", Security: true}, {Name: "bash", Security: true}}
	f.Failures.Total = 40
	f.Paused = []priv.Paused{{Project: "wiki", Err: "no such image"}}
	f.Containers = []priv.Container{
		{Name: "sick", State: "running", Health: "unhealthy"},
		{Name: "loop", State: "restarting"},
		{Name: "gone", State: "exited", Exit: 137},
		{Name: "stuck", State: "dead", LogSize: 6 << 30},
		{Name: "flaky", State: "running", Restarts: 5},
		{Name: "db", State: "running", Project: "app", Ports: []string{"*:5432 → 5432/tcp"}},
	}
	f.Tunnels = []priv.Tunnel{{Name: "cloudflared", Running: true, HaveReady: true}}
	f.Sites = []sites.Result{
		{URL: "https://a.example.com", Host: "a.example.com", Status: 502, At: now, BadSince: now.Add(-time.Hour)},
		{URL: "https://b.example.com", Host: "b.example.com", Status: 200, Took: 9 * time.Second, At: now, BadSince: now.Add(-time.Hour)},
		{URL: "https://c.example.com", Host: "c.example.com", Status: 200, At: now, CertExpires: now.Add(3*24*time.Hour + time.Hour)},
	}
	key := agents.Service{ID: "openai", Name: "OpenAI", HaveLimit: true, Limit: 50, Remaining: 4}
	snap := metrics.Snapshot{Cores: 1, Load: [3]float64{9, 9, 9}, Mem: metrics.Memory{Percent: 97}, Swap: metrics.Memory{Total: 1 << 30, Percent: 90},
		Disks: []metrics.Disk{{Mount: "/", Percent: 96}, {Mount: "/srv", Percent: 40, InodePercent: 95}},
		Stuck: []metrics.StuckDisk{{Mount: "/mnt/nas", Err: "isn't answering"}}}
	results := Evaluate(Readings{Snap: snap, HaveSnap: true, Facts: f, HaveFacts: true, Thresholds: config.Default().Thresholds,
		Sites:   config.Sites{Check: true, SlowSeconds: 5},
		Nightly: Nightly{Apps: []string{"app"}, At: "03:30", Every: 1, Running: true, Runs: []BackupRun{{Project: "app", At: now, Err: "disk full"}}}, HaveNightly: true,
		Updates:  Updates{Apps: []string{"app"}},
		Spending: Spending{Services: []agents.Service{key}, LowPercent: 10}})

	want := map[string][2]string{
		"load":                       {"The CPU has far too much to do", "The CPU has calmed down"},
		"memory":                     {"Memory is 97% full", "Memory has room again"},
		"swap":                       {"Swap is 90% full", "Swap has room again"},
		"disk:/":                     {"Disk / is 96% full", "Disk / has room again"},
		"disk:/srv":                  {"Disk /srv can't take many more files", "Disk /srv has room again"},
		"disk:/mnt/nas":              {"Disk /mnt/nas isn't answering", "Disk /mnt/nas answers again"},
		"unit:nginx.service":         {"nginx.service failed", "nginx.service is fine again"},
		"ctr:sick":                   {"sick is unhealthy", "sick is fine again"},
		"ctr:loop":                   {"loop keeps restarting", "loop is fine again"},
		"ctr:gone":                   {"gone crashed", "gone is fine again"},
		"ctr:stuck":                  {"stuck is stuck", "stuck is fine again"},
		"ctr:flaky":                  {"flaky crashes now and then", "flaky is fine again"},
		"paused:wiki":                {"wiki didn't start again", "wiki is fine again"},
		"ports:db":                   {"db is open to the internet", "db is no longer open to the internet"},
		"docker-logs":                {"Container logs take up 6.0G", "Container logs are small again"},
		"reboot":                     {"The server needs a restart", "The server no longer needs a restart"},
		"ssh:passwords":              {"SSH allows passwords", "SSH no longer allows passwords"},
		"ssh:root":                   {"Root can log in with a password", "Root can no longer log in with a password"},
		"logins":                     {"Nothing stops password guessing over SSH", "SSH logins are fine again"},
		"firewall":                   {"The server has no firewall", "The firewall is on"},
		"clock":                      {"The clock isn't in sync", "The clock is in sync again"},
		"updates":                    {"2 security updates are waiting", "The security updates are in"},
		"updates:lists":              {"Nothing has checked for updates in 9d 0h", "Updates are checked for again"},
		"updates:auto":               {"Automatic updates are off", "Automatic updates are on"},
		"tunnel:cloudflared":         {"The tunnel isn't connected", "The tunnel works again"},
		"site:https://a.example.com": {"a.example.com is down", "a.example.com is fine again"},
		"site:https://b.example.com": {"b.example.com is slow", "b.example.com is fine again"},
		"site:https://c.example.com": {"c.example.com's certificate runs out in 3 days", "c.example.com has a new certificate"},
		"spend:openai:":              {"OpenAI key has $4.00 left", "OpenAI key is fine again"},
		"backups":                    {"The backup of app failed", "Scheduled backups work again"},
		"appupdates":                 {"Scheduled updates aren't being made", "Scheduled updates work again"},
	}
	seen := map[string]bool{}
	for _, r := range results {
		if r.Status < Warn {
			continue
		}
		seen[r.ID] = true
		w, ok := want[r.ID]
		if !ok || r.Says == "" {
			t.Errorf("%s has no sentence of its own: %q", r.ID, r.Sentence())
		} else if r.Sentence() != w[0] || r.Settled() != w[1] {
			t.Errorf("%s: %q, then %q", r.ID, r.Sentence(), r.Settled())
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("%s isn't a problem on this server", id)
		}
	}
}

func TestDockerDownIsASentence(t *testing.T) {
	f := baseFacts()
	f.DockerErr, f.DockerDown = "it didn't answer", true
	r, _ := find(eval(f, metrics.Snapshot{Cores: 1}), "docker:down")
	if r.Sentence() != "Docker isn't answering" || r.Settled() != "Docker answers again" {
		t.Errorf("%q, then %q", r.Sentence(), r.Settled())
	}
}

// What opsie offers is what it does, not the pages it leads to.
func TestOffersAreWhatItDoes(t *testing.T) {
	r := Result{Fixes: []Fix{{Label: "Restart", Op: "unit.restart"}, {Label: "Logs", Special: "logs"}, {Label: "Open Services", Special: "tab:services"}, {Label: "Open tunnel", Special: "open:network"}}}
	if got := r.Offers(); !slices.Equal(got, []string{"Restart", "Logs"}) {
		t.Error(strings.Join(got, ", "))
	}
}
