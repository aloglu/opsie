package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/ops"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/update"
)

// runFix carries out a fix.
func (m *Model) runFix(f health.Fix) tea.Cmd {
	switch {
	case f.Special == "unlock":
		m.modal = nil
		cmd := exec.Command("sudo", "-v", "-p", "\n  opsie needs your sudo password for admin access: ")
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return unlockDoneMsg{err: err} })
	case f.Special == "update":
		m.modal = nil
		exe, err := update.Executable()
		if err != nil {
			return m.setFlash(err.Error(), flashError, 5*time.Second)
		}
		cmd := exec.Command(exe, "update", "--from-app")
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return selfUpdatedMsg{err: err} })
	case f.Special == "update:check":
		return m.checkVersion()
	case f.Special == "notify:test":
		return m.testAlert(f)
	case f.Special == "notify:weekly":
		return m.sendWeekly(f)
	case f.Special == "logs" && f.Args["unit"] != "":
		return m.openUnitLogs(f.Args["unit"])
	case f.Special == "logs":
		return m.openLogs(f.Args["container"])
	case strings.HasPrefix(f.Special, "open:") && f.Special != "open:prune":
		// open:<tab>:<item>
		name, id, _ := strings.Cut(strings.TrimPrefix(f.Special, "open:"), ":")
		tab, ok := tabNamed(name)
		if !ok {
			return nil
		}
		cmd := m.switchTab(tab)
		if id == "" {
			m.modal = nil
			return cmd
		}
		return tea.Batch(cmd, m.openItem(tab, id))
	case strings.HasPrefix(f.Special, "snooze:"):
		return m.setSnooze(strings.TrimPrefix(f.Special, "snooze:"), m.now.Add(snoozeFor))
	case strings.HasPrefix(f.Special, "unsnooze:"):
		return m.setSnooze(strings.TrimPrefix(f.Special, "unsnooze:"), time.Time{})
	case f.Special == "quit":
		return m.quit()
	case f.Special == "motd:on" || f.Special == "motd:off":
		return m.loginSummary(f.Special == "motd:on")
	case f.Special == "config:set" || f.Special == "config:unset" || f.Special == "config:add" || f.Special == "config:remove" || f.Special == "config:name":
		return m.saveSetting(f)
	case strings.HasPrefix(f.Special, "explore:"):
		return m.explore(strings.TrimPrefix(f.Special, "explore:"), false)
	case strings.HasPrefix(f.Special, "explore!:"):
		return m.explore(strings.TrimPrefix(f.Special, "explore!:"), true)
	case f.Special == "clean":
		m.modal = &modal{key: "clean"}
		return m.loadClean()
	case f.Special == "speedtest:run":
		return m.runSpeedTest()
	case f.Special == "agents:refresh":
		m.modal = nil
		return tea.Batch(m.agentsPoll(true), m.setFlash("Reading the logs again…", flashInfo, 2*time.Second))
	case f.Special == "sites:recheck":
		sites.Forget()
		m.modal = nil
		return m.refresh()
	case strings.HasPrefix(f.Special, "backup:"):
		m.modal = &modal{key: f.Special}
		return tea.Batch(m.loadBackups(false), m.measureApp(strings.TrimPrefix(f.Special, "backup:")))
	case strings.HasPrefix(f.Special, "backupfile:"):
		m.modal = &modal{key: "bfile:" + strings.TrimPrefix(f.Special, "backupfile:")}
		return m.loadBackups(false)
	case strings.HasPrefix(f.Special, "backupcopy:"):
		m.modal = nil
		return tea.Batch(m.setFlash("Copying off the server…", flashOK, 4*time.Second), m.copyOff(strings.TrimPrefix(f.Special, "backupcopy:")))
	case f.Special == "move:pack":
		return m.packAll()
	case f.Special == "move:restore":
		return m.restoreAll(f.Args["identity"])
	case f.Special == "move:settings":
		return m.restoreSettings(f.Args["identity"])
	case f.Special == "move:keepkey":
		return m.keepKey()
	case strings.HasPrefix(f.Special, "move:fetch:"):
		return m.fetchBackups(strings.TrimPrefix(f.Special, "move:fetch:"))
	case f.Special == "backupkey:new":
		return m.newBackupKey()
	case f.Special == "backupkey:remove":
		return m.removeBackupKey()
	case f.Special == "backupkey:show":
		m.modal = &modal{key: "backupkey"}
		return nil
	case f.Special == "mcp:newsecret":
		return m.newMCPSecret()
	case f.Special == "mcp:copysecret":
		return m.copyMCPSecret()
	case f.Special == "mcp:turnon":
		return m.turnOnMCP()
	case f.Special == "folder":
		return m.folderShell(f.Args["dir"])
	case f.Special == "shell":
		return m.shell(f.Args["container"])
	case strings.HasPrefix(f.Special, "tab:"):
		if tab, ok := tabNamed(strings.TrimPrefix(f.Special, "tab:")); ok {
			return m.switchTab(tab)
		}
		return nil
	case f.Special == "open:prune":
		m.tab = tabApps
		return m.openItem(tabApps, "prune")
	}
	if m.admin == nil || !m.admin.Alive() {
		return m.setFlash("Admin access is locked; unlock it first", flashError, 5*time.Second)
	}
	if isUpdate(f) {
		return m.updateApp(f)
	}
	if m.modal != nil {
		m.modal.stage, m.modal.err, m.modal.started = stageRunning, "", time.Now()
	}
	runner := ops.Runner{Caller: m.admin, AuditLog: m.env.Paths.AuditLog(), Policy: ops.AllowAll}
	return func() tea.Msg {
		var out json.RawMessage
		err := runner.Run(context.Background(), f.Op, f.Args, &out)
		return fixDoneMsg{fix: f, out: out, err: err}
	}
}

