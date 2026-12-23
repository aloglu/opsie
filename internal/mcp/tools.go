package mcp

import (
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/audit"
	"github.com/aloglu/opsie/internal/daemon"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/history"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/metrics"
	"github.com/aloglu/opsie/internal/offsite"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/registry"
	"github.com/aloglu/opsie/internal/sites"
	"github.com/aloglu/opsie/internal/speedtest"
	"github.com/aloglu/opsie/internal/systemd"
)

func boolPtr(v bool) *bool { return &v }

func readOnlyAnnotations(title string, openWorld bool) *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{
		Title:          title,
		ReadOnlyHint:   true,
		IdempotentHint: true,
		OpenWorldHint:  boolPtr(openWorld),
	}
}

func (s *Server) registerReadTools() {
	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "server_overview",
		Description: "Get a complete health checklist of the server (problems first: critical, warning, info, ok) along with host info, CPU, memory, swap, load, disk usage, and background service status.",
		Annotations: readOnlyAnnotations("Server Overview & Health Checklist", true),
	}, s.toolServerOverview)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "system_metrics",
		Description: "Get live CPU, memory, swap, load, mounted disks, disk I/O, network traffic rates, network interfaces, and optionally historical metrics recorded by opsie's background service.",
		Annotations: readOnlyAnnotations("System Metrics & History", false),
	}, s.toolSystemMetrics)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "docker_status",
		Description: "List all Docker containers (state, health, project, ports, mounts, log sizes), live container CPU/memory/network stats, Docker disk usage, and unused images.",
		Annotations: readOnlyAnnotations("Docker Containers & Usage", false),
	}, s.toolDockerStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "docker_logs",
		Description: "Read recent log lines from a Docker container.",
		Annotations: readOnlyAnnotations("Docker Container Logs", false),
	}, s.toolDockerLogs)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "services_status",
		Description: "List systemd services (optionally only failed services) and systemd timers.",
		Annotations: readOnlyAnnotations("Systemd Services & Timers", false),
	}, s.toolServicesStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "service_logs",
		Description: "Read recent journald log lines for a systemd service unit.",
		Annotations: readOnlyAnnotations("Systemd Service Logs", false),
	}, s.toolServiceLogs)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "processes_list",
		Description: "List top running processes sorted by CPU or memory usage.",
		Annotations: readOnlyAnnotations("Running Processes", false),
	}, s.toolProcessesList)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "storage_status",
		Description: "Inspect mounted filesystems, cleanable disk space (journal, apt cache, autoremove), and optionally measure folder sizes under a specific path.",
		Annotations: readOnlyAnnotations("Storage & Cleanable Space", false),
	}, s.toolStorageStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "network_status",
		Description: "Inspect network interfaces, Cloudflare Tunnel connectors and routes, monitored websites, and recent speed test results.",
		Annotations: readOnlyAnnotations("Network, Tunnels & Sites", true),
	}, s.toolNetworkStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "security_status",
		Description: "Inspect SSH daemon settings, authorized keys, failed/accepted SSH logins, fail2ban jails, listening network ports, UFW firewall rules, and sudo configuration.",
		Annotations: readOnlyAnnotations("Security & Firewall Posture", false),
	}, s.toolSecurityStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "updates_status",
		Description: "Inspect pending apt/security updates, automatic upgrade configuration, reboot-required status, scheduled reboots, services needing restart, and which apps are updated on schedule with how that last went.",
		Annotations: readOnlyAnnotations("System Updates & Reboot Status", false),
	}, s.toolUpdatesStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "backups_status",
		Description: "List app backups, set-aside restore copies, nightly backup schedule and recent runs, and configured offsite backup destinations.",
		Annotations: readOnlyAnnotations("App Backups & Schedule", false),
	}, s.toolBackupsStatus)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "agents_usage",
		Description: "Report AI coding agent usage on this server (Claude Code, Codex, Antigravity) and configured API key spending (OpenRouter).",
		Annotations: readOnlyAnnotations("AI Agents Usage & Spend", true),
	}, s.toolAgentsUsage)

	sdk.AddTool(s.mcp, &sdk.Tool{
		Name:        "audit_log",
		Description: "Read recent actions taken on this server through opsie (dashboard or MCP), newest first.",
		Annotations: readOnlyAnnotations("opsie Audit Log", false),
	}, s.toolAuditLog)
}

// --- Tool input/output structs & handlers ---

