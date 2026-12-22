package priv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// The operations the helper performs, by name. Each one validates its own
// arguments; anything not listed here is refused.
var ops = map[string]func(ctx context.Context, args map[string]string) (any, error){
	"ping": func(context.Context, map[string]string) (any, error) { return "pong", nil },

	// Reading
	"sshd.config":       opSSHDConfig,
	"firewall.status":   opFirewall,
	"docker.list":       opDockerList,
	"docker.stats":      opDockerStats,
	"docker.df":         opDockerDF,
	"docker.unused":     opDockerUnused,
	"docker.logs":       opDockerLogs,
	"tunnel.status":     opTunnel,
	"disk.usage":        opDiskUsage,
	"disk.cleanable":    opCleanable,
	"docker.images":     opImages,
	"reboot.scheduled":  opScheduled,
	"cron.list":         opCron,
	"docker.logdefault": opLogDefault,
	"backup.list":       opBackupList,
	"backup.verify":     opBackupVerify,
	"backup.size":       opBackupSize,
	"docker.preflight":  opPreflight,
	"ssh.keys":          opKeys,
	"ssh.sessionkey":    opSessionKey,
	"auth.failures":     opFailures,
	"fail2ban.status":   opFail2ban,
	"net.listen":        opListen,
	"firewall.rules":    opRules,
	"sudo.status":       opSudo,
	"apt.status":        opApt,
	"restart.needed":    opStale,
	"unit.logs":         opUnitLogs,
	"actions.left":      opLeft,

	// Changing
	"unit.restart":         unitChange("restart"),
	"unit.reset-failed":    unitChange("reset-failed"),
	"docker.restart":       containerOp("restart"),
	"docker.start":         containerOp("start"),
	"docker.stop":          containerOp("stop"),
	"docker.remove":        containerOp("rm"),
	"docker.project":       opProject,
	"compose.update":       opComposeUpdate,
	"compose.rollback":     opComposeRollback,
	"compose.up":           opComposeUp,
	"compose.bindlocal":    opBindLocal,
	"compose.mount":        opComposeMount,
	"docker.log-limit":     opLogLimit,
	"docker.log-truncate":  opLogTruncate,
	"memory.kills":         opMemoryKills,
	"logs.read":            opLogsRead,
	"journal.vacuum":       opJournalVacuum,
	"backup.create":        opBackupCreate,
	"backup.restore":       opBackupRestore,
	"backup.delete":        opBackupDelete,
	"backup.discard":       opBackupDiscard,
	"system.reboot-at":     opRebootAt,
	"system.reboot-cancel": opRebootCancel,
	"system.poweroff-at":   opPoweroffAt,
	"time.zone":            opTimezone,
	"restart.stale":        opRestartStale,
	"apt.clean":            opAptClean,
	"apt.autoremove":       opAutoremove,
	"docker.prune":         opPrune,
	"ssh.passwords":        opSSHPasswords,
	"ssh.rootlogin":        opSSHRoot,
	"ssh.key-add":          opKeyAdd,
	"ssh.key-remove":       opKeyRemove,
	"session.terminate":    opTerminate,
	"ufw.allow":            opUFWAllow,
	"ufw.delete":           opUFWDelete,
	"ufw.deny":             opUFWDeny,
	"ufw.enable":           opUFWEnable,
	"ufw.disable":          opUFWDisable,
	"ufw.install":          opUFWInstall,
	"sudo.passwordless":    opSudoPasswordless,
	"fail2ban.install":     opFail2banInstall,
	"apt.update":           opAptUpdate,
	"apt.upgrade":          opAptUpgrade,
	"apt.auto-on":          opAutoOn,
	"systemd.reexec":       opReexecSystemd,
	"unit.start":           unitChange("start"),
	"unit.stop":            unitChange("stop"),
	"unit.reload":          unitChange("reload"),
	"unit.enable":          unitChange("enable"),
	"unit.disable":         unitChange("disable"),
	"proc.signal":          opSignal,
	"proc.renice":          opRenice,
	"service.install":      opServiceInstall,
	"service.refresh":      opServiceRefresh,
	"service.remove":       opServiceRemove,
	"mcp.service-install":  opMCPServiceInstall,
	"mcp.service-remove":   opMCPServiceRemove,
	"system.poweroff": func(ctx context.Context, _ map[string]string) (any, error) {
		return nil, run(ctx, "systemctl", "poweroff")
	},
	"system.reboot": func(ctx context.Context, _ map[string]string) (any, error) {
		return nil, run(ctx, "systemctl", "reboot")
	},
	"time.ntp-on": func(ctx context.Context, _ map[string]string) (any, error) {
		return nil, run(ctx, "timedatectl", "set-ntp", "true")
	},
}

