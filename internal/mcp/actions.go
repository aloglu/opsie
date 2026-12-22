package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/systemd"
)

func actionAnnotations(title string, destructive bool) *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{
		Title:           title,
		ReadOnlyHint:    false,
		DestructiveHint: boolPtr(destructive),
		IdempotentHint:  false,
		OpenWorldHint:   boolPtr(false),
	}
}

func (s *Server) registerActionTools() {
	mut := s.policy.AllowMutate
	dest := s.policy.AllowDestructive
	if !mut && !dest {
		return
	}

	actionDesc := func(base, routine, destructive string) string {
		desc := base
		if mut && routine != "" {
			desc += " Routine actions (allow_mutate): " + routine + "."
		}
		if dest && destructive != "" {
			desc += " Destructive actions (allow_destructive): " + destructive + "."
		}
		return desc
	}

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "docker_action",
		Description: actionDesc("Perform a Docker action.", "start, stop, restart, log_truncate, project_start, project_stop, project_restart, compose_update", "remove, prune"),
		Annotations: actionAnnotations("Docker Action", dest),
	}, s.toolDockerAction)

	if mut {
		sdk.AddTool(s.mcp, &sdk.Tool{
			Name:        "service_action",
			Description: "Manage a systemd service unit. Actions (allow_mutate): start, stop, restart, reload, enable, disable, reset_failed.",
			Annotations: actionAnnotations("Systemd Service Action", false),
		}, s.toolServiceAction)
	}

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "backup_action",
		Description: actionDesc("Manage Docker app backups.", "create, verify", "restore, delete, discard"),
		Annotations: actionAnnotations("Backup Action", dest),
	}, s.toolBackupAction)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "maintenance_action",
		Description: actionDesc("Run system maintenance actions.", "apt_update, apt_upgrade, apt_clean, apt_autoremove, journal_vacuum, ntp_on, timezone, restart_stale, systemd_reexec, reboot_cancel", "reboot, reboot_at, poweroff, poweroff_at"),
		Annotations: actionAnnotations("System Maintenance Action", dest),
	}, s.toolMaintenanceAction)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "security_action",
		Description: actionDesc("Run security and firewall actions.", "ufw_allow, ufw_deny, ufw_enable", "ufw_delete, ufw_disable, ssh_passwords, ssh_rootlogin, ssh_key_add, ssh_key_remove, session_terminate, sudo_passwordless"),
		Annotations: actionAnnotations("Security & Firewall Action", dest),
	}, s.toolSecurityAction)
}

func (s *Server) callAction(ctx context.Context, op string, args map[string]string) (*sdk.CallToolResult, any, error) {
	if !s.adminAvailable() {
		if s.adminErr != nil {
			return nil, nil, fmt.Errorf("admin access unavailable: %w", s.adminErr)
		}
		return nil, nil, errors.New("admin access unavailable")
	}
	if s.remote.Load() && (needsApproval(op, args) || s.manyBackups(op, args)) {
		raw, waiting, err := s.askFirst(ctx, op, args)
		switch {
		case err != nil:
			return nil, nil, err
		case waiting != nil:
			return jsonResult(waiting)
		}
		return actionResult(op, args, raw)
	}
	if access, ok := priv.OpAccess(op); ok && access != priv.AccessRead {
		// What changes the server is seen through, though whoever asked for
		// it may lose their connection meanwhile.
		ctx = context.WithoutCancel(ctx)
	}
	who := ""
	if s.remote.Load() {
		who = caller(ctx)
	}
	raw, err := s.act(ctx, who, op, args)
	if err != nil {
		return nil, nil, err
	}
	return actionResult(op, args, raw)
}

// act does it, and writes down for whom.
func (s *Server) act(ctx context.Context, who, op string, args map[string]string) (json.RawMessage, error) {
	run := s.runner
	if who != "" {
		run.By = byAgent(who)
	}
	var raw json.RawMessage
	if err := run.Run(ctx, op, args, &raw); err != nil {
		return nil, err
	}
	s.gatherer.Invalidate()
	systemd.Invalidate()
	return raw, nil
}

