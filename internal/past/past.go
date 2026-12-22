// Package past reads what the server itself keeps of what happened to it:
// when it started, and which packages were installed. Neither needs root.
package past

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Boot is a start of the server.
type Boot struct {
	At time.Time
	// Off is how long it was off before that, or 0 if that isn't known.
	Off time.Duration
}

// Boots are the server's starts that the system's log still knows, oldest
// first. Without them there's an error, and the caller has the last one.
func Boots(ctx context.Context) ([]Boot, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl", "--list-boots", "--output", "json", "--no-pager", "--quiet").Output()
	if err != nil {
		return nil, err
	}
	return parseBoots(out)
}

func parseBoots(out []byte) ([]Boot, error) {
	var list []struct {
		First int64 `json:"first_entry"`
		Last  int64 `json:"last_entry"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, err
	}
	boots := make([]Boot, 0, len(list))
	for i, b := range list {
		boot := Boot{At: time.UnixMicro(b.First)}
		if i > 0 {
			boot.Off = max(boot.At.Sub(time.UnixMicro(list[i-1].Last)), 0)
		}
		boots = append(boots, boot)
	}
	return boots, nil
}

// Install is one run of apt that changed something.
type Install struct {
	At, End time.Time
	// Command is what was typed, or what ran it.
	Command string
	// Each is the names of packages, those only pulled in left out.
	Installed, Updated, Removed []string
}

// aptHistory is where apt writes down what it did.
const aptHistory = "/var/log/apt/history.log"

// Installs are what apt did since a time, oldest first. The file starts over
// each month, so what's before that isn't here.
func Installs(since time.Time) []Install { return readInstalls(aptHistory, since) }

func readInstalls(path string, since time.Time) []Install {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []Install
	for _, part := range strings.Split(string(data), "\n\n") {
		var in Install
		for _, line := range strings.Split(part, "\n") {
			key, value, _ := strings.Cut(line, ": ")
			switch key {
			case "Start-Date":
				in.At = aptTime(value)
			case "End-Date":
				in.End = aptTime(value)
			case "Commandline":
				in.Command = value
			case "Install":
				in.Installed = packages(value)
			case "Upgrade", "Downgrade", "Reinstall":
				in.Updated = append(in.Updated, packages(value)...)
			case "Remove", "Purge":
				in.Removed = append(in.Removed, packages(value)...)
			}
		}
		if !in.At.Before(since) && len(in.Installed)+len(in.Updated)+len(in.Removed) > 0 {
			if in.End.IsZero() {
				in.End = in.At
			}
			out = append(out, in)
		}
	}
	return out
}

func aptTime(s string) time.Time {
	t, _ := time.ParseInLocation("2006-01-02 15:04:05", strings.Join(strings.Fields(s), " "), time.Local)
	return t
}

// packages are the names in a line like "curl:amd64 (8.1, 8.2), libc6:amd64
// (2.41, automatic)".
func packages(s string) []string {
	var out []string
	for _, p := range strings.Split(s, "), ") {
		name, about, _ := strings.Cut(p, " (")
		name, _, _ = strings.Cut(name, ":")
		if name = strings.TrimSpace(name); name == "" || strings.HasSuffix(strings.TrimSuffix(about, ")"), ", automatic") || slices.Contains(out, name) {
			continue
		}
		out = append(out, name)
	}
	return out
}