// ErrNoDocker is returned when Docker isn't installed.
var ErrNoDocker = errors.New("docker isn't installed")

// lookPath finds a tool, also checking the sbin directories that aren't
// always on PATH.
func lookPath(name string) (string, error) {
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	for _, dir := range []string{"/usr/sbin", "/sbin", "/usr/local/sbin"} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s isn't installed", name)
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	path, err := lookPath(name)
	if err != nil {
		return "", err
	}
	cmd := command(ctx, path, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return string(out), errors.New(msg)
		}
		return string(out), err
	}
	return string(out), nil
}

func outputBytes(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := output(ctx, name, args...)
	return []byte(out), err
}

// run runs a command that changes something. When ctx asks for progress,
// what it prints is told as it prints it.
func run(ctx context.Context, name string, args ...string) error {
	say := progressOf(ctx)
	if say == nil {
		_, err := output(ctx, name, args...)
		return err
	}
	path, err := lookPath(name)
	if err != nil {
		return err
	}
	cmd := command(ctx, path, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	var stderr strings.Builder
	lw := &lineWriter{say: say}
	cmd.Stdout = lw
	cmd.Stderr = io.MultiWriter(&stderr, lw)
	err = cmd.Run()
	lw.flush()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}

func opSSHDConfig(ctx context.Context, _ map[string]string) (any, error) {
	out, err := output(ctx, "sshd", "-T")
	if err != nil {
		return nil, err
	}
	return ParseSSHD(out), nil
}

func opFirewall(ctx context.Context, _ map[string]string) (any, error) {
	if _, err := lookPath("ufw"); err == nil {
		fw, err := ufwStatus(ctx)
		if err != nil {
			return nil, err
		}
		return fw, nil
	}
	if _, err := lookPath("nft"); err == nil {
		out, err := output(ctx, "nft", "list", "ruleset")
		if err != nil {
			return nil, err
		}
		fw := Firewall{Tool: "nftables", Active: strings.Contains(out, "hook input")}
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasSuffix(line, " accept") || strings.HasSuffix(line, " drop") || strings.HasSuffix(line, " reject") {
				fw.Rules++
			}
		}
		return fw, nil
	}
	return Firewall{}, nil
}

func opDockerList(ctx context.Context, _ map[string]string) (any, error) {
	if _, err := lookPath("docker"); err != nil {
		return nil, ErrNoDocker
	}
	// Docker itself answers fastest. Where it isn't at its usual place, the
	// docker command knows where it is.
	if out, err := inspectAll(ctx); err == nil {
		return containersIn(out)
	}
	ids, err := output(ctx, "docker", "ps", "-aq", "--no-trunc")
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(ids)
	if len(fields) == 0 {
		return []Container{}, nil
	}
	out, err := outputBytes(ctx, "docker", append([]string{"inspect", "--type", "container"}, fields...)...)
	if err != nil {
		// A container removed between the two calls makes inspect fail;
		// re-list once to catch up.
		ids, lerr := output(ctx, "docker", "ps", "-aq", "--no-trunc")
		if lerr != nil {
			return nil, lerr
		}
		fields = strings.Fields(ids)
		if len(fields) == 0 {
			return []Container{}, nil
		}
		if out, err = outputBytes(ctx, "docker", append([]string{"inspect", "--type", "container"}, fields...)...); err != nil {
			return nil, err
		}
	}
	return containersIn(out)
}

// containersIn are the containers in what inspect says, with the size of
// their logs.
func containersIn(inspected []byte) ([]Container, error) {
	list, err := ParseInspect(inspected)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []Container{}
	}
	for i := range list {
		c := &list[i]
		c.LogSize = logSize(c.LogPath)
		if c.State == "exited" {
			c.Stopped = stoppedByHand(*c)
		}
	}
	return list, nil
}

