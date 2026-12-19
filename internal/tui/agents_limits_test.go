package tui

import (
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/agents"
	"github.com/aloglu/opsie/internal/design"
)

// Limits have a row for each agent, with the five hours and the week beside
// each other, and one more for models that have limits of their own.
func TestLimitsTable(t *testing.T) {
	m := testModel(t)
	week := m.now.Add(90 * time.Hour)
	list := []agents.Agent{
		{ID: "codex", Name: "Codex", LimitsAt: m.now.Add(-2 * time.Hour), Limits: []agents.Window{{Name: "Week", Used: 93, Resets: week}}},
		{ID: "claude", Name: "Claude Code", LimitsAt: m.now, Limits: []agents.Window{{Name: "5 hours", Used: 42, Resets: m.now.Add(3 * time.Hour)}, {Name: "Week", Used: 76, Resets: week}, {Name: "Week, Opus", Used: 12, Resets: week}}},
		{ID: "antigravity", Name: "Antigravity", LimitsAt: m.now, Limits: []agents.Window{{Name: "Gemini, 5h", Used: 3}, {Name: "Gemini, Week", Used: 48, Resets: week}}},
	}
	m.env.Config.Agents.ClaudeLimits = true
	got := m.limitsTable(list)
	if len(got.Cols) != 2 || got.Cols[0] != "5 hours" || got.Cols[1] != "Week" {
		t.Fatalf("the columns are %q", got.Cols)
	}
	want := []struct {
		id, name, hours, week string
		level                 design.Level
	}{
		{"agent:codex", "Codex", "", "93%", design.Bad},
		{"agent:claude", "Claude Code", "42%", "76%", design.Warn},
		{"agent:claude:1", "Claude Code, Opus", "", "12%", design.Calm},
		{"agent:antigravity", "Antigravity, Gemini", "3%", "48%", design.Calm},
	}
	if len(got.Rows) != len(want) {
		t.Fatalf("%d rows: %+v", len(got.Rows), got.Rows)
	}
	for i, w := range want {
		if r := got.Rows[i]; r.ID != w.id || r.Name != w.name || r.Limits[0].Value != w.hours || r.Limits[1].Value != w.week || r.Limits[1].Level != w.level {
			t.Errorf("row %d is %+v, want %+v", i, r, w)
		}
	}
	if got.Rows[0].Sub != "as of 2h 0m ago" || got.Rows[1].Sub != "" || got.Rows[1].Limits[0].Till != "in 3h 0m" {
		t.Errorf("the times are %q, %q, %q", got.Rows[0].Sub, got.Rows[1].Sub, got.Rows[1].Limits[0].Till)
	}
}
