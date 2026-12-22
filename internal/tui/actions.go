package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/systemd"
	"github.com/aloglu/opsie/internal/update"
)

// runFix carries out a fix.
func (m *Model) runFix(f health.Fix) tea.Cmd {
	switch {
	case f.Special == "unlock":
		m.modal = nil
		cmd := exec.Command("sudo", "-v", "-p", "\n  opsie needs your sudo password for admin access: ")
		return tea.ExecProcess(cmd, func(err error) tea.Msg { return unlockDoneMsg{err: err} })
	case f.Special == quitSpecial:
		return m.leave()
	case f.Special == "update":
		m.modal = nil
		if j := m.running(); j != nil {
			return m.setFlash("Update opsie once this is done: "+j.title, flashWarn, 5*time.Second)
		}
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
	case strings.HasPrefix(f.Special, "job:"):
		cmd, _ := m.jobSpecial(f)
		return cmd
	case f.Special == "logs" && f.Args["unit"] != "":
		return m.openLog("unit:" + f.Args["unit"])
	case f.Special == "logs":
		return m.openLog("ctr:" + f.Args["container"])
	case strings.HasPrefix(f.Special, "link:"):
		return m.openLink(strings.TrimPrefix(f.Special, "link:"))
	case f.Special == "open:prune":
		return m.openLink("prune")
	case strings.HasPrefix(f.Special, "page:"):
		name, key, _ := strings.Cut(strings.TrimPrefix(f.Special, "page:"), ":")
		return m.openPage(name, key)
	case strings.HasPrefix(f.Special, "open:"):
		// open:<tab>:<item>
		name, id, _ := strings.Cut(strings.TrimPrefix(f.Special, "open:"), ":")
		tab, ok := tabNamed(name)
		if !ok {
			return nil
		}
		if id == "" {
			return m.switchTab(tab)
		}
		return m.visit(tab, id)
	case strings.HasPrefix(f.Special, "snooze:"):
		return m.setSnooze(strings.TrimPrefix(f.Special, "snooze:"), m.now.Add(snoozeFor))
	case strings.HasPrefix(f.Special, "unsnooze:"):
		return m.setSnooze(strings.TrimPrefix(f.Special, "unsnooze:"), time.Time{})
	case f.Special == "motd:on" || f.Special == "motd:off":
		return m.loginSummary(f.Special == "motd:on")
	case f.Special == "config:set" || f.Special == "config:unset" || f.Special == "config:add" || f.Special == "config:remove" || f.Special == "config:name":
		return m.saveSetting(f)
	case strings.HasPrefix(f.Special, "explore:"):
		return m.explore(strings.TrimPrefix(f.Special, "explore:"), false)
	case strings.HasPrefix(f.Special, "explore!:"):
		return m.explore(strings.TrimPrefix(f.Special, "explore!:"), true)
	case f.Special == "clean":
		return m.openLink("clean")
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
		return m.openLink(f.Special)
	case strings.HasPrefix(f.Special, "backupfile:"):
		return m.openLink("bfile:" + strings.TrimPrefix(f.Special, "backupfile:"))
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
		return m.openLink("backupkey")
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
	}
	if !m.caller().Alive() {
		return m.setFlash("Admin access is locked; unlock it first", flashError, 5*time.Second)
	}
	return m.queueFix(f)
}

// queueFix runs an action as a job, in the detail view it was asked from,
// and says when it has to wait for another.
func (m *Model) queueFix(f health.Fix) tea.Cmd {
	var keys []string
	if m.modal != nil {
		keys = append(keys, m.modal.key)
	}
	j := m.jobFor(f, keys)
	cmd := m.startJob(j)
	if ahead := m.running(); ahead != nil && ahead != j {
		ahead.mu.Lock()
		title := ahead.title
		ahead.mu.Unlock()
		return tea.Batch(cmd, m.setFlash(j.title+": after "+title+" is done", flashInfo, 4*time.Second))
	}
	return cmd
}

// removes reports whether an action does away with what it's done to.
func removes(op string, args map[string]string) bool {
	switch op {
	case "docker.remove", "backup.delete", "backup.discard", "ssh.key-remove", "ufw.delete", "mcp.service-remove", "service.remove":
		return true
	}
	return false
}

func (m *Model) fixDone(msg fixDoneMsg) tea.Cmd {
	if msg.err != nil {
		if errors.Is(msg.err, priv.ErrHelperGone) {
			m.admin, m.adminErr = nil, msg.err
		}
		if m.modal != nil && msg.job == nil {
			m.modal.stage = stageView
			m.modal.err = msg.err.Error()
		}
		var again tea.Cmd
		if strings.HasPrefix(msg.fix.Op, "backup.") {
			// It may have got part of the way: look at the folder again.
			m.bk = backupsState{}
			m.forgetDisk()
			again = m.loadBackups(true)
		}
		if msg.job != nil {
			// The job says what failed, in its details and the header:
			// it isn't said again. What it changed on the way is looked
			// at again.
			m.gathering = false
			facts.Invalidate()
			systemd.Invalidate()
			return tea.Batch(again, m.gather(), m.tabPoll())
		}
		return tea.Batch(m.setFlash("Failed: "+msg.err.Error(), flashError, 6*time.Second), again)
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
	if msg.job != nil {
		// The result stays where it was asked, in the job. What was done
		// away with has no view of its own any more: its run shows instead.
		msg.job.mu.Lock()
		msg.job.done = done
		id, mine := msg.job.id, m.modal != nil && msg.job.belongs(m.modal.key)
		msg.job.mu.Unlock()
		if mine && removes(msg.fix.Op, msg.fix.Args) {
			m.modal.key, m.modal.arrived, m.modal.scroll = runKey(id), false, 0
		}
	} else {
		m.modal = nil
	}
	m.gathering = false
	facts.Invalidate()
	systemd.Invalidate()
	var said tea.Cmd
	if msg.job == nil {
		said = m.setFlash(done, kind, 5*time.Second)
	} else if kind == flashWarn {
		msg.job.mu.Lock()
		msg.job.partly = true
		msg.job.mu.Unlock()
	}
	return tea.Batch(said, m.gather(), m.tabPoll(), copyCmd)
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
	case tabNow, tabSecurity:
		return m.loadHistory()
	case tabCPU, tabMemory:
		return tea.Batch(m.pollProcs(), m.pollServices(), m.loadHistory())
	case tabNetwork:
		return tea.Batch(m.networkPoll(), m.pollDocker(), m.loadHistory())
	case tabStorage:
		return tea.Batch(m.storagePoll(), m.loadHistory())
	case tabServices:
		return tea.Batch(m.pollDocker(), m.pollUses(), m.pollServices(), m.loadHistory())
	case tabLogs:
		return m.fetchLogs()
	case tabAgents:
		return m.agentsPoll(false)
	case tabSettings:
		return m.loadBackups(false)
	}
	return nil
}

// refresh checks everything again now.
func (m *Model) refresh() tea.Cmd {
	m.gathering = false
	systemd.Invalidate()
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