func actionResult(op string, args map[string]string, raw json.RawMessage) (*sdk.CallToolResult, any, error) {
	var decoded any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &decoded)
	}
	return jsonResult(map[string]any{
		"ok":          true,
		"op":          op,
		"description": audit.Describe(audit.Entry{Action: op, Args: audit.RedactArgs(args)}),
		"result":      decoded,
	})
}

type dockerActionArgs struct {
	Action    string `json:"action" jsonschema:"one of: start, stop, restart, log_truncate, project_start, project_stop, project_restart, compose_update, remove, prune"`
	Container string `json:"container,omitempty" jsonschema:"container name (for start, stop, restart, log_truncate, remove)"`
	Project   string `json:"project,omitempty" jsonschema:"compose project name (for project_*, compose_update)"`
	Mode      string `json:"mode,omitempty" jsonschema:"for compose_update: pull (default), build, or recreate; for prune: safe (default), unused, or all"`
}

func (s *Server) toolDockerAction(ctx context.Context, _ *sdk.CallToolRequest, a dockerActionArgs) (*sdk.CallToolResult, any, error) {
	switch strings.ToLower(strings.TrimSpace(a.Action)) {
	case "start":
		return s.callAction(ctx, "docker.start", map[string]string{"container": a.Container})
	case "stop":
		return s.callAction(ctx, "docker.stop", map[string]string{"container": a.Container})
	case "restart":
		return s.callAction(ctx, "docker.restart", map[string]string{"container": a.Container})
	case "remove":
		return s.callAction(ctx, "docker.remove", map[string]string{"container": a.Container})
	case "log_truncate":
		return s.callAction(ctx, "docker.log-truncate", map[string]string{"container": a.Container})
	case "project_start":
		return s.callAction(ctx, "docker.project", map[string]string{"project": a.Project, "action": "start"})
	case "project_stop":
		return s.callAction(ctx, "docker.project", map[string]string{"project": a.Project, "action": "stop"})
	case "project_restart":
		return s.callAction(ctx, "docker.project", map[string]string{"project": a.Project, "action": "restart"})
	case "compose_update":
		mode := strings.TrimSpace(a.Mode)
		if mode == "" {
			mode = "pull"
		}
		return s.callAction(ctx, "compose.update", map[string]string{"project": a.Project, "mode": mode})
	case "prune":
		mode := strings.TrimSpace(a.Mode)
		if mode == "" {
			mode = "safe"
		}
		return s.callAction(ctx, "docker.prune", map[string]string{"mode": mode})
	default:
		return nil, nil, fmt.Errorf("unknown docker action %q", a.Action)
	}
}

type serviceActionArgs struct {
	Action string `json:"action" jsonschema:"one of: start, stop, restart, reload, enable, disable, reset_failed"`
	Unit   string `json:"unit" jsonschema:"systemd unit name (e.g. nginx.service)"`
}

func (s *Server) toolServiceAction(ctx context.Context, _ *sdk.CallToolRequest, a serviceActionArgs) (*sdk.CallToolResult, any, error) {
	opMap := map[string]string{
		"start":        "unit.start",
		"stop":         "unit.stop",
		"restart":      "unit.restart",
		"reload":       "unit.reload",
		"enable":       "unit.enable",
		"disable":      "unit.disable",
		"reset_failed": "unit.reset-failed",
	}
	op, ok := opMap[strings.ToLower(strings.TrimSpace(a.Action))]
	if !ok {
		return nil, nil, fmt.Errorf("unknown service action %q", a.Action)
	}
	return s.callAction(ctx, op, map[string]string{"unit": a.Unit})
}

type backupActionArgs struct {
	Action  string `json:"action" jsonschema:"one of: create, verify, restore, delete, discard"`
	Project string `json:"project,omitempty" jsonschema:"compose project name (for create, restore, discard)"`
	File    string `json:"file,omitempty" jsonschema:"backup file path (for verify, restore, delete)"`
	Stop    *bool  `json:"stop,omitempty" jsonschema:"for create: stop the app while backing up (defaults to config setting)"`
}