// stoppedByHand reports whether a container that ended was told to, rather
// than ending by itself. Docker keeps that in the container's folder, and
// doesn't say it otherwise. Where it can't be read, it goes by the exit code:
// 143 is only ever from being told to stop, and one that was killed or done
// and that Docker should have started again but didn't, was stopped as well.
func stoppedByHand(c Container) bool {
	if c.hosts != "" {
		var conf struct{ HasBeenManuallyStopped *bool }
		data, err := os.ReadFile(filepath.Join(filepath.Dir(c.hosts), "config.v2.json"))
		if err == nil && json.Unmarshal(data, &conf) == nil && conf.HasBeenManuallyStopped != nil {
			return *conf.HasBeenManuallyStopped
		}
	}
	again := c.Policy != "" && c.Policy != "no"
	switch c.Exit {
	case 143:
		return true
	case 137:
		return again && !c.OOM
	case 0:
		return again && c.Policy != "on-failure"
	}
	return false
}

// logSize adds up a container's log and the older files rotated from it.
func logSize(path string) uint64 {
	if path == "" {
		return 0
	}
	files, _ := filepath.Glob(path + "*")
	var n uint64
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() {
			n += uint64(info.Size())
		}
	}
	return n
}

// containerNet fills in exact network counts from each container's own
// network, which `docker stats` only gives rounded to three digits.
func containerNet(ctx context.Context, list []Stats) {
	if len(list) == 0 {
		return
	}
	names := make([]string, len(list))
	for i, s := range list {
		names[i] = s.Name
	}
	out, err := output(ctx, "docker", append([]string{"inspect", "--type", "container", "--format", "{{.Name}} {{.State.Pid}}"}, names...)...)
	if err != nil {
		return
	}
	pids := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if name, pid, ok := strings.Cut(strings.TrimSpace(line), " "); ok && pid != "0" {
			pids[strings.TrimPrefix(name, "/")] = pid
		}
	}
	hostNS, _ := os.Readlink("/proc/1/ns/net")
	for i := range list {
		pid, ok := pids[list[i].Name]
		if !ok {
			continue
		}
		list[i].readNet(pid, hostNS)
	}
}

