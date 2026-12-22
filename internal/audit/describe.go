package audit

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Describe returns a human-readable summary of what a logged action did.
func Describe(e Entry) string {
	a := e.Args
	unit := strings.TrimSuffix(a["unit"], ".service")
	var w string
	switch e.Action {
	case "unit.restart":
		w = "Restarted " + unit
	case "unit.start":
		w = "Started " + unit
	case "unit.stop":
		w = "Stopped " + unit
	case "unit.reload":
		w = "Reloaded " + unit
	case "unit.enable":
		w = unit + " starts at boot"
	case "unit.disable":
		w = unit + " doesn't start at boot"
	case "unit.reset-failed":
		w = "Cleared " + unit + "'s failure"
	case "docker.restart":
		w = "Restarted " + a["container"]
	case "docker.start":
		w = "Started " + a["container"]
	case "docker.stop":
		w = "Stopped " + a["container"]
	case "docker.remove":
		w = "Removed " + a["container"]
	case "docker.project":
		verb := ""
		switch a["action"] {
		case "start":
			verb = "Started"
		case "stop":
			verb = "Stopped"
		case "restart":
			verb = "Restarted"
		}
		w = verb + " all of " + a["project"]
	case "compose.update":
		// The dashboard does it in two halves, an AI agent in one go.
		verb := "Updated "
		switch build := a["mode"] == "build"; {
		case a["mode"] == "recreate" || a["stage"] == "start":
			verb = "Recreated "
		case a["stage"] == "fetch" && build:
			verb = "Built new images for "
		case a["stage"] == "fetch":
			verb = "Pulled new images for "
		case build:
			verb = "Rebuilt "
		}
		w = verb + a["project"]
		if e.By == Schedule {
			w += " on schedule"
		}
	case "compose.rollback":
		w = "Rolled back " + a["project"]
		if e.By == Schedule {
			w += ", as its update didn't work"
		}
	case "compose.up":
		w = "Started the app in " + shortenHome(a["dir"])
	case "compose.bindlocal":
		w = "Made port " + a["port"] + "/" + a["proto"] + " of " + a["project"] + " local only"
	case "compose.mount":
		w = "Mounted " + a["dir"] + " in " + a["project"]
	case "docker.prune":
		w = "Docker clean-up"
	case "docker.log-limit":
		w = "Limited logs for new containers"
	case "docker.log-truncate":
		w = "Emptied " + a["container"] + "'s log"
	case "backup.create":
		w = "Backed up " + a["project"]
	case "backup.restore":
		w = "Restored " + a["project"] + " from " + filepath.Base(a["file"])
	case "backup.delete":
		w = "Deleted backup " + filepath.Base(a["file"])
	case "backup.verify":
		w = "Checked backup " + filepath.Base(a["file"])
	case "backup.discard":
		w = "Deleted " + a["project"] + "'s set-aside data"
	case "journal.vacuum":
		w = "Trimmed the system log"
	case "apt.clean":
		w = "Cleared downloaded packages"
	case "apt.autoremove":
		w = "Removed unneeded packages"
	case "apt.update":
		w = "Checked for updates"
	case "apt.upgrade":
		if w = "Installed updates"; a["package"] != "" {
			w = "Installed " + a["package"]
		}
	case "apt.auto-on":
		w = "Turned on automatic security updates"
	case "system.reboot":
		w = "Restarted the server"
	case "system.reboot-at":
		w = "Set a restart for " + a["at"]
	case "system.reboot-cancel":
		w = "Cancelled the restart or shutdown"
	case "system.poweroff":
		w = "Shut the server down"
	case "system.poweroff-at":
		w = "Set a shutdown for " + a["at"]
	case "restart.stale":
		w = "Restarted services after updates"
	case "systemd.reexec":
		w = "Restarted systemd"
	case "time.ntp-on":
		w = "Turned on time sync"
	case "time.zone":
		w = "Changed the time zone to " + a["zone"]
	case "ssh.key-add":
		w = "Added an SSH key"
	case "ssh.key-remove":
		w = "Removed an SSH key"
	case "ssh.passwords":
		w = "SSH passwords: " + a["enabled"]
	case "ssh.rootlogin":
		w = "SSH root login: " + a["value"]
	case "session.terminate":
		w = "Ended a login session"
	case "sudo.passwordless":
		w = "Passwordless sudo: " + a["enabled"]
	case "ufw.enable":
		w = "Turned the firewall on"
	case "ufw.disable":
		w = "Turned the firewall off"
	case "ufw.install":
		w = "Installed ufw"
	case "ufw.allow":
		w = "Allowed " + a["port"] + " in the firewall"
	case "ufw.deny":
		w = "Blocked " + a["ip"] + " in the firewall"
	case "ufw.delete":
		w = "Removed a firewall rule"
	case "fail2ban.install":
		w = "Installed fail2ban"
	case "proc.signal":
		w = "Sent " + a["signal"] + " to process " + a["pid"]
	case "proc.renice":
		w = "Changed process " + a["pid"] + "'s priority"
	case "service.install":
		w = "Turned on background checks"
	case "service.refresh":
		w = "Refreshed background checks"
	case "service.remove":
		w = "Turned off background checks"
	case "mcp.service-install":
		w = "Installed MCP background service"
	case "mcp.service-remove":
		w = "Removed MCP background service"
	}
	if strings.TrimSpace(w) != "" {
		return w
	}
	var parts []string
	for k, v := range a {
		parts = append(parts, k+"="+v)
	}
	sort.Strings(parts)
	return strings.TrimSpace(e.Action + " " + strings.Join(parts, " "))
}

func shortenHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+string(os.PathSeparator)); ok {
		return "~/" + rest
	}
	return p
}