func (s *Server) toolBackupAction(ctx context.Context, _ *sdk.CallToolRequest, a backupActionArgs) (*sdk.CallToolResult, any, error) {
	cfg := s.currentConfig()
	dir := daemon.BackupsDir(cfg, s.user, s.env.Dev)
	keyFile := filepath.Join(filepath.Dir(s.env.Paths.ConfigFile()), "backup-key.txt")

	switch strings.ToLower(strings.TrimSpace(a.Action)) {
	case "create":
		stopApp := cfg.Backup.Stop
		if a.Stop != nil {
			stopApp = *a.Stop
		}
		stopVal := ""
		if stopApp {
			stopVal = "1"
		}
		return s.callAction(ctx, "backup.create", map[string]string{
			"project":   a.Project,
			"dir":       dir,
			"keep":      strconv.Itoa(cfg.Backup.Keep),
			"recipient": cfg.Backup.EncryptTo,
			"stop":      stopVal,
			"version":   s.env.Version,
			"caller":    s.user,
		})
	case "verify":
		return s.callAction(ctx, "backup.verify", map[string]string{
			"file":    a.File,
			"dir":     dir,
			"keyfile": keyFile,
			"caller":  s.user,
		})
	case "restore":
		return s.callAction(ctx, "backup.restore", map[string]string{
			"project": a.Project,
			"file":    a.File,
			"dir":     dir,
			"keyfile": keyFile,
			"caller":  s.user,
		})
	case "delete":
		return s.callAction(ctx, "backup.delete", map[string]string{
			"file":   a.File,
			"dir":    dir,
			"caller": s.user,
		})
	case "discard":
		return s.callAction(ctx, "backup.discard", map[string]string{
			"project": a.Project,
			"dir":     dir,
			"caller":  s.user,
		})
	default:
		return nil, nil, fmt.Errorf("unknown backup action %q", a.Action)
	}
}

type maintenanceActionArgs struct {
	Action string `json:"action" jsonschema:"one of: apt_update, apt_upgrade, apt_clean, apt_autoremove, journal_vacuum, ntp_on, timezone, restart_stale, systemd_reexec, reboot_cancel (also cancels a scheduled poweroff), reboot, reboot_at, poweroff, poweroff_at"`
	At     string `json:"at,omitempty" jsonschema:"HH:MM 24-hour time for reboot_at and poweroff_at (e.g. 04:00)"`
	Zone   string `json:"zone,omitempty" jsonschema:"IANA time zone for timezone (e.g. Europe/Istanbul)"`
}

func (s *Server) toolMaintenanceAction(ctx context.Context, _ *sdk.CallToolRequest, a maintenanceActionArgs) (*sdk.CallToolResult, any, error) {
	switch strings.ToLower(strings.TrimSpace(a.Action)) {
	case "apt_update":
		return s.callAction(ctx, "apt.update", nil)
	case "apt_upgrade":
		return s.callAction(ctx, "apt.upgrade", nil)
	case "apt_clean":
		return s.callAction(ctx, "apt.clean", nil)
	case "apt_autoremove":
		var clean priv.Cleanable
		if err := s.callRead(ctx, "disk.cleanable", nil, &clean); err != nil {
			return nil, nil, err
		}
		if len(clean.Autoremove) == 0 {
			return jsonResult(map[string]any{
				"ok":          true,
				"op":          "apt.autoremove",
				"description": "No unused packages to remove",
			})
		}
		return s.callAction(ctx, "apt.autoremove", map[string]string{
			"expect": strings.Join(clean.Autoremove, " "),
		})
	case "journal_vacuum":
		return s.callAction(ctx, "journal.vacuum", nil)
	case "ntp_on":
		return s.callAction(ctx, "time.ntp-on", nil)
	case "systemd_reexec":
		return s.callAction(ctx, "systemd.reexec", nil)
	case "reboot_cancel":
		return s.callAction(ctx, "system.reboot-cancel", nil)
	case "reboot":
		return s.callAction(ctx, "system.reboot", nil)
	case "reboot_at":
		return s.callAction(ctx, "system.reboot-at", map[string]string{"at": a.At})
	case "poweroff":
		return s.callAction(ctx, "system.poweroff", nil)
	case "poweroff_at":
		return s.callAction(ctx, "system.poweroff-at", map[string]string{"at": a.At})
	case "timezone":
		return s.callAction(ctx, "time.zone", map[string]string{"zone": a.Zone})
	case "restart_stale":
		return s.callAction(ctx, "restart.stale", nil)
	default:
		return nil, nil, fmt.Errorf("unknown maintenance action %q", a.Action)
	}
}