func (m *Model) fixDone(msg fixDoneMsg) tea.Cmd {
	if msg.err != nil {
		if errors.Is(msg.err, priv.ErrHelperGone) {
			m.admin, m.adminErr = nil, msg.err
		}
		if m.modal != nil {
			m.modal.stage = stageView
			m.modal.err = msg.err.Error()
		}
		if strings.HasPrefix(msg.fix.Op, "backup.") {
			// It may have got part of the way: look at the folder again.
			m.bk = backupsState{}
			m.forgetDisk()
			return tea.Batch(m.setFlash("Failed: "+msg.err.Error(), flashError, 6*time.Second), m.loadBackups(true))
		}
		return m.setFlash("Failed: "+msg.err.Error(), flashError, 6*time.Second)
	}
	done, kind := msg.fix.Done, flashOK
	switch msg.fix.Op {
	case "restart.stale":
		// Says which, and what couldn't be, in the colour of how it went.
		var r priv.StaleRestart
		if json.Unmarshal(msg.out, &r) == nil {
			var names []string
			for _, u := range r.Restarted {
				names = append(names, strings.TrimSuffix(u, ".service"))
			}
			done = "Restarted " + human.Plural(len(names), "service", "services")
			if len(names) > 0 && len(names) <= 3 {
				done = "Restarted " + strings.Join(names, ", ")
			}
			if len(r.Failed) > 0 {
				done += "; couldn't restart " + strings.Join(r.Failed, "; ")
				kind = flashWarn
			}
		}
	case "docker.prune", "journal.vacuum", "apt.clean", "apt.autoremove":
		m.forgetDisk()
	case "backup.verify":
		var v priv.VerifyResult
		if json.Unmarshal(msg.out, &v) == nil {
			switch {
			case v.Opened:
				done = "The backup is good: it opens and reads back in full, " + human.Plural(v.Files, "file", "files") + ", " + human.Bytes(v.Bytes)
			case v.Intact:
				done = "The file is intact: it matches the checksum made when it was written. Its key isn't here to open it"
			}
		}
	case "compose.bindlocal":
		var kept string
		if json.Unmarshal(msg.out, &kept) == nil && kept != "" {
			done += "; the old compose file is " + filepath.Base(kept)
		}
	case "backup.create", "backup.restore", "backup.delete", "backup.discard", "compose.update":
		m.bk = backupsState{}
		m.forgetDisk()
	}
	var copyCmd tea.Cmd
	if msg.fix.Op == "backup.create" && offsite.Configured(m.env.Config.Backup) {
		var info priv.BackupInfo
		if json.Unmarshal(msg.out, &info) == nil && info.Path != "" {
			done += "; copying it off the server…"
			copyCmd = m.copyOff(info.Path)
		}
	}
	if msg.fix.Op == "docker.prune" {
		var freed uint64
		if json.Unmarshal(msg.out, &freed) == nil {
			done = "Freed " + human.Bytes(freed)
		}
		m.dock.dfAt = time.Time{} // measure again
	}
	// Removing a container or stopping a project leaves the detail view
	// with nothing to show, so close it after any action.
	m.modal = nil
	m.gathering = false
	facts.Invalidate()
	return tea.Batch(m.setFlash(done, kind, 5*time.Second), m.gather(), m.tabPoll(), copyCmd)
}