type overviewArgs struct {
	IncludeOnline bool `json:"include_online,omitempty" jsonschema:"also run external checks (monitored sites and container image registries); defaults to false for fast responses"`
}

type healthItem struct {
	ID      string   `json:"id"`
	Status  string   `json:"status"`
	Title   string   `json:"title"`
	Summary string   `json:"summary,omitempty"`
	Detail  []string `json:"detail,omitempty"`
}

func (s *Server) toolServerOverview(ctx context.Context, _ *sdk.CallToolRequest, args overviewArgs) (*sdk.CallToolResult, any, error) {
	cfg := s.currentConfig()
	snap := s.collectMetrics(ctx)
	f := s.gatherer.GatherDomains(ctx, s.admin, s.adminErr, s.user, facts.DomainAll)
	if args.IncludeOnline {
		f.CheckOnline(ctx, cfg)
	}
	runs := daemon.ReadBackups(s.env.Paths.Service)
	var watcher health.Watcher
	haveWatcher := false
	if st, err := daemon.ReadStatus(s.env.Paths.Service); err == nil {
		haveWatcher = true
		watcher = health.Watcher{
			Dev:        s.env.Dev,
			Installed:  priv.ServiceInstalled(),
			HaveStatus: true,
			Version:    st.Version,
			Checked:    st.Checked,
			Every:      st.Every,
			SendError:  st.SendError,
			Problems:   st.Problems,
			LastSent:   st.LastSent,
			Heartbeat:  st.Heartbeat, HeartbeatError: st.HeartbeatError,
			ConfigPath: s.env.Paths.ConfigFile(),
			Notify:     cfg.Notify,
			Mine:       s.env.Version,
			Backups:    runs,
		}
	}
	var saved priv.Backups
	haveSaved := s.callRead(ctx, "backup.list", map[string]string{"dir": daemon.BackupsDir(cfg, s.user, s.env.Dev), "caller": s.user}, &saved) == nil
	results := health.Evaluate(health.Readings{
		Snap:        snap,
		HaveSnap:    true,
		Facts:       f,
		HaveFacts:   true,
		Thresholds:  cfg.Thresholds,
		Sites:       cfg.Sites,
		PublicPorts: cfg.Docker.PublicPorts,
		Watcher:     watcher,
		HaveWatcher: haveWatcher,
		Nightly: health.Nightly{
			Apps:    cfg.Backup.Nightly,
			At:      cfg.Backup.At,
			Every:   cfg.Backup.EveryDays,
			Runs:    runs,
			Running: watcher.Running(time.Now()),
		},
		HaveNightly: haveWatcher,
		Updates:     health.Updates{Apps: cfg.Updates.Apps, At: cfg.Updates.At, Runs: daemon.ReadUpdates(s.env.Paths.Service), Running: watcher.Running(time.Now())},
		Saved:       health.Saved{Last: priv.LastOf(saved.List), Skip: cfg.Backup.Skip, Keep: cfg.Backup.Keep},
		HaveSaved:   haveSaved,
		Spending:    s.spend.Read(ctx, cfg.Agents, time.Now()),
	})
	crit, warn := health.Issues(results)
	items := make([]healthItem, 0, len(results))
	for _, r := range results {
		items = append(items, healthItem{
			ID:      r.ID,
			Status:  r.Status.String(),
			Title:   r.Title,
			Summary: r.Summary,
			Detail:  r.Detail,
		})
	}
	return jsonResult(map[string]any{
		"hostname":        snap.Host.Hostname,
		"os":              snap.Host.OS,
		"kernel":          snap.Host.Kernel,
		"uptime":          human.Duration(snap.Host.Uptime),
		"admin_available": f.Admin.Available,
		"admin_error":     f.Admin.Err,
		"counts":          map[string]int{"critical": crit, "warning": warn, "total": len(items)},
		"cpu_percent":     snap.CPU,
		"memory_percent":  snap.Mem.Percent,
		"swap_percent":    snap.Swap.Percent,
		"load_1m":         snap.Load[0],
		"checklist":       items,
	})
}

type metricsArgs struct {
	HistoryHours int `json:"history_hours,omitempty" jsonschema:"optional hours of recorded history to include (1 to 168); 0 omits history"`
}

