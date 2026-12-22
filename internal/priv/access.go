package priv

import "sort"

// Access classifies the risk/privilege level of a helper operation so callers
// (such as an MCP server) can enforce least-privilege policies.
type Access string

const (
	AccessRead        Access = "read"
	AccessMutate      Access = "mutate"
	AccessDestructive Access = "destructive"
)

// OpInfo describes one registered helper operation.
type OpInfo struct {
	Name   string `json:"name"`
	Access Access `json:"access"`
}

var opAccess = map[string]Access{
	// Read-only
	"ping":              AccessRead,
	"sshd.config":       AccessRead,
	"firewall.status":   AccessRead,
	"docker.list":       AccessRead,
	"docker.stats":      AccessRead,
	"docker.df":         AccessRead,
	"docker.unused":     AccessRead,
	"docker.logs":       AccessRead,
	"tunnel.status":     AccessRead,
	"disk.usage":        AccessRead,
	"disk.cleanable":    AccessRead,
	"docker.images":     AccessRead,
	"reboot.scheduled":  AccessRead,
	"cron.list":         AccessRead,
	"docker.logdefault": AccessRead,
	"backup.list":       AccessRead,
	"backup.verify":     AccessRead,
	"backup.size":       AccessRead,
	"docker.preflight":  AccessRead,
	"ssh.keys":          AccessRead,
	"ssh.sessionkey":    AccessRead,
	"auth.failures":     AccessRead,
	"fail2ban.status":   AccessRead,
	"net.listen":        AccessRead,
	"firewall.rules":    AccessRead,
	"sudo.status":       AccessRead,
	"apt.status":        AccessRead,
	"restart.needed":    AccessRead,
	"unit.logs":         AccessRead,
	"memory.kills":      AccessRead,
	"logs.read":         AccessRead,
	"actions.left":      AccessRead,

	// Routine mutations
	"unit.restart":         AccessMutate,
	"unit.reset-failed":    AccessMutate,
	"unit.start":           AccessMutate,
	"unit.stop":            AccessMutate,
	"unit.reload":          AccessMutate,
	"unit.enable":          AccessMutate,
	"unit.disable":         AccessMutate,
	"docker.restart":       AccessMutate,
	"docker.start":         AccessMutate,
	"docker.stop":          AccessMutate,
	"docker.project":       AccessMutate,
	"compose.update":       AccessMutate,
	"compose.rollback":     AccessMutate,
	"compose.up":           AccessMutate,
	"compose.bindlocal":    AccessMutate,
	"compose.mount":        AccessMutate,
	"docker.log-limit":     AccessMutate,
	"docker.log-truncate":  AccessMutate,
	"journal.vacuum":       AccessMutate,
	"backup.create":        AccessMutate,
	"system.reboot-cancel": AccessMutate,
	"apt.clean":            AccessMutate,
	"apt.autoremove":       AccessMutate,
	"apt.update":           AccessMutate,
	"apt.upgrade":          AccessMutate,
	"apt.auto-on":          AccessMutate,
	"ufw.allow":            AccessMutate,
	"ufw.deny":             AccessMutate,
	"ufw.enable":           AccessMutate,
	"ufw.install":          AccessMutate,
	"fail2ban.install":     AccessMutate,
	"systemd.reexec":       AccessMutate,
	"proc.renice":          AccessMutate,
	"service.install":      AccessMutate,
	"service.refresh":      AccessMutate,
	"mcp.service-install":  AccessMutate,
	"time.ntp-on":          AccessMutate,
	"time.zone":            AccessMutate,
	"restart.stale":        AccessMutate,

	// Destructive / security-critical mutations
	"docker.remove":      AccessDestructive,
	"docker.prune":       AccessDestructive,
	"backup.restore":     AccessDestructive,
	"backup.delete":      AccessDestructive,
	"backup.discard":     AccessDestructive,
	"system.reboot":      AccessDestructive,
	"system.reboot-at":   AccessDestructive,
	"system.poweroff":    AccessDestructive,
	"system.poweroff-at": AccessDestructive,
	"ssh.passwords":      AccessDestructive,
	"ssh.rootlogin":      AccessDestructive,
	"ssh.key-add":        AccessDestructive,
	"ssh.key-remove":     AccessDestructive,
	"session.terminate":  AccessDestructive,
	"sudo.passwordless":  AccessDestructive,
	"ufw.delete":         AccessDestructive,
	"ufw.disable":        AccessDestructive,
	"proc.signal":        AccessDestructive,
	"service.remove":     AccessDestructive,
	"mcp.service-remove": AccessDestructive,
}

// OpAccess returns the access classification of op.
func OpAccess(op string) (Access, bool) {
	a, ok := opAccess[op]
	return a, ok
}

// ListOps returns every registered operation with its access classification,
// sorted by name.
func ListOps() []OpInfo {
	out := make([]OpInfo, 0, len(ops))
	for name := range ops {
		out = append(out, OpInfo{Name: name, Access: opAccess[name]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