func opDockerDF(ctx context.Context, _ map[string]string) (any, error) {
	out, err := output(ctx, "docker", "system", "df", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return ParseDF(out), nil
}

// maxLogLines caps what a log request returns.
const maxLogLines = 2000

func opDockerLogs(ctx context.Context, args map[string]string) (any, error) {
	name := args["container"]
	if !ValidContainer(name) {
		return nil, fmt.Errorf("%q isn't a container name", name)
	}
	tail, err := strconv.Atoi(args["tail"])
	if err != nil || tail <= 0 || tail > maxLogLines {
		tail = 500
	}
	path, err := lookPath("docker")
	if err != nil {
		return nil, ErrNoDocker
	}
	// Containers log to both streams; show them interleaved as written.
	out, err := command(ctx, path, "logs", "--timestamps", "--tail", strconv.Itoa(tail), "--", name).CombinedOutput()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	return string(out), nil
}

// opProject starts, stops or restarts every container in a Compose project.
func opProject(ctx context.Context, args map[string]string) (any, error) {
	project, action := args["project"], args["action"]
	if !ValidProject(project) {
		return nil, fmt.Errorf("%q isn't a project name", project)
	}
	switch action {
	case "start", "stop", "restart":
	default:
		return nil, fmt.Errorf("unknown project action %q", action)
	}
	ids, err := output(ctx, "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(ids)
	if len(fields) == 0 {
		return nil, fmt.Errorf("project %s has no containers", project)
	}
	return nil, run(ctx, "docker", append([]string{action}, fields...)...)
}

// composeArgs finds how a project was started, from its containers' labels,
// so it can be brought up again the same way.
func composeArgs(ctx context.Context, project string) ([]string, error) {
	if !ValidProject(project) {
		return nil, fmt.Errorf("%q isn't a project name", project)
	}
	out, err := output(ctx, "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+project, "--format",
		`{{.Label "com.docker.compose.project.working_dir"}}|{{.Label "com.docker.compose.project.config_files"}}|{{.Label "com.docker.compose.project.environment_file"}}`)
	if err != nil {
		return nil, err
	}
	return composeCommand(project, strings.TrimSpace(strings.Split(out, "\n")[0]))
}

// composeCommand is the start of a compose command for a project, from the
// labels of one of its containers: its folder, compose files and, when it was
// started with other ones than .env, environment files.
func composeCommand(project, labels string) ([]string, error) {
	dir, files, _ := strings.Cut(labels, "|")
	files, envs, _ := strings.Cut(files, "|")
	if dir == "" || files == "" {
		return nil, fmt.Errorf("project %s wasn't started with docker compose, so there's no compose file to use", project)
	}
	args := []string{"compose", "--project-name", project, "--project-directory", dir}
	for _, f := range strings.Split(files, ",") {
		if _, err := os.Stat(f); err != nil {
			return nil, fmt.Errorf("the compose file %s is gone", f)
		}
		args = append(args, "--file", f)
	}
	for _, f := range strings.Split(envs, ",") {
		if f == "" {
			continue
		}
		if !filepath.IsAbs(f) {
			f = filepath.Join(dir, f)
		}
		// Without it the app would come up with other settings.
		if _, err := os.Stat(f); err != nil {
			return nil, fmt.Errorf("the environment file %s is gone", f)
		}
		args = append(args, "--env-file", f)
	}
	return args, nil
}

// opComposeUpdate pulls newer images (or rebuilds) and recreates the
// project's containers. It returns the tail of compose's output.
func opComposeUpdate(ctx context.Context, args map[string]string) (any, error) {
	var steps [][]string
	switch args["mode"] {
	case "pull":
		steps = [][]string{{"pull", "--ignore-buildable"}, {"up", "--detach"}}
	case "build":
		steps = [][]string{{"build", "--pull"}, {"up", "--detach"}}
	case "recreate":
		// Same images, new containers: they pick up Docker's current
		// defaults, like the log limit.
		steps = [][]string{{"up", "--detach", "--force-recreate"}}
	default:
		return nil, fmt.Errorf("unknown update mode %q", args["mode"])
	}
	// An update can go in two stages, so each can be seen on its own:
	// fetch gets the new images, start brings the app up on them.
	switch args["stage"] {
	case "":
	case "fetch":
		if len(steps) > 1 {
			steps = steps[:1]
		}
	case "start":
		steps = steps[len(steps)-1:]
	default:
		return nil, fmt.Errorf("unknown update stage %q", args["stage"])
	}
	base, err := composeArgs(ctx, args["project"])
	if err != nil {
		return nil, err
	}
	path, err := lookPath("docker")
	if err != nil {
		return nil, ErrNoDocker
	}
	var log strings.Builder
	var lw io.Writer = &log
	if say := progressOf(ctx); say != nil {
		live := &lineWriter{say: say}
		defer live.flush()
		lw = io.MultiWriter(&log, live)
	}
	for _, step := range steps {
		cmd := command(ctx, path, append(append([]string{}, base...), step...)...)
		cmd.Stdout, cmd.Stderr = lw, lw
		err := cmd.Run()
		if err != nil {
			return nil, fmt.Errorf("%s failed: %s", strings.Join(step, " "), lastLines(log.String(), 3))
		}
	}
	return lastLines(log.String(), 1), nil
}

// opPreflight checks whether there's room to pull or rebuild a project's
// images before trying. It compares free space where Docker keeps its data
// with the size of the images the project uses now, since new versions
// are usually about the same size.
func opPreflight(ctx context.Context, args map[string]string) (any, error) {
	project := args["project"]
	if !ValidProject(project) {
		return nil, fmt.Errorf("%q isn't a project name", project)
	}
	root, err := output(ctx, "docker", "info", "--format", "{{.DockerRootDir}}")
	if err != nil {
		return nil, err
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(strings.TrimSpace(root), &fs); err != nil {
		return nil, err
	}
	p := Preflight{Free: fs.Bavail * uint64(fs.Bsize)}
	for _, id := range strings.Fields(args["images"]) {
		if !imageIDRe.MatchString(id) {
			return nil, fmt.Errorf("%q isn't an image", id)
		}
		if _, err := output(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", id); err != nil {
			p.Missing = append(p.Missing, id)
		}
	}

	images, err := output(ctx, "docker", "ps", "-a", "--filter", "label=com.docker.compose.project="+project, "--format", "{{.Image}}")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var uniq []string
	for _, img := range strings.Fields(images) {
		if !seen[img] {
			seen[img] = true
			uniq = append(uniq, img)
		}
	}
	if len(uniq) > 0 {
		if sizes, err := output(ctx, "docker", append([]string{"image", "inspect", "--format", "{{.Size}}"}, uniq...)...); err == nil {
			for _, line := range strings.Fields(sizes) {
				n, _ := strconv.ParseUint(line, 10, 64)
				p.Images += n
			}
		}
	}
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if v, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
				kb, _ := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), " kB"), 10, 64)
				p.MemAvailable = kb * 1024
			}
		}
	}
	return p, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, " · "))
}

