package priv

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// portLineRe is a short-syntax port in a compose file, like
// `- "8080:80"`, `- 0.0.0.0:5432:5432` or `- '27015:27015/udp'`.
var portLineRe = regexp.MustCompile(`^(\s*-\s*)(["']?)((?:[0-9.]+|\[[0-9a-fA-F:]+\]|::):)?([0-9]+)(:[0-9]+(?:-[0-9]+)?)(/(?:tcp|udp))?(["']?)(\s*(?:#.*)?)$`)

// BindLocal rewrites the line in a compose file that publishes port, so it
// listens on 127.0.0.1 only. It reports how many lines matched; only
// exactly one is changed.
func BindLocal(text, port, proto string) (string, int) {
	lines := strings.Split(text, "\n")
	at := -1
	n := 0
	for i, l := range lines {
		m := portLineRe.FindStringSubmatch(l)
		if m == nil || m[4] != port || m[2] != m[7] {
			continue
		}
		p := strings.TrimPrefix(m[6], "/")
		if p == "" {
			p = "tcp"
		}
		if p != proto {
			continue
		}
		n++
		at = i
	}
	if n != 1 {
		return text, n
	}
	m := portLineRe.FindStringSubmatch(lines[at])
	lines[at] = m[1] + m[2] + "127.0.0.1:" + m[4] + m[5] + m[6] + m[7] + m[8]
	return strings.Join(lines, "\n"), 1
}

// opBindLocal publishes a project's port on 127.0.0.1 only, by editing its
// compose file and recreating what changed.
func opBindLocal(ctx context.Context, args map[string]string) (any, error) {
	port, proto := args["port"], args["proto"]
	if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 || (proto != "tcp" && proto != "udp") {
		return nil, fmt.Errorf("%q/%q isn't a port", port, proto)
	}
	base, err := composeArgs(ctx, args["project"])
	if err != nil {
		return nil, err
	}
	var files []string
	for i := 0; i+1 < len(base); i++ {
		if base[i] == "--file" {
			files = append(files, base[i+1])
		}
	}
	file, text, total := "", "", 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		out, n := BindLocal(string(data), port, proto)
		total += n
		if n == 1 {
			file, text = f, out
		}
	}
	switch {
	case total == 0:
		return nil, fmt.Errorf("couldn't find port %s/%s written as a simple \"%s:…\" line in the compose file (it may come from a variable or the long form); change it by hand to \"127.0.0.1:%s:…\"", port, proto, port, port)
	case total > 1:
		return nil, fmt.Errorf("port %s/%s is in the compose files more than once; change the right one by hand to \"127.0.0.1:%s:…\"", port, proto, port)
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	old, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	keep := file + ".before-opsie-" + time.Now().Format("20060102-150405")
	if err := writeLike(keep, old, info); err != nil {
		return nil, err
	}
	if err := writeLike(file, []byte(text), info); err != nil {
		return nil, err
	}
	docker, err := lookPath("docker")
	if err != nil {
		return nil, ErrNoDocker
	}
	if out, err := exec.CommandContext(ctx, docker, append(base, "up", "--detach")...).CombinedOutput(); err != nil {
		// Put the file back the way it was, and the app with it.
		// Use a fresh context so rollback still runs if ctx was cancelled/timed out.
		_ = writeLike(file, old, info)
		_ = os.Remove(keep)
		recCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_ = exec.CommandContext(recCtx, docker, append(base, "up", "--detach")...).Run()
		cancel()
		return nil, fmt.Errorf("compose up failed, so the file is back as it was: %s", lastLines(string(out), 2))
	}
	return keep, nil
}

// writeLike writes data to path with the mode and owner of info.
func writeLike(path string, data []byte, info os.FileInfo) error {
	uid, gid := -1, -1
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		uid, gid = int(st.Uid), int(st.Gid)
	}
	return writeFileAtomicOwned(path, data, info.Mode().Perm(), uid, gid)
}