func (s *Server) toolSystemMetrics(ctx context.Context, _ *sdk.CallToolRequest, args metricsArgs) (*sdk.CallToolResult, any, error) {
	snap := s.collectMetrics(ctx)
	out := map[string]any{
		"at":         snap.At,
		"host":       snap.Host,
		"cpu":        snap.CPU,
		"memory":     snap.Mem,
		"swap":       snap.Swap,
		"load":       snap.Load,
		"disks":      snap.Disks,
		"disk_io":    snap.IO,
		"network":    snap.Net,
		"interfaces": metrics.Interfaces(),
		"sessions":   snap.Sessions,
	}
	if args.HistoryHours > 0 {
		h := min(args.HistoryHours, 168)
		samples, err := history.Read(s.env.Paths.Service, time.Now().Add(-time.Duration(h)*time.Hour))
		if err != nil {
			out["history_error"] = err.Error()
		} else {
			out["history_samples"] = len(samples)
			out["history"] = samples
		}
	}
	return jsonResult(out)
}

type dockerStatusArgs struct {
	CheckImageUpdates bool `json:"check_image_updates,omitempty" jsonschema:"query container registries via HEAD requests for newer image digests; defaults to false"`
}

func (s *Server) toolDockerStatus(ctx context.Context, _ *sdk.CallToolRequest, args dockerStatusArgs) (*sdk.CallToolResult, any, error) {
	f := s.gatherer.GatherDomains(ctx, s.admin, s.adminErr, s.user, facts.DomainDocker|facts.DomainImages)
	out := map[string]any{
		"admin_available": f.Admin.Available,
		"no_docker":       f.NoDocker,
		"containers":      f.Containers,
		"error":           f.DockerErr,
		"log_default":     f.LogDefault,
	}
	if f.Admin.Available && !f.NoDocker {
		var stats []priv.Stats
		if err := s.callRead(ctx, "docker.stats", nil, &stats); err == nil {
			out["stats"] = stats
		}
		var df []priv.DiskUsage
		if err := s.callRead(ctx, "docker.df", nil, &df); err == nil {
			out["disk_usage"] = df
		}
		var unused []priv.UnusedImage
		if err := s.callRead(ctx, "docker.unused", nil, &unused); err == nil {
			out["unused_images"] = unused
		}
		if args.CheckImageUpdates && len(f.Images) > 0 {
			out["image_updates"] = registry.Checks(ctx, f.Images)
		}
	}
	return jsonResult(out)
}

type dockerLogsArgs struct {
	Container string `json:"container" jsonschema:"name or ID of the Docker container"`
	Tail      int    `json:"tail,omitempty" jsonschema:"number of recent lines to return (1-1000, default 200)"`
}

func (s *Server) toolDockerLogs(ctx context.Context, _ *sdk.CallToolRequest, args dockerLogsArgs) (*sdk.CallToolResult, any, error) {
	tail := args.Tail
	if tail <= 0 {
		tail = 200
	}
	tail = min(tail, 1000)
	var text string
	if err := s.callRead(ctx, "docker.logs", map[string]string{
		"container": args.Container,
		"tail":      strconv.Itoa(tail),
	}, &text); err != nil {
		return nil, nil, err
	}
	return jsonResult(map[string]any{
		"container": args.Container,
		"tail":      tail,
		"logs":      hideCodes(text),
	})
}

type servicesStatusArgs struct {
	FailedOnly bool `json:"failed_only,omitempty" jsonschema:"if true, return only failed services"`
}

func (s *Server) toolServicesStatus(ctx context.Context, _ *sdk.CallToolRequest, args servicesStatusArgs) (*sdk.CallToolResult, any, error) {
	units, uerr := systemd.Services(ctx)
	timers, terr := systemd.Timers(ctx)
	if args.FailedOnly {
		var failed []systemd.Unit
		for _, u := range units {
			if u.Active == "failed" || u.Sub == "failed" {
				failed = append(failed, u)
			}
		}
		units = failed
	}
	out := map[string]any{
		"services": units,
		"timers":   timers,
	}
	if uerr != nil {
		out["services_error"] = uerr.Error()
	}
	if terr != nil {
		out["timers_error"] = terr.Error()
	}
	return jsonResult(out)
}

type serviceLogsArgs struct {
	Unit string `json:"unit" jsonschema:"systemd unit name (e.g. nginx.service)"`
	Tail int    `json:"tail,omitempty" jsonschema:"number of recent lines to return (1-1000, default 200)"`
}

func (s *Server) toolServiceLogs(ctx context.Context, _ *sdk.CallToolRequest, args serviceLogsArgs) (*sdk.CallToolResult, any, error) {
	tail := args.Tail
	if tail <= 0 {
		tail = 200
	}
	tail = min(tail, 1000)
	var text string
	if err := s.callRead(ctx, "unit.logs", map[string]string{
		"unit": args.Unit,
		"tail": strconv.Itoa(tail),
	}, &text); err != nil {
		return nil, nil, err
	}
	return jsonResult(map[string]any{
		"unit": args.Unit,
		"tail": tail,
		"logs": hideCodes(text),
	})
}

