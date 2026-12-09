package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// --- Antigravity ---

// antigravityDirs returns the Antigravity data directories present under home:
// the CLI (~/.gemini/antigravity-cli), IDE/App (~/.gemini/antigravity), and
// T3 Code's Antigravity ACP provider (~/.t3/userdata/providers/antigravity/*/antigravity-acp).
func antigravityDirs(home string) []string {
	var dirs []string
	for _, rel := range []string{
		filepath.Join(".gemini", "antigravity-cli"),
		filepath.Join(".gemini", "antigravity"),
	} {
		if d := filepath.Join(home, rel); isDir(d) {
			dirs = append(dirs, d)
		}
	}
	t3Pattern := filepath.Join(home, ".t3", "userdata", "providers", "antigravity", "*", "antigravity-acp")
	if matches, err := filepath.Glob(t3Pattern); err == nil {
		sort.Strings(matches)
		for _, d := range matches {
			if isDir(d) {
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

// antigravityLogSource formats the discovered Antigravity roots for display.
func antigravityLogSource(home string, dirs []string) string {
	var labels []string
	seen := map[string]bool{}
	t3Prefix := filepath.Join(home, ".t3", "userdata", "providers", "antigravity") + string(filepath.Separator)
	for _, d := range dirs {
		var label string
		switch {
		case strings.HasPrefix(d, t3Prefix):
			label = "~/.t3/userdata/providers/antigravity"
		case strings.HasPrefix(d, home+string(filepath.Separator)):
			label = "~/" + filepath.ToSlash(strings.TrimPrefix(d, home+string(filepath.Separator)))
		default:
			label = d
		}
		if !seen[label] {
			seen[label] = true
			labels = append(labels, label)
		}
	}
	return strings.Join(labels, " and ")
}

// recentTranscripts lists Antigravity transcript.jsonl files under dir changed
// in the last Days days. It intentionally skips transcript_full.jsonl so each
// conversation is only counted once.
func recentTranscripts(dir string, now time.Time) []string {
	var files []string
	cutoff := now.Add(-(Days + 1) * 24 * time.Hour)
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "transcript.jsonl" {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(cutoff) {
			files = append(files, path)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

func readAntigravity(home string, dirs []string, now time.Time) Agent {
	a := Agent{
		ID:        "antigravity",
		Name:      "Antigravity",
		Models:    map[string]uint64{},
		LogSource: antigravityLogSource(home, dirs),
	}
	sessToday, sessWeek := 0, 0
	for _, dir := range dirs {
		for _, path := range recentTranscripts(filepath.Join(dir, "brain"), now) {
			today, week := false, false
			eachLine(path, func(line []byte) {
				// Only PLANNER_RESPONSE entries carry model token counts.
				if !bytes.Contains(line, []byte(`"PLANNER_RESPONSE"`)) {
					return
				}
				var row struct {
					Type             string    `json:"type"`
					CreatedAt        time.Time `json:"created_at"`
					Model            string    `json:"model"`
					InputTokens      uint64    `json:"input_tokens"`
					OutputTokens     uint64    `json:"output_tokens"`
					CacheReadTokens  uint64    `json:"cache_read_tokens"`
					CacheWriteTokens uint64    `json:"cache_write_tokens"`
				}
				if json.Unmarshal(line, &row) != nil || row.Type != "PLANNER_RESPONSE" {
					return
				}
				day := dayIndex(row.CreatedAt, now)
				if day < 0 {
					return
				}
				tok := Tokens{
					Input:      row.InputTokens,
					Output:     row.OutputTokens,
					CacheRead:  row.CacheReadTokens,
					CacheWrite: row.CacheWriteTokens,
				}
				if tok.Total() == 0 {
					return
				}
				a.Week.add(tok)
				a.Daily[day] += tok.Total()
				if row.Model != "" {
					a.Models[row.Model] += tok.Total()
				}
				week = true
				if day == Days-1 {
					a.Today.add(tok)
					today = true
				}
				if row.CreatedAt.After(a.LastActive) {
					a.LastActive = row.CreatedAt
					if row.Model != "" {
						a.Model = row.Model
					}
				}
			})
			if today {
				sessToday++
			}
			if week {
				sessWeek++
			}
		}
	}
	a.SessionsToday, a.SessionsWeek = sessToday, sessWeek
	return a
}

// findAgy returns the path to the agy CLI binary, checking PATH and
// ~/.local/bin/agy.
func findAgy(home string) (string, error) {
	if p, err := exec.LookPath("agy"); err == nil {
		return p, nil
	}
	if home != "" {
		p := filepath.Join(home, ".local", "bin", "agy")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("agy CLI wasn't found")
}

// AntigravityLimits runs `agy usage --json` and `agy --version` to get
// Antigravity's current quota windows and CLI version. Unlike Claude Code,
// opsie doesn't read Antigravity's OAuth token itself; it asks the agy CLI.
func AntigravityLimits(ctx context.Context, home string, now time.Time) (limits []Window, version string, err error) {
	bin, err := findAgy(home)
	if err != nil {
		return nil, "", err
	}
	var (
		usageOut []byte
		usageErr error
		verOut   []byte
		wg       sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		usageOut, usageErr = exec.CommandContext(ctx, bin, "usage", "--json").Output()
	}()
	go func() {
		defer wg.Done()
		verOut, _ = exec.CommandContext(ctx, bin, "--version").Output()
	}()
	wg.Wait()

	version = strings.TrimSpace(string(verOut))
	if usageErr != nil {
		return nil, version, errors.New("agy usage didn't answer")
	}
	limits, err = parseAntigravityLimits(usageOut, now)
	return limits, version, err
}

func parseAntigravityLimits(body []byte, now time.Time) ([]Window, error) {
	var resp struct {
		Status  string `json:"status"`
		Command struct {
			Data struct {
				Groups []struct {
					Name    string `json:"name"`
					Buckets []struct {
						ID                string  `json:"id"`
						Name              string  `json:"name"`
						Window            string  `json:"window"`
						RemainingFraction float64 `json:"remaining_fraction"`
						ResetTime         string  `json:"reset_time"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return nil, errors.New("agy usage's answer wasn't what was expected")
	}
	var out []Window
	for _, g := range resp.Command.Data.Groups {
		group := shortAntigravityGroup(g.Name)
		// Put shorter windows (5h) before weekly, matching Claude and Codex.
		buckets := append([]struct {
			ID                string  `json:"id"`
			Name              string  `json:"name"`
			Window            string  `json:"window"`
			RemainingFraction float64 `json:"remaining_fraction"`
			ResetTime         string  `json:"reset_time"`
		}(nil), g.Buckets...)
		sort.SliceStable(buckets, func(i, j int) bool {
			return antigravityWindowRank(buckets[i].Window) < antigravityWindowRank(buckets[j].Window)
		})
		for _, b := range buckets {
			wLabel := shortAntigravityWindow(b.Window, b.Name)
			name := wLabel
			if group != "" {
				name = group + ", " + wLabel
			}
			used := min(max((1-b.RemainingFraction)*100, 0), 100)
			win := Window{Name: name, Used: used}
			if b.ResetTime != "" {
				if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil {
					if t.Before(now) {
						win.Used = 0
					} else {
						win.Resets = t
					}
				}
			}
			out = append(out, win)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("agy usage's answer had no limits in it")
	}
	return out, nil
}

func shortAntigravityGroup(name string) string {
	switch {
	case strings.EqualFold(name, "Gemini Models"):
		return "Gemini"
	case strings.EqualFold(name, "Claude and GPT models"):
		return "Claude/GPT"
	}
	name = strings.TrimSuffix(name, " Models")
	name = strings.TrimSuffix(name, " models")
	return strings.TrimSpace(name)
}

func shortAntigravityWindow(window, fallback string) string {
	switch strings.ToLower(window) {
	case "5h":
		return "5h"
	case "weekly":
		return "Week"
	case "":
		return fallback
	default:
		return window
	}
}

func antigravityWindowRank(window string) int {
	switch strings.ToLower(window) {
	case "5h":
		return 0
	case "weekly":
		return 1
	default:
		return 2
	}
}