// AddMount adds a read-only bind mount "- <dir>:<dir>:ro" to service under
// services: in a Docker Compose YAML file. It returns (updated, changed, err).
// If the mount is already present, changed is false and err is nil.
func AddMount(text, service, dir string) (string, bool, error) {
	if service == "" || strings.ContainsAny(service, " \t\r\n:") {
		return text, false, fmt.Errorf("invalid service name %q", service)
	}
	lines := strings.Split(text, "\n")
	indentOf := func(s string) int {
		n := 0
		for n < len(s) && s[n] == ' ' {
			n++
		}
		return n
	}
	isBlankOrComment := func(s string) bool {
		t := strings.TrimSpace(s)
		return t == "" || strings.HasPrefix(t, "#")
	}

	stripComment := func(s string) string {
		if i := strings.IndexByte(s, '#'); i >= 0 {
			s = s[:i]
		}
		return strings.TrimSpace(s)
	}

	// Find `services:` top-level block.
	servicesIdx := -1
	servicesIndent := 0
	for i, l := range lines {
		if isBlankOrComment(l) {
			continue
		}
		if stripComment(l) == "services:" {
			servicesIdx = i
			servicesIndent = indentOf(l)
			break
		}
	}
	if servicesIdx < 0 {
		return text, false, fmt.Errorf("couldn't find a services: section in the compose file")
	}

	// Find `<service>:` inside `services:`.
	svcIdx := -1
	svcIndent := -1
	svcEnd := len(lines)
	for i := servicesIdx + 1; i < len(lines); i++ {
		if isBlankOrComment(lines[i]) {
			continue
		}
		ind := indentOf(lines[i])
		if ind <= servicesIndent {
			if svcIdx >= 0 {
				svcEnd = i
			}
			break
		}
		if svcIdx < 0 {
			if stripComment(lines[i]) == service+":" {
				svcIdx = i
				svcIndent = ind
			}
		} else if ind <= svcIndent {
			svcEnd = i
			break
		}
	}
	if svcIdx < 0 {
		return text, false, fmt.Errorf("couldn't find service %q in the compose file", service)
	}

	// Scan the service block for `volumes:` (or `volumes: []`) and determine key indentation.
	keyIndent := -1
	volIdx := -1
	volIndent := -1
	volEmptyInline := false
	volEnd := svcEnd
	for i := svcIdx + 1; i < svcEnd; i++ {
		if isBlankOrComment(lines[i]) {
			continue
		}
		ind := indentOf(lines[i])
		if ind > svcIndent {
			if keyIndent < 0 {
				keyIndent = ind
			}
			keyLine := stripComment(lines[i])
			if volIdx < 0 && ind == keyIndent && (keyLine == "volumes:" || keyLine == "volumes: []") {
				volIdx = i
				volIndent = ind
				volEmptyInline = keyLine == "volumes: []"
			} else if volIdx >= 0 && ind <= volIndent {
				volEnd = i
				break
			}
		}
	}
	if keyIndent < 0 {
		keyIndent = svcIndent + 2
	}

	mountSpec := dir + ":" + dir + ":ro"
	if volIdx >= 0 {
		if volEmptyInline {
			lines[volIdx] = strings.Repeat(" ", volIndent) + "volumes:"
			newLine := strings.Repeat(" ", volIndent+2) + "- " + mountSpec
			out := make([]string, 0, len(lines)+1)
			out = append(out, lines[:volIdx+1]...)
			out = append(out, newLine)
			out = append(out, lines[volIdx+1:]...)
			return strings.Join(out, "\n"), true, nil
		}
		itemIndent := keyIndent + 2
		for i := volIdx + 1; i < volEnd; i++ {
			if isBlankOrComment(lines[i]) {
				continue
			}
			trimmed := strings.TrimSpace(lines[i])
			if strings.HasPrefix(trimmed, "-") {
				itemIndent = indentOf(lines[i])
				val := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
				val = strings.Trim(val, `"'`)
				if val == mountSpec || val == dir+":"+dir || strings.HasPrefix(val, dir+":"+dir+":") {
					return text, false, nil
				}
			}
		}
		insertAt := volEnd
		for insertAt > volIdx+1 && strings.TrimSpace(lines[insertAt-1]) == "" {
			insertAt--
		}
		newLine := strings.Repeat(" ", itemIndent) + "- " + mountSpec
		out := make([]string, 0, len(lines)+1)
		out = append(out, lines[:insertAt]...)
		out = append(out, newLine)
		out = append(out, lines[insertAt:]...)
		return strings.Join(out, "\n"), true, nil
	}

	// No volumes: key yet — append one at the end of the service block
	// (before trailing blank lines).
	insertAt := svcEnd
	for insertAt > svcIdx+1 && strings.TrimSpace(lines[insertAt-1]) == "" {
		insertAt--
	}
	volHeader := strings.Repeat(" ", keyIndent) + "volumes:"
	volItem := strings.Repeat(" ", keyIndent+2) + "- " + mountSpec
	out := make([]string, 0, len(lines)+2)
	out = append(out, lines[:insertAt]...)
	out = append(out, volHeader, volItem)
	out = append(out, lines[insertAt:]...)
	return strings.Join(out, "\n"), true, nil
}

// opComposeMount adds a read-only bind mount for dir (under /run/) to a
// compose service and recreates it.
func opComposeMount(ctx context.Context, args map[string]string) (any, error) {
	project := strings.TrimSpace(args["project"])
	service := strings.TrimSpace(args["service"])
	dir := filepath.Clean(strings.TrimSpace(args["dir"]))
	if !filepath.IsAbs(dir) || !strings.HasPrefix(dir, "/run/") || dir == "/run" || strings.ContainsAny(dir, " \t\r\n\"':") {
		return nil, fmt.Errorf("%q isn't a valid /run/ socket directory", args["dir"])
	}
	base, err := composeArgs(ctx, project)
	if err != nil {
		return nil, err
	}
	var files []string
	for i := 0; i+1 < len(base); i++ {
		if base[i] == "--file" {
			files = append(files, base[i+1])
		}
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("couldn't find compose file for %s", project)
	}
	file, text, changed := "", "", false
	var lastErr error
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		out, ch, err := AddMount(string(data), service, dir)
		if err != nil {
			lastErr = err
			continue
		}
		file, text, changed = f, out, ch
		break
	}
	if file == "" {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("couldn't update compose file for %s", project)
	}
	docker, err := lookPath("docker")
	if err != nil {
		return nil, ErrNoDocker
	}
	if !changed {
		// Already in compose.yaml; still recreate so the running container picks it up.
		if out, err := exec.CommandContext(ctx, docker, append(base, "up", "--detach")...).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("compose up failed: %s", lastLines(string(out), 2))
		}
		return "recreated", nil
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	old, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	keep := file + ".before-opsie-" + time.Now().Format("20060102-150405")
	if err := writeLike(keep, old, info); err != nil {
		return nil, err
	}
	if err := writeLike(file, []byte(text), info); err != nil {
		return nil, err
	}
	if out, err := exec.CommandContext(ctx, docker, append(base, "up", "--detach")...).CombinedOutput(); err != nil {
		_ = writeLike(file, old, info)
		_ = os.Remove(keep)
		recCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		_ = exec.CommandContext(recCtx, docker, append(base, "up", "--detach")...).Run()
		cancel()
		return nil, fmt.Errorf("compose up failed, so the file is back as it was: %s", lastLines(string(out), 2))
	}
	return keep, nil
}