// shell opens an interactive shell in a container, handing the terminal
// over until it exits.
func (m *Model) shell(container string) tea.Cmd {
	if !priv.ValidContainer(container) {
		return nil
	}
	m.modal = nil
	_ = audit.Log(m.env.Paths.AuditLog(), audit.Entry{Action: "docker.shell", Args: map[string]string{"container": container}, Result: "requested"})
	script := `printf '\n  Shell in %s. Type exit to go back to opsie.\n\n' "$1"
exec sudo docker exec -it "$1" sh -c 'if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi'`
	cmd := exec.Command("sh", "-c", script, "opsie-shell", container)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return shellDoneMsg{container: container, action: "docker.shell", args: map[string]string{"container": container}, err: err}
	})
}

// tabPoll refreshes whatever the current tab shows on its own schedule.
func (m *Model) tabPoll() tea.Cmd {
	switch m.tab {
	case tabNow:
		return m.loadHistory()
	case tabApps:
		return tea.Batch(m.pollDocker(), m.loadHistory())
	case tabSystem:
		return tea.Batch(m.pollProcs(), m.pollServices(), m.loadHistory())
	case tabStorage:
		return m.storagePoll()
	case tabNetwork:
		return tea.Batch(m.networkPoll(), m.loadHistory())
	case tabAgents:
		return m.agentsPoll(false)
	}
	if m.wantsServices() {
		return m.pollServices()
	}
	return nil
}

// refresh checks everything again now.
func (m *Model) refresh() tea.Cmd {
	m.gathering = false
	m.asked = map[string]health.Result{}
	m.askedOnline, m.onlineAgain = false, false
	for _, r := range m.alerts() {
		m.asked[r.ID] = r
	}
	// It says so until the checks are back, and then what they found.
	return tea.Batch(m.gather(), m.tabPoll(), m.setFlash("Checking everything again…", flashInfo, time.Minute))
}

// sayChecked is what a check you asked for found: what's fine now, what's
// new, or that nothing changed, in the color of the worst of it.
func (m *Model) sayChecked(before map[string]health.Result) tea.Cmd {
	after := m.alerts()
	var fixed, fresh []string
	now := map[string]bool{}
	for _, r := range after {
		now[r.ID] = true
		if _, was := before[r.ID]; !was {
			fresh = append(fresh, r.Title)
		}
	}
	for id, r := range before {
		if !now[id] {
			fixed = append(fixed, r.Title)
		}
	}
	slices.Sort(fixed)
	names := func(list []string) string {
		if len(list) == 1 {
			return list[0]
		}
		return fmt.Sprintf("%s and %d more", list[0], len(list)-1)
	}
	var parts []string
	if len(fixed) > 0 {
		parts = append(parts, names(fixed)+" fine now")
	}
	if len(fresh) > 0 {
		parts = append(parts, "new: "+names(fresh))
	}
	need := attentionWord(len(after))
	need = strings.ToLower(need[:1]) + need[1:]
	switch {
	case len(after) == 0:
		parts = append(parts, "all clear")
	case len(fixed) == 0 && len(fresh) == 0:
		parts = append(parts, "nothing changed, "+need)
	default:
		parts = append(parts, need)
	}
	kind := flashOK
	if len(after) > 0 {
		kind = flashWarn
		if after[0].Status >= health.Crit {
			kind = flashError
		}
	}
	return m.setFlash("Checked everything: "+strings.Join(parts, "; "), kind, 8*time.Second)
}