type processesArgs struct {
	SortBy string `json:"sort_by,omitempty" jsonschema:"sort order: 'cpu' (default) or 'memory'"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum processes to return (1-100, default 25)"`
}

func (s *Server) toolProcessesList(ctx context.Context, _ *sdk.CallToolRequest, args processesArgs) (*sdk.CallToolResult, any, error) {
	list := s.collectProcs(ctx)
	sortBy := strings.ToLower(strings.TrimSpace(args.SortBy))
	if sortBy == "memory" || sortBy == "mem" {
		sort.Slice(list, func(i, j int) bool { return list[i].RSS > list[j].RSS })
		sortBy = "memory"
	} else {
		sort.Slice(list, func(i, j int) bool { return list[i].CPU > list[j].CPU })
		sortBy = "cpu"
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 25
	}
	limit = min(limit, 100)
	if len(list) > limit {
		list = list[:limit]
	}
	return jsonResult(map[string]any{
		"sort_by":   sortBy,
		"count":     len(list),
		"processes": list,
	})
}

type storageArgs struct {
	Path string `json:"path,omitempty" jsonschema:"optional absolute directory path to measure folder sizes (e.g. /var or /home)"`
}

func (s *Server) toolStorageStatus(ctx context.Context, _ *sdk.CallToolRequest, args storageArgs) (*sdk.CallToolResult, any, error) {
	snap := s.collectMetrics(ctx)
	out := map[string]any{
		"admin_available": s.adminAvailable(),
		"disks":           snap.Disks,
		"disk_io":         snap.IO,
	}
	if s.adminAvailable() {
		var clean priv.Cleanable
		if err := s.callRead(ctx, "disk.cleanable", nil, &clean); err == nil {
			out["cleanable"] = clean
		}
		if p := strings.TrimSpace(args.Path); p != "" {
			var usage priv.DirUsage
			if err := s.callRead(ctx, "disk.usage", map[string]string{"path": p}, &usage); err != nil {
				out["folder_usage_error"] = err.Error()
			} else {
				out["folder_usage"] = usage
			}
		}
	}
	return jsonResult(out)
}

type networkArgs struct {
	CheckSites *bool `json:"check_sites,omitempty" jsonschema:"probe configured and tunnel-hosted websites; defaults to config setting (true)"`
}

func (s *Server) toolNetworkStatus(ctx context.Context, _ *sdk.CallToolRequest, args networkArgs) (*sdk.CallToolResult, any, error) {
	cfg := s.currentConfig()
	snap := s.collectMetrics(ctx)
	// The containers say which sites are off because their app was stopped.
	f := s.gatherer.GatherDomains(ctx, s.admin, s.adminErr, s.user, facts.DomainTunnel|facts.DomainDocker)
	out := map[string]any{
		"admin_available": f.Admin.Available,
		"traffic":         snap.Net,
		"interfaces":      metrics.Interfaces(),
		"tunnels":         f.Tunnels,
		"speedtests":      speedtest.Load(filepath.Join(s.env.Paths.State, "speedtest.json")),
	}
	checkSites := cfg.Sites.Check
	if args.CheckSites != nil {
		checkSites = *args.CheckSites
	}
	if checkSites {
		off := f.SitesOff()
		if len(off) > 0 {
			out["sites_of_stopped_apps"] = off
		}
		targets := sites.Targets(f.Tunnels, off, cfg.Sites.Extra)
		if len(targets) > 0 {
			out["sites"] = sites.Check(ctx, targets, sites.Options{Every: cfg.Sites.Visit(), Slow: cfg.Sites.Slow()})
		}
	}
	return jsonResult(out)
}

type emptyArgs struct{}