type securityActionArgs struct {
	Action      string `json:"action" jsonschema:"one of: ufw_allow, ufw_deny, ufw_enable, ufw_delete, ufw_disable, ssh_passwords, ssh_rootlogin, ssh_key_add, ssh_key_remove, session_terminate, sudo_passwordless"`
	Port        string `json:"port,omitempty" jsonschema:"port or range (for ufw_allow, e.g. 443/tcp)"`
	Proto       string `json:"proto,omitempty" jsonschema:"tcp or udp (optional for ufw_allow)"`
	IP          string `json:"ip,omitempty" jsonschema:"IP address or CIDR range (for ufw_deny)"`
	Rule        string `json:"rule,omitempty" jsonschema:"exact rule text from security_status (for ufw_delete)"`
	User        string `json:"user,omitempty" jsonschema:"Linux username (for ssh_key_add, ssh_key_remove, sudo_passwordless)"`
	Key         string `json:"key,omitempty" jsonschema:"SSH public key line (for ssh_key_add)"`
	Fingerprint string `json:"fingerprint,omitempty" jsonschema:"SSH key fingerprint (for ssh_key_remove)"`
	Enabled     string `json:"enabled,omitempty" jsonschema:"yes or no (for ssh_passwords, sudo_passwordless)"`
	Value       string `json:"value,omitempty" jsonschema:"yes, no, or prohibit-password (for ssh_rootlogin)"`
	Session     string `json:"session,omitempty" jsonschema:"logind session ID (for session_terminate)"`
}

func (s *Server) toolSecurityAction(ctx context.Context, _ *sdk.CallToolRequest, a securityActionArgs) (*sdk.CallToolResult, any, error) {
	switch strings.ToLower(strings.TrimSpace(a.Action)) {
	case "ufw_allow":
		return s.callAction(ctx, "ufw.allow", map[string]string{"port": a.Port, "proto": a.Proto})
	case "ufw_deny":
		return s.callAction(ctx, "ufw.deny", map[string]string{"ip": a.IP})
	case "ufw_enable":
		return s.callAction(ctx, "ufw.enable", nil)
	case "ufw_delete":
		return s.callAction(ctx, "ufw.delete", map[string]string{"rule": a.Rule})
	case "ufw_disable":
		return s.callAction(ctx, "ufw.disable", nil)
	case "ssh_passwords":
		return s.callAction(ctx, "ssh.passwords", map[string]string{"enabled": a.Enabled, "caller": s.user})
	case "ssh_rootlogin":
		return s.callAction(ctx, "ssh.rootlogin", map[string]string{"value": a.Value, "caller": s.user})
	case "ssh_key_add":
		u := a.User
		if u == "" {
			u = s.user
		}
		return s.callAction(ctx, "ssh.key-add", map[string]string{"user": u, "key": a.Key})
	case "ssh_key_remove":
		u := a.User
		if u == "" {
			u = s.user
		}
		return s.callAction(ctx, "ssh.key-remove", map[string]string{"user": u, "fingerprint": a.Fingerprint, "caller": s.user})
	case "session_terminate":
		return s.callAction(ctx, "session.terminate", map[string]string{"session": a.Session})
	case "sudo_passwordless":
		u := a.User
		if u == "" {
			u = s.user
		}
		return s.callAction(ctx, "sudo.passwordless", map[string]string{"user": u, "enabled": a.Enabled, "caller": s.user})
	default:
		return nil, nil, fmt.Errorf("unknown security action %q", a.Action)
	}
}

// policyModeLabel describes the active policy for logs and MCP instructions.
func (s *Server) policyModeLabel() string {
	switch {
	case s.policy.AllowDestructive && s.policy.AllowMutate:
		return "read + mutate + destructive"
	case s.policy.AllowDestructive:
		return "read + destructive"
	case s.policy.AllowMutate:
		return "read + mutate"
	default:
		return "read-only"
	}
}

var _ = priv.AccessRead
