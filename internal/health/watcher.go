package health

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/human"
)

// Watcher is the background service's state, as the dashboard sees it.
type Watcher struct {
	Dev       bool // a development build, which runs it by hand
	Installed bool
	// From the service's status file:
	HaveStatus bool
	Version    string
	Checked    time.Time
	Every      int
	SendError  string
	Problems   []string
	LastSent   time.Time
	// Heartbeat is when the service that alerts when the server is down was
	// last told that it's up, and HeartbeatError why not since.
	Heartbeat      time.Time
	HeartbeatError string
	// ConfigPath is where the dashboard's settings are, which the service
	// reads too.
	ConfigPath string
	Notify     config.Notify
	// Mine is the dashboard's version.
	Mine string
	// Motd is whether the login summary is set up.
	Motd bool
	// Backups are what the nightly backups last did.
	Backups []BackupRun
	// Updates are what the scheduled updates of apps last did.
	Updates []UpdateRun
}

// Running reports whether the service has checked recently.
func (w Watcher) Running(now time.Time) bool {
	every := time.Duration(max(w.Every, 5)) * time.Second
	return w.HaveStatus && now.Sub(w.Checked) < 3*every+time.Minute
}

// Targets names where alerts go.
func Targets(n config.Notify) []string {
	var out []string
	if n.NtfyURL != "" {
		out = append(out, "ntfy")
	}
	if n.TelegramToken != "" && n.TelegramChat != "" {
		out = append(out, "Telegram")
	}
	if n.WebhookURL != "" {
		out = append(out, "webhook")
	}
	return out
}

// heartbeatLate is how long the service that alerts when the server is down can
// go without a word from here before that's a warning.
const heartbeatLate = 5 * time.Minute

// heartbeatHost names that service, or "" if there's none.
func heartbeatHost(n config.Notify) string {
	u, err := url.Parse(n.HeartbeatURL)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func watcher(w Watcher, now time.Time) Result {
	r := Result{ID: "watcher", Title: "Background checks"}
	what := "They run the dashboard's checks while it's closed, keep a history, and alert you when something breaks and when it's fixed."
	targets := Targets(w.Notify)
	alerts := "Alerts go to " + strings.Join(targets, " and ") + "."
	if len(targets) == 0 {
		alerts = "No alerts are set up. Add an ntfy topic, Telegram bot or webhook in Settings."
	}
	running := w.Running(now)
	switch {
	case w.Dev && !running && w.Installed:
		r.Status, r.Summary = Info, "by the installed opsie"
		r.Detail = []string{what, "This is a development build: the opsie that's installed runs them, and what it says of them is there."}
		return r
	case w.Dev && !running:
		r.Status, r.Summary = Info, "off"
		r.Detail = []string{what, "A development build doesn't install them. Run: make daemon"}
		return r
	case !w.Installed && !w.Dev:
		r.Status, r.Summary = Info, "off"
		r.Detail = []string{what, "They run as a system service that only root can change, and update with opsie.", alerts}
		r.Fixes = []Fix{{Label: "Turn on", Full: "Turn on background checks", Op: "service.install", Args: map[string]string{"config": w.ConfigPath}, Done: "Background checks are on"}}
		return r
	case !running:
		r.Status, r.Summary = Warn, "not running"
		r.Detail = []string{"They haven't checked in lately, so nothing watches while the dashboard is closed. Their log says why."}
		if !w.Dev {
			r.Fixes = []Fix{
				{Label: "Restart", Op: "unit.restart", Args: map[string]string{"unit": "opsie.service"}, Done: "Restarted the background checks"},
				{Label: "Logs", Special: "logs", Args: map[string]string{"unit": "opsie.service"}},
			}
		}
		return r
	}
	r.Status, r.Summary = OK, "on"
	if len(targets) > 0 {
		r.Summary = "on · alerts by " + strings.Join(targets, ", ")
	}
	r.Detail = []string{fmt.Sprintf("Checked %s ago, every %s.", human.Duration(now.Sub(w.Checked)), human.Duration(time.Duration(w.Every)*time.Second)), alerts}
	if !w.LastSent.IsZero() {
		r.Detail = append(r.Detail, "Last alert sent "+human.Duration(now.Sub(w.LastSent))+" ago.")
	}
	if len(targets) == 0 {
		r.Status, r.Summary = Info, "on · no alerts set"
	}
	if to := heartbeatHost(w.Notify); to != "" {
		switch {
		case w.HeartbeatError != "" && now.Sub(w.Heartbeat) > heartbeatLate:
			r.Status, r.Summary = Warn, "server-down alert failing"
			r.Detail = append([]string{"opsie can't tell " + to + " that the server is up: " + w.HeartbeatError + ". So it may alert you that the server is down. It's tried again every minute."}, r.Detail...)
		case !w.Heartbeat.IsZero():
			r.Detail = append(r.Detail, "Told "+to+" "+human.Duration(now.Sub(w.Heartbeat))+" ago that the server is up. It alerts you when that stops.")
		}
	}
	if len(w.Problems) > 0 {
		r.Status, r.Summary = Warn, "settings problem"
		r.Detail = append([]string{"There's a mistake in " + shortPath(w.ConfigPath) + ": " + strings.Join(w.Problems, "; ") + "."}, r.Detail...)
	}
	if w.SendError != "" {
		r.Status, r.Summary = Warn, "alerts failing"
		r.Detail = append([]string{"The last alert couldn't be sent: " + w.SendError + ". It's tried again on the next check."}, r.Detail...)
	}
	if len(targets) > 0 {
		r.Fixes = append(r.Fixes, Fix{Label: "Send test", Full: "Send a test alert", Say: "to where your alerts go", Special: "notify:test"})
	} else {
		r.Fixes = append(r.Fixes, Fix{Label: "Set up alerts", Say: "where to send them, in Settings", Special: "tab:settings"})
	}
	downToo := ""
	if to := heartbeatHost(w.Notify); to != "" {
		downToo = " The service at " + to + " will then alert you that the server is down, unless you pause it there."
	}
	if !w.Dev {
		if w.Version != "" && w.Version != w.Mine {
			r.Detail = append(r.Detail, "They run opsie "+w.Version+"; this is "+w.Mine+".")
			r.Fixes = append(r.Fixes, Fix{Label: "Update", Full: "Update the background checks", Say: "to this version of opsie", Op: "service.install", Args: map[string]string{"config": w.ConfigPath}, Done: "Background checks updated"})
		}
		if w.Motd {
			r.Detail = append(r.Detail, "A short summary of what they found shows each time you log in.")
			r.Fixes = append(r.Fixes, Fix{Label: "Hide at login", Special: "motd:off"})
		} else {
			r.Detail = append(r.Detail, "opsie can also show a short summary of what they found each time you log in over SSH.")
			r.Fixes = append(r.Fixes, Fix{Label: "Show at login", Special: "motd:on"})
		}
		r.Fixes = append(r.Fixes,
			Fix{Label: "Logs", Special: "logs", Args: map[string]string{"unit": "opsie.service"}},
			Fix{Label: "Turn off", Full: "Turn off background checks", Op: "service.remove", Danger: true,
				Confirm: "Stop the background checks and remove the service? Nothing will watch the server while the dashboard is closed. The history is kept." + downToo,
				Done:    "Background checks are off"})
	}
	return r
}

func shortPath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+"/") {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}