func (s *Server) toolSecurityStatus(ctx context.Context, _ *sdk.CallToolRequest, _ emptyArgs) (*sdk.CallToolResult, any, error) {
	f := s.gatherer.GatherDomains(ctx, s.admin, s.adminErr, s.user, facts.DomainSecurity)
	return jsonResult(map[string]any{
		"admin_available":   f.Admin.Available,
		"admin_error":       f.Admin.Err,
		"sshd":              f.SSHD,
		"sshd_error":        f.SSHDErr,
		"firewall":          f.Firewall,
		"firewall_error":    f.FirewallErr,
		"firewall_rules":    f.Rules,
		"rules_error":       f.RulesErr,
		"ssh_keys":          f.Keys,
		"keys_error":        f.KeysErr,
		"auth_failures":     f.Failures,
		"failures_error":    f.FailuresErr,
		"fail2ban":          f.Fail2ban,
		"fail2ban_error":    f.Fail2banErr,
		"listening_ports":   f.Listen,
		"listen_error":      f.ListenErr,
		"sudo":              f.Sudo,
		"sudo_error":        f.SudoErr,
		"passwordless_sudo": f.PasswordlessSudo,
	})
}

func (s *Server) toolUpdatesStatus(ctx context.Context, _ *sdk.CallToolRequest, _ emptyArgs) (*sdk.CallToolResult, any, error) {
	f, cfg := s.gatherer.GatherDomains(ctx, s.admin, s.adminErr, s.user, facts.DomainUpdates), s.currentConfig()
	return jsonResult(map[string]any{
		"admin_available":  f.Admin.Available,
		"admin_error":      f.Admin.Err,
		"apt":              f.Apt,
		"apt_error":        f.AptErr,
		"reboot_required":  f.RebootRequired,
		"reboot_packages":  f.RebootPackages,
		"scheduled_reboot": f.Scheduled,
		"stale_services":   f.Stale,
		"stale_error":      f.StaleErr,
		"scheduled_apps":   cfg.Updates.Apps,
		"scheduled_at":     cfg.Updates.At,
		"scheduled_runs":   daemon.ReadUpdates(s.env.Paths.Service),
	})
}

func (s *Server) toolBackupsStatus(ctx context.Context, _ *sdk.CallToolRequest, _ emptyArgs) (*sdk.CallToolResult, any, error) {
	cfg := s.currentConfig()
	dir := daemon.BackupsDir(cfg, s.user, s.env.Dev)
	out := map[string]any{
		"admin_available": s.adminAvailable(),
		"backup_dir":      dir,
		"nightly_apps":    cfg.Backup.Nightly,
		"nightly_at":      cfg.Backup.At,
		"nightly_every":   cfg.Backup.EveryDays,
		"nightly_runs":    daemon.ReadBackups(s.env.Paths.Service),
		"offsite":         offsite.Where(cfg.Backup),
		"encrypted":       cfg.Backup.EncryptTo != "",
	}
	if s.adminAvailable() {
		var b priv.Backups
		if err := s.callRead(ctx, "backup.list", map[string]string{"dir": dir, "caller": s.user}, &b); err != nil {
			out["list_error"] = err.Error()
		} else {
			out["backups"] = b
		}
	}
	return jsonResult(out)
}

func (s *Server) toolAgentsUsage(ctx context.Context, _ *sdk.CallToolRequest, _ emptyArgs) (*sdk.CallToolResult, any, error) {
	cfg := s.currentConfig()
	home := s.userHome()
	list := agents.Read(home, time.Now())
	svcs := agents.Services(ctx, cfg.Agents.Keys())
	return jsonResult(map[string]any{
		"agents":   list,
		"services": svcs,
	})
}

type auditLogArgs struct {
	Limit int `json:"limit,omitempty" jsonschema:"maximum entries to return (1-200, default 30)"`
}

type auditItem struct {
	Time        time.Time         `json:"time"`
	Action      string            `json:"action"`
	Description string            `json:"description"`
	Args        map[string]string `json:"args,omitempty"`
	Result      string            `json:"result"`
	Error       string            `json:"error,omitempty"`
	Unfinished  bool              `json:"unfinished,omitempty"`
	By          string            `json:"by,omitempty"`
}

func (s *Server) toolAuditLog(_ context.Context, _ *sdk.CallToolRequest, args auditLogArgs) (*sdk.CallToolResult, any, error) {
	limit := args.Limit
	if limit <= 0 {
		limit = 30
	}
	limit = min(limit, 200)
	raw := audit.Read(s.env.Paths.AuditLog(), limit)
	out := make([]auditItem, 0, len(raw))
	for _, d := range raw {
		out = append(out, auditItem{
			Time:        d.Time,
			Action:      d.Action,
			Description: audit.Describe(d.Entry),
			Args:        d.Args,
			Result:      d.Result,
			Error:       d.Error,
			Unfinished:  d.Unfinished,
			By:          d.By,
		})
	}
	return jsonResult(map[string]any{
		"count":   len(out),
		"entries": out,
	})
}