// opDockerUnused lists the images no container uses, running or stopped:
// what `docker system df` counts as reclaimable.
func opDockerUnused(ctx context.Context, _ map[string]string) (any, error) {
	out, err := output(ctx, "docker", "system", "df", "--verbose", "--format", "{{json .Images}}")
	if err != nil {
		return nil, err
	}
	return ParseUnused(out), nil
}

// opPrune frees Docker disk space. "safe" removes leftover image layers and
// build cache, which nothing can use again; "unused" also removes every
// image no container uses; "all" removes stopped containers and unused
// networks first, and so their images too. Volumes are never touched.
func opPrune(ctx context.Context, args map[string]string) (any, error) {
	var steps [][]string
	switch args["mode"] {
	case "safe":
		steps = [][]string{{"image", "prune", "--force"}, {"builder", "prune", "--force"}}
	case "unused":
		steps = [][]string{{"image", "prune", "--all", "--force"}, {"builder", "prune", "--force"}}
	case "all":
		steps = [][]string{{"system", "prune", "--all", "--force"}, {"builder", "prune", "--all", "--force"}}
	default:
		return nil, fmt.Errorf("unknown prune mode %q", args["mode"])
	}
	var total uint64
	for _, step := range steps {
		out, err := output(ctx, "docker", step...)
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(out, "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Total reclaimed space:"); ok {
				total += ParseSize(v)
			} else if v, ok := strings.CutPrefix(strings.TrimSpace(line), "Total:"); ok {
				total += ParseSize(v)
			}
		}
	}
	return total, nil
}

func containerOp(verb string) func(context.Context, map[string]string) (any, error) {
	return func(ctx context.Context, args map[string]string) (any, error) {
		name := args["container"]
		if !ValidContainer(name) {
			return nil, fmt.Errorf("%q isn't a container name", name)
		}
		return nil, run(ctx, "docker", verb, "--", name)
	}
}

// Known reports whether the helper has an operation.
func Known(op string) bool {
	_, ok := ops[op]
	return ok
}

var (
	imageRefRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/:-]{0,254}$`)
	imageIDRe  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// opComposeRollback puts a project back on the images it ran before an
// update: each tag goes back to the exact image it named then, which an
// update leaves on the server, and the project comes up on them. images
// is "ref=id" pairs, separated by spaces.
func opComposeRollback(ctx context.Context, args map[string]string) (any, error) {
	pairs := strings.Fields(args["images"])
	if len(pairs) == 0 {
		return nil, errors.New("there's no image to go back to")
	}
	type tag struct{ ref, id string }
	var tags []tag
	for _, p := range pairs {
		ref, id, ok := strings.Cut(p, "=")
		if !ok || !imageRefRe.MatchString(ref) || !imageIDRe.MatchString(id) {
			return nil, fmt.Errorf("%q isn't an image and the one it was", p)
		}
		tags = append(tags, tag{ref, id})
	}
	base, err := composeArgs(ctx, args["project"])
	if err != nil {
		return nil, err
	}
	for _, tg := range tags {
		if _, err := output(ctx, "docker", "image", "inspect", "--format", "{{.Id}}", tg.id); err != nil {
			return nil, fmt.Errorf("the image %s had before isn't on the server any more", tg.ref)
		}
	}
	for _, tg := range tags {
		if err := run(ctx, "docker", "tag", tg.id, tg.ref); err != nil {
			return nil, err
		}
	}
	return nil, run(ctx, "docker", append(append([]string{}, base...), "up", "--detach")...)
}
