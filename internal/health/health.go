// Package health turns readings into a checklist: what's fine, what needs
// a look, and what's broken, each with the actions that can fix it.
package health

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/priv"
)

// Status is how a check came out. Higher is worse.
type Status int

const (
	OK Status = iota
	Info
	Unknown
	Warn
	Crit
)

// String returns the status name for display and structured outputs.
func (s Status) String() string {
	switch s {
	case OK:
		return "ok"
	case Info:
		return "info"
	case Unknown:
		return "unknown"
	case Warn:
		return "warn"
	case Crit:
		return "crit"
	default:
		return "unknown"
	}
}

// Result is one line of the checklist.
type Result struct {
	// ID stays the same across runs so the selection can follow a result.
	ID      string `json:"id"`
	Status  Status `json:"status"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	// Says is what's wrong in a sentence of its own, for where the title and
	// the summary aren't next to each other in a list, like an alert: "Disk /
	// is 95% full". Over is what's said once it isn't so any more. See Sentence
	// and Settled.
	Says string `json:"-"`
	Over string `json:"-"`
	// Detail explains the result in a few sentences.
	Detail []string `json:"detail,omitempty"`
	Fixes  []Fix    `json:"fixes,omitempty"`
	// Held is set on what can't be judged for now, like a site whose app is
	// stopped for its backup: alerts leave it as it was.
	Held bool `json:"held,omitempty"`
	// Covers are the results that aren't there because of this one, by ID, or
	// by what their ID starts with when it ends in a colon: when Docker
	// doesn't answer, nothing is known of its containers. That they're gone
	// doesn't mean they're fine.
	Covers []string `json:"-"`
	// Alike is what a warning has in common with others of its kind, as
	// it's said of several: "containers are open to the internet". The
	// dashboard has those in one row. Of is what this one is about.
	Alike string `json:"-"`
	Of    string `json:"-"`
	// Ask is a question that only you can answer, if that's what this is
	// about: its fixes are the answers.
	Ask string `json:"-"`
}

// Fix is an action that addresses a result.
type Fix struct {
	// Label is the button: a verb, or two or three words, as the details it
	// is in say of what. Full is the whole of it, for where those can't be
	// seen: in Find, in the question and as a job. It has what it's
	// done to in it. Only set where the label and that aren't enough.
	Label string `json:"label"`
	Full  string `json:"full,omitempty"`
	// Say is what comes of it here, in a few words, if that's more than
	// what's always true of it: see Saying. Answer is what it's called as an
	// answer to the question of its result.
	Say    string `json:"say,omitempty"`
	Answer string `json:"-"`
	// Current is set on the option a setting has now.
	Current bool `json:"-"`
	// Op and Args are sent to the admin helper. Special fixes ("unlock",
	// "update") are handled by the dashboard itself instead.
	Op      string            `json:"op,omitempty"`
	Args    map[string]string `json:"args,omitempty"`
	Special string            `json:"special,omitempty"`
	// Danger fixes ask for confirmation first, and Countdown more seconds
	// of grace after that.
	Danger    bool   `json:"danger,omitempty"`
	Confirm   string `json:"confirm,omitempty"`
	Countdown int    `json:"countdown,omitempty"`
	// Done is the message shown when the fix worked.
	Done string `json:"done,omitempty"`
	// Input, when set, asks for a value first, which goes into Args.
	Input *Input `json:"input,omitempty"`
	// Wanted is set on what's called for now, such as an update that's out,
	// and Aside on what never is, though it starts or changes something: see
	// Arrange.
	Wanted bool `json:"wanted,omitempty"`
	Aside  bool `json:"-"`
}

// Input is a value a fix asks for before running.
type Input struct {
	Prompt      string
	Arg         string
	Placeholder string
	// Kind checks and describes the value as it's typed: "key", "port",
	// "ip", "url", "hours", "chat", "text", or "number:MIN:MAX".
	Kind string
	// Value is what the field starts with.
	Value string
	// Secret hides what's typed.
	Secret bool
	// The fix's Confirm and Done may say {Arg}, which becomes the value.
}

// Readings is everything the checks look at.
type Readings struct {
	Snap       metrics.Snapshot
	HaveSnap   bool
	Facts      facts.Facts
	HaveFacts  bool
	Thresholds config.Thresholds
	// Update is a newer opsie version, if one is out.
	Update string
	// Watcher is the background service, when the dashboard asks; the
	// service itself leaves it out.
	Watcher     Watcher
	HaveWatcher bool
	// Sites are the site check settings, for what counts as slow.
	Sites config.Sites
	// PublicPorts are published container ports meant to be public.
	PublicPorts []string
	// Nightly is the nightly backup setup, when it's known.
	Nightly     Nightly
	HaveNightly bool
	// Updates are the scheduled updates of apps, known when that is.
	Updates Updates
	// Saved is which backups there are, when they could be looked at.
	Saved     Saved
	HaveSaved bool
	// Spending is what the services paid by use said, when they've been
	// asked.
	Spending Spending
}

// Evaluate runs every check, worst results first.
func Evaluate(in Readings) []Result {
	var out []Result
	add := func(r ...Result) { out = append(out, r...) }

	if in.HaveFacts {
		add(admin(in.Facts)...)
	}
	if in.HaveSnap {
		add(load(in.Snap, in.Thresholds), memory(in.Snap, in.Thresholds))
		add(swap(in.Snap, in.Thresholds)...)
		add(disks(in.Snap, in.Thresholds)...)
	}
	if in.HaveFacts {
		f := in.Facts
		add(services(f)...)
		add(containers(f)...)
		add(paused(f)...)
		add(reboot(f))
		add(sshLogin(f)...)
		add(sshKeys(f))
		add(firewall(f))
		add(clock(f))
		add(sudo(f))
		add(updates(f, f.At)...)
		add(logins(f)...)
		add(dockerPorts(f, in.PublicPorts)...)
		add(dockerLogs(f)...)
		add(tunnels(f)...)
		add(sitesCheck(f, in.Sites)...)
		add(images(f)...)
	}
	if in.HaveNightly {
		now := time.Now()
		if in.HaveFacts {
			now = in.Facts.At
		}
		add(nightlyBackups(in.Nightly, now)...)
		add(appUpdates(in.Updates, now)...)
	}
	if in.HaveSaved && in.HaveFacts {
		add(unsaved(in.Facts, in.Nightly, in.Saved, in.Facts.At)...)
	}
	add(spending(in.Spending)...)
	if in.HaveWatcher && in.HaveFacts {
		add(watcher(in.Watcher, in.Facts.At))
	}
	if in.Update != "" {
		add(Result{
			ID: "update", Status: Info, Title: "opsie " + in.Update + " is out",
			Summary: "update",
			Detail:  []string{"A new version of opsie is available. Updating shows what changed, then restarts opsie."},
			Fixes:   []Fix{{Label: "Update opsie", Special: "update", Wanted: true}},
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Status > out[j].Status })
	return out
}

// Issues counts the results that need attention.
func Issues(results []Result) (crit, warn int) {
	for _, r := range results {
		switch r.Status {
		case Crit:
			crit++
		case Warn:
			warn++
		}
	}
	return crit, warn
}

func admin(f facts.Facts) []Result {
	if f.Admin.Available {
		return nil
	}
	r := Result{ID: "admin", Status: Warn, Title: "Admin access", Summary: "locked"}
	if f.Admin.NeedsPassword {
		r.Detail = []string{"Some checks and every action need root, through sudo. Unlocking asks for your password once, until you quit."}
		r.Fixes = []Fix{{Label: "Unlock", Special: "unlock"}}
	} else {
		r.Summary = "unavailable"
		r.Detail = []string{"opsie couldn't start its admin helper: " + f.Admin.Err, "Until it runs, checks that need root are skipped and actions are off."}
		r.Fixes = []Fix{{Label: "Retry", Special: "unlock"}}
	}
	return []Result{r}
}

func load(s metrics.Snapshot, t config.Thresholds) Result {
	cores := max(s.Cores, 1)
	perCore := s.Load[0] / float64(cores)
	r := Result{
		ID: "load", Status: OK, Title: "CPU load",
		Summary: fmt.Sprintf("%.2f on %s", s.Load[0], human.Plural(cores, "core", "cores")),
		Detail: []string{
			fmt.Sprintf("Load averages over 1, 5 and 15 minutes: %.2f, %.2f, %.2f.", s.Load[0], s.Load[1], s.Load[2]),
			fmt.Sprintf("That's %.2f per core. Above %.1f per core, work starts waiting for the CPU.", perCore, t.LoadWarn),
		},
	}
	r.Over = "The CPU has calmed down"
	switch {
	case perCore >= t.LoadCrit:
		r.Status, r.Says = Crit, "The CPU has far too much to do"
	case perCore >= t.LoadWarn:
		r.Status, r.Says = Warn, "The CPU has too much to do"
	}
	return r
}

func memory(s metrics.Snapshot, t config.Thresholds) Result {
	r := Result{
		ID: "memory", Status: OK, Title: "Memory",
		Summary: fmt.Sprintf("%.0f%% used", s.Mem.Percent),
		Detail: []string{fmt.Sprintf("%s of %s in use, %s available. Caches the kernel can free aren't counted as used.",
			human.Bytes(s.Mem.Used), human.Bytes(s.Mem.Total), human.Bytes(s.Mem.Available))},
		Says: fmt.Sprintf("Memory is %.0f%% full", s.Mem.Percent), Over: "Memory has room again",
	}
	switch {
	case s.Mem.Percent >= t.MemoryCrit:
		r.Status = Crit
		r.Detail = append(r.Detail, "The kernel will soon start killing processes to free memory.")
	case s.Mem.Percent >= t.MemoryWarn:
		r.Status = Warn
	}
	return r
}

func swap(s metrics.Snapshot, t config.Thresholds) []Result {
	if s.Swap.Total == 0 || s.Swap.Percent < t.SwapWarn {
		return nil
	}
	return []Result{{
		ID: "swap", Status: Warn, Title: "Swap",
		Summary: fmt.Sprintf("%.0f%% used", s.Swap.Percent),
		Detail: []string{fmt.Sprintf("%s of %s swap in use. Heavy swapping makes everything slow; something may be using more memory than the server has.",
			human.Bytes(s.Swap.Used), human.Bytes(s.Swap.Total))},
		Says: fmt.Sprintf("Swap is %.0f%% full", s.Swap.Percent), Over: "Swap has room again",
	}}
}

func disks(s metrics.Snapshot, t config.Thresholds) []Result {
	var out []Result
	for _, d := range s.Stuck {
		out = append(out, Result{
			ID: "disk:" + d.Mount, Status: Crit, Title: "Disk " + d.Mount, Summary: d.Err,
			Says: "Disk " + d.Mount + " " + d.Err, Over: "Disk " + d.Mount + " answers again",
			Detail: []string{fmt.Sprintf("%s (%s) is mounted on %s, but %s.", d.Device, d.FSType, d.Mount, d.Err),
				"That's usually a network drive whose server is gone, or a disk that's failing. Whatever uses it waits or fails until it's back or unmounted."},
		})
	}
	for _, d := range s.Disks {
		r := Result{
			ID: "disk:" + d.Mount, Status: OK, Title: "Disk " + d.Mount,
			Summary: fmt.Sprintf("%.0f%% · %s free", d.Percent, human.Bytes(d.Free)),
			Detail: []string{fmt.Sprintf("%s of %s used on %s (%s).",
				human.Bytes(d.Used), human.Bytes(d.Total), d.Device, d.FSType)},
			Fixes: []Fix{{Label: "Explore", Special: "explore:" + d.Mount}, {Label: "Clean up", Full: "Free up space", Special: "clean"}},
			Says:  fmt.Sprintf("Disk %s is %.0f%% full", d.Mount, d.Percent), Over: "Disk " + d.Mount + " has room again",
		}
		switch {
		case d.Percent >= t.DiskCrit:
			r.Status = Crit
			r.Detail = append(r.Detail, "When a disk fills up, databases, logs and containers start failing.")
		case d.Percent >= t.DiskWarn:
			r.Status = Warn
			r.Alike, r.Of = "disks are filling up", d.Mount
		}
		if d.InodePercent >= 90 && r.Status < Warn {
			r.Status = Warn
			r.Summary = fmt.Sprintf("%.0f%% of inodes", d.InodePercent)
			r.Says = "Disk " + d.Mount + " can't take many more files"
			what := fmt.Sprintf("%.0f%% of its inodes are used. At 100%% no new files can be made", d.InodePercent)
			if d.InodePercent > 99.95 {
				what = "No inodes are left, so no new files can be made"
			}
			r.Detail = append(r.Detail, what+", however much space is free. It's usually millions of tiny files.")
		}
		out = append(out, r)
	}
	return out
}

func services(f facts.Facts) []Result {
	if f.FailedUnitsErr != "" {
		return []Result{{ID: "units", Status: Unknown, Title: "Services", Summary: "unknown", Detail: []string{f.FailedUnitsErr}, Covers: []string{"unit:"}}}
	}
	if len(f.FailedUnits) == 0 {
		return []Result{{ID: "units", Status: OK, Title: "Services", Summary: "none failed",
			Detail: []string{"No systemd unit is in the failed state."}}}
	}
	var out []Result
	for _, unit := range f.FailedUnits {
		out = append(out, Result{
			ID: "unit:" + unit, Status: Crit, Title: unit, Summary: "failed", Says: unit + " failed",
			Detail: []string{
				"This systemd unit stopped with an error.",
				"Restarting tries it again. Reset forgets the failure without starting it, for units you don't need.",
			},
			Fixes: []Fix{
				{Label: "Restart", Op: "unit.restart", Args: map[string]string{"unit": unit}, Done: "Restarted " + unit},
				{Label: "Logs", Special: "logs", Args: map[string]string{"unit": unit}},
				{Label: "Reset", Full: "Clear the failure of " + unit, Op: "unit.reset-failed", Args: map[string]string{"unit": unit}, Done: "Cleared " + unit},
			},
		})
	}
	return out
}

// Ended is what became of a container that isn't running: "crashed" when it
// ended by itself with an error, and "stopped" when it was told to, or was
// done.
func Ended(c priv.Container) string {
	if c.Crashed() {
		return "crashed"
	}
	return "stopped"
}

// ContainerStatus describes a container's state in a few words, like
// "up 3d", "crashed 2h ago" or "restarting".
func ContainerStatus(c priv.Container, now time.Time) string {
	switch c.State {
	case "running":
		if c.Started.IsZero() {
			return "up"
		}
		return "up " + human.Duration(now.Sub(c.Started))
	case "exited":
		s := Ended(c)
		if !c.Finished.IsZero() && c.Finished.Year() > 1 {
			s += " " + human.Duration(now.Sub(c.Finished)) + " ago"
		}
		return s
	}
	return c.State
}

// restartWarn is how many automatic restarts mark a container as flaky.
const restartWarn = 3

func containers(f facts.Facts) []Result {
	if f.NoDocker {
		return nil
	}
	if f.DockerErr != "" {
		// Nothing is known of what's told from the containers, either.
		covers := []string{"docker", "ctr:", "ports:", "docker-logs", "tunnel:", "site:"}
		if f.DockerDown {
			args := map[string]string{"unit": "docker.service"}
			return []Result{{ID: "docker:down", Status: Crit, Title: "Docker", Summary: "isn't answering", Covers: covers,
				Says: "Docker isn't answering", Over: "Docker answers again",
				Detail: []string{"Docker is set to run here but doesn't answer, so its apps can't be checked, and may be down: " + f.DockerErr + "."},
				Fixes: []Fix{
					{Label: "Restart", Full: "Restart Docker", Op: "unit.restart", Args: args, Danger: true, Done: "Restarted Docker",
						Confirm: "Restart Docker now? Every container stops for a moment; ones set to restart come back on their own."},
					{Label: "Logs", Special: "logs", Args: args},
				}}}
		}
		return []Result{{ID: "docker", Status: Unknown, Title: "Containers", Summary: f.DockerErr, Detail: []string{"Docker couldn't be checked: " + f.DockerErr + "."}, Covers: covers}}
	}
	now := time.Now()
	var out []Result
	running, crashed := 0, 0
	for _, c := range f.Containers {
		restart := Fix{Label: "Restart", Op: "docker.restart", Args: map[string]string{"container": c.Name}, Done: "Restarted " + c.Name}
		logs := Fix{Label: "Logs", Special: "logs", Args: map[string]string{"container": c.Name}}
		about := []string{"Image: " + c.Image + ". Status: " + ContainerStatus(c, now) + "."}
		if c.State == "running" {
			running++
		}
		if c.Crashed() {
			crashed++
		}
		if _, ok := pausedNow(f, c.Project); ok {
			continue // it's stopped on purpose, or only just back
		}
		switch {
		case c.State == "running" && c.Health == "unhealthy":
			out = append(out, Result{ID: "ctr:" + c.Name, Status: Crit, Title: c.Name, Summary: "unhealthy", Says: c.Name + " is unhealthy",
				Detail: append([]string{"The container is running but failing its health check."}, about...),
				Fixes:  []Fix{logs, restart}})
		case c.State == "restarting":
			out = append(out, Result{ID: "ctr:" + c.Name, Status: Crit, Title: c.Name, Summary: "restart loop", Says: c.Name + " keeps restarting",
				Detail: append([]string{fmt.Sprintf("The container keeps crashing and Docker keeps restarting it (%d times so far). Its logs usually say why.", c.Restarts)}, about...),
				Fixes:  []Fix{logs, restart}})
		case c.Crashed():
			why := fmt.Sprintf("The container stopped with exit code %d, which usually means an error.", c.Exit)
			if c.OOM {
				why = "The container was killed for using too much memory."
			}
			out = append(out, Result{ID: "ctr:" + c.Name, Status: Warn, Title: c.Name, Summary: "crashed", Says: c.Name + " crashed", Alike: "containers crashed", Of: c.Name,
				Detail: append([]string{why}, about...),
				Fixes:  []Fix{logs, {Label: "Start", Op: "docker.start", Args: map[string]string{"container": c.Name}, Done: "Started " + c.Name}}})
		case c.State == "dead":
			out = append(out, Result{ID: "ctr:" + c.Name, Status: Crit, Title: c.Name, Summary: "dead", Says: c.Name + " is stuck",
				Detail: append([]string{"Docker couldn't stop or remove this container cleanly."}, about...)})
		case c.State == "running" && c.Restarts >= restartWarn:
			out = append(out, Result{ID: "ctr:" + c.Name, Status: Warn, Title: c.Name, Summary: fmt.Sprintf("restarted %d times", c.Restarts), Says: c.Name + " crashes now and then", Alike: "containers crash now and then", Of: c.Name,
				Detail: append([]string{fmt.Sprintf("Docker has restarted it %d times since it was made, so it crashes now and then. Restarting it yourself resets the count.", c.Restarts)}, about...),
				Fixes:  []Fix{logs, restart}})
		}
	}
	summary := human.Plural(running, "running", "running")
	if stopped := len(f.Containers) - running - crashed; stopped > 0 {
		summary += fmt.Sprintf(" · %d stopped", stopped)
	}
	if crashed > 0 {
		summary += fmt.Sprintf(" · %d crashed", crashed)
	}
	status := OK
	if len(out) > 0 {
		status = Info
	}
	out = append(out, Result{ID: "docker", Status: status, Title: "Containers", Summary: summary,
		Detail: []string{fmt.Sprintf("%s in total. Ones that were stopped, or were done, like one-off setup jobs, aren't problems. Services has the details.", human.Plural(len(f.Containers), "container", "containers"))},
		Fixes:  []Fix{{Label: "Open Services", Say: "every app and service", Special: "tab:services"}}})
	return out
}

func reboot(f facts.Facts) Result {
	if at := f.Scheduled.At; !at.IsZero() {
		when := at.Local().Format("15:04")
		if at.Sub(f.At) > 24*time.Hour {
			when = at.Local().Format("Mon 15:04")
		}
		r := Result{ID: "reboot", Status: Info, Title: "Restart", Summary: "set for " + when,
			Detail: []string{"The server restarts at " + at.Local().Format("15:04 on Mon 2 Jan") + ". New logins are refused for the five minutes before."},
			Fixes:  RestartFixes(f)}
		if f.Scheduled.Off() {
			r.Title, r.Fixes = "Shutdown", ShutdownFixes(f)
			r.Detail = []string{"The server shuts down at " + at.Local().Format("15:04 on Mon 2 Jan") + ". New logins are refused for the five minutes before. " + OffForGood}
		}
		return r
	}
	if !f.RebootRequired {
		return Result{ID: "reboot", Status: OK, Title: "Restart", Summary: "not needed",
			Detail: []string{"No installed update is waiting for a restart."}, Fixes: RestartFixes(f)}
	}
	detail := []string{"Updates were installed that only take effect after a restart, usually a new kernel or system library."}
	if len(f.RebootPackages) > 0 {
		detail = append(detail, "Waiting: "+strings.Join(f.RebootPackages, ", ")+".")
	}
	detail = append(detail, "Restarting disconnects everyone, including this session. Containers set to restart come back on their own.")
	summary := "needed"
	if n := len(f.RebootPackages); n > 0 {
		summary = "needed · " + human.Plural(n, "package", "packages")
	}
	return Result{
		ID: "reboot", Status: Warn, Title: "Restart", Summary: summary, Detail: detail,
		Says: "The server needs a restart", Over: "The server no longer needs a restart",
		Fixes: RestartFixes(f),
	}
}

func sshLogin(f facts.Facts) []Result {
	if f.SSHDErr != "" {
		return []Result{{ID: "ssh", Status: Unknown, Title: "SSH login", Summary: f.SSHDErr, Detail: []string{"SSH settings couldn't be read: " + f.SSHDErr + "."}, Covers: []string{"ssh:"}}}
	}
	cfg := f.SSHD
	passwords := cfg["passwordauthentication"] == "yes" || cfg["kbdinteractiveauthentication"] == "yes"
	rootLogin := cfg["permitrootlogin"]
	detail := []string{
		fmt.Sprintf("Port %s. Password login: %s. Root login: %s.", orDash(cfg["port"]), yesNo(passwords), describeRootLogin(rootLogin)),
	}
	var out []Result
	if passwords {
		why := "Anyone can try guessing passwords over SSH. With a key set up, there's no need for them."
		if MyKeys(f) == 0 {
			why += " Add an SSH key for " + f.User + " first (on the Security page), then passwords can be turned off without locking you out."
		}
		out = append(out, Result{ID: "ssh:passwords", Status: Warn, Title: "SSH allows passwords", Summary: "on",
			Says: "SSH allows passwords", Over: "SSH no longer allows passwords",
			Detail: append([]string{why}, detail...), Fixes: PasswordFixes(f)})
	}
	if rootLogin == "yes" {
		out = append(out, Result{ID: "ssh:root", Status: Warn, Title: "SSH root password login", Summary: "allowed",
			Says: "Root can log in with a password", Over: "Root can no longer log in with a password",
			Detail: append([]string{"Root can log in with a password. Allowing root only with a key, or not at all, is safer."}, detail...), Fixes: RootFixes(f)})
	}
	if len(out) == 0 {
		out = append(out, Result{ID: "ssh", Status: OK, Title: "SSH login", Summary: "keys only", Detail: detail})
	}
	return out
}

func describeRootLogin(v string) string {
	switch v {
	case "yes":
		return "allowed with a password"
	case "without-password", "prohibit-password":
		return "keys only"
	case "forced-commands-only":
		return "forced commands only"
	case "no":
		return "off"
	case "":
		return "—"
	}
	return v
}

func sshKeys(f facts.Facts) Result {
	if f.KeysErr != "" {
		return Result{ID: "keys", Status: Unknown, Title: "SSH keys", Summary: f.KeysErr, Detail: []string{"Authorized keys couldn't be counted: " + f.KeysErr + "."}}
	}
	total := 0
	var parts []string
	for _, k := range f.Keys {
		if len(k.Keys) > 0 {
			total += len(k.Keys)
			parts = append(parts, fmt.Sprintf("%s %d", k.User, len(k.Keys)))
		}
	}
	r := Result{ID: "keys", Status: Info, Title: "SSH keys", Summary: human.Plural(total, "key", "keys"),
		Detail: []string{"Keys in authorized_keys files, which can log in without a password."}}
	if len(parts) > 0 {
		r.Summary += " · " + strings.Join(parts, ", ")
	}
	return r
}

func firewall(f facts.Facts) Result {
	fw := f.Firewall
	switch {
	case f.FirewallErr != "":
		return Result{ID: "firewall", Status: Unknown, Title: "Firewall", Summary: f.FirewallErr, Detail: []string{"The firewall couldn't be checked: " + f.FirewallErr + "."}}
	case fw.Tool == "":
		return Result{ID: "firewall", Status: Warn, Title: "Firewall", Summary: "none",
			Says: "The server has no firewall", Over: "The firewall is on",
			Detail: []string{"No firewall: every listening port can be reached from the internet."}, Fixes: FirewallFixes(f)}
	case !fw.Active:
		return Result{ID: "firewall", Status: Warn, Title: "Firewall", Summary: fw.Tool + " is off",
			Says: "The firewall is off", Over: "The firewall is on",
			Detail: []string{fw.Tool + " is installed but not active, so every listening port is reachable from the internet."}, Fixes: FirewallFixes(f)}
	}
	detail := []string{fmt.Sprintf("%s is active with %s.", fw.Tool, human.Plural(fw.Rules, "rule", "rules"))}
	if fw.Default != "" {
		detail = append(detail, "Default: "+fw.Default+".")
	}
	return Result{ID: "firewall", Status: OK, Title: "Firewall", Summary: fmt.Sprintf("%s · %s", fw.Tool, human.Plural(fw.Rules, "rule", "rules")), Detail: detail}
}

func clock(f facts.Facts) Result {
	t := f.Time
	r := Result{ID: "clock", Status: OK, Title: "Clock", Summary: "synced · " + t.Timezone, Over: "The clock is in sync again"}
	switch {
	case !t.Known:
		r.Status, r.Summary = Unknown, "unknown"
		r.Detail = []string{"timedatectl isn't available, so time sync couldn't be checked."}
	case !t.NTP:
		r.Status, r.Summary, r.Says = Warn, "sync off", "The clock isn't kept in sync"
		r.Detail = []string{"Network time sync is off, so the clock will drift. TLS, logs and scheduled jobs all depend on the right time."}
		r.Fixes = []Fix{{Label: "Sync time", Full: "Turn on time sync", Op: "time.ntp-on", Done: "Time sync is on"}}
	case !t.Synced:
		r.Status, r.Summary, r.Says = Warn, "not synced", "The clock isn't in sync"
		r.Detail = []string{"Time sync hasn't reached a time server yet. If this lasts, check outgoing NTP (UDP 123) isn't blocked."}
	default:
		r.Detail = []string{"The clock is synchronized with network time. Timezone: " + t.Timezone + "."}
	}
	return r
}

func sudo(f facts.Facts) Result {
	if f.PasswordlessSudo {
		return Result{ID: "sudo", Status: Info, Title: "Passwordless sudo", Summary: "on",
			Detail: []string{
				"Your account can run anything as root without a password, so anyone who gets into it gets root.",
				"opsie works either way: without it, it asks for your password once when you open it.",
			}, Fixes: SudoFixes(f)}
	}
	return Result{ID: "sudo", Status: OK, Title: "Passwordless sudo", Summary: "off",
		Detail: []string{"sudo asks for your password, so a stolen SSH key alone doesn't give root."}, Fixes: SudoFixes(f)}
}

func yesNo(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// Name is what an action is called away from its details.
func (f Fix) Name() string {
	if f.Full != "" {
		return f.Full
	}
	return f.Label
}
