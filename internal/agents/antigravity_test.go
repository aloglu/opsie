package agents

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestReadAntigravity(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 9, 16, 0, 0, 0, time.UTC)
	stamp := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	planner := func(at, model string, in, cached, out int) string {
		return fmt.Sprintf(`{"step_index":1,"source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","created_at":%q,"model":%q,"input_tokens":%d,"cache_read_tokens":%d,"output_tokens":%d,"content":"ok"}`+"\n",
			at, model, in, cached, out)
	}

	// CLI transcript with today + 2 days ago + too old + user input noise.
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli", "brain", "conv-1", ".system_generated", "logs")
	write(t, filepath.Join(cliDir, "transcript.jsonl"),
		`{"step_index":0,"type":"USER_INPUT","created_at":"`+stamp(-time.Hour)+`","content":"PLANNER_RESPONSE mentioned in prompt"}`+"\n"+
			planner(stamp(-time.Hour), "gemini-4-neon-high", 1000, 5000, 200)+
			planner(stamp(-50*time.Hour), "gemini-4-carbon", 500, 1000, 100)+
			planner(stamp(-30*24*time.Hour), "gemini-4-neon-high", 99999, 99999, 99999))
	// transcript_full.jsonl must be ignored so tokens aren't double-counted.
	write(t, filepath.Join(cliDir, "transcript_full.jsonl"),
		planner(stamp(-time.Hour), "gemini-4-neon-high", 1000, 5000, 200))

	// T3 Code Antigravity ACP transcript.
	t3Dir := filepath.Join(home, ".t3", "userdata", "providers", "antigravity", "abc123", "antigravity-acp", "brain", "conv-2", ".system_generated", "logs")
	write(t, filepath.Join(t3Dir, "transcript.jsonl"),
		planner(stamp(-10*time.Minute), "gemini-4-neon-medium", 300, 700, 50))

	list := Read(home, now)
	if len(list) != 1 {
		t.Fatalf("found %d agents: %+v", len(list), list)
	}
	a := list[0]
	if a.ID != "antigravity" || a.Name != "Antigravity" {
		t.Fatalf("unexpected identity: %+v", a)
	}
	if a.Today.Input != 1300 || a.Today.CacheRead != 5700 || a.Today.Output != 250 {
		t.Errorf("today tokens: %+v", a.Today)
	}
	if a.Week.Input != 1800 || a.Week.CacheRead != 6700 || a.Week.Output != 350 {
		t.Errorf("week tokens: %+v", a.Week)
	}
	if a.SessionsToday != 2 || a.SessionsWeek != 2 {
		t.Errorf("sessions: today=%d week=%d", a.SessionsToday, a.SessionsWeek)
	}
	if a.Model != "gemini-4-neon-medium" {
		t.Errorf("last model = %q", a.Model)
	}
	if a.Daily[Days-1] != a.Today.Total() || a.Daily[Days-3] != 1600 {
		t.Errorf("daily = %v", a.Daily)
	}
	if a.Models["gemini-4-neon-high"] != 6200 || a.Models["gemini-4-carbon"] != 1600 || a.Models["gemini-4-neon-medium"] != 1050 {
		t.Errorf("models = %v", a.Models)
	}
	if a.LogSource != "~/.gemini/antigravity-cli and ~/.t3/userdata/providers/antigravity" {
		t.Errorf("log source = %q", a.LogSource)
	}
}

func TestParseAntigravityLimits(t *testing.T) {
	now := time.Date(2026, 12, 9, 16, 0, 0, 0, time.UTC)
	body := []byte(`{
		"status": "SUCCESS",
		"command": {
			"name": "usage",
			"data": {
				"groups": [
					{
						"name": "Gemini Models",
						"buckets": [
							{"id": "gemini-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 0.52, "reset_time": "2026-12-13T13:29:53Z"},
							{"id": "gemini-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 0.97, "reset_time": "2026-12-09T19:20:40Z"}
						]
					},
					{
						"name": "Claude and GPT models",
						"buckets": [
							{"id": "3p-weekly", "name": "Weekly Limit Remaining", "window": "weekly", "remaining_fraction": 1},
							{"id": "3p-5h", "name": "Five Hour Limit Remaining", "window": "5h", "remaining_fraction": 0.4, "reset_time": "2026-12-09T15:00:00Z"}
						]
					}
				]
			}
		}
	}`)

	limits, err := parseAntigravityLimits(body, now)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(limits) != 4 {
		t.Fatalf("got %d limits: %+v", len(limits), limits)
	}
	// 5h should be sorted before weekly within each group.
	if limits[0].Name != "Gemini, 5h" || math.Abs(limits[0].Used-3) > 0.01 || limits[0].Resets.IsZero() {
		t.Errorf("limits[0] = %+v", limits[0])
	}
	if limits[1].Name != "Gemini, Week" || math.Abs(limits[1].Used-48) > 0.01 || limits[1].Resets.IsZero() {
		t.Errorf("limits[1] = %+v", limits[1])
	}
	// Expired reset_time resets used to 0 and clears Resets.
	if limits[2].Name != "Claude/GPT, 5h" || limits[2].Used != 0 || !limits[2].Resets.IsZero() {
		t.Errorf("limits[2] = %+v", limits[2])
	}
	if limits[3].Name != "Claude/GPT, Week" || limits[3].Used != 0 || !limits[3].Resets.IsZero() {
		t.Errorf("limits[3] = %+v", limits[3])
	}

	if _, err := parseAntigravityLimits([]byte(`not json`), now); err == nil {
		t.Error("expected error on invalid JSON")
	}
	if _, err := parseAntigravityLimits([]byte(`{"status":"SUCCESS"}`), now); err == nil {
		t.Error("expected error when no limits present")
	}
}
