package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// Reading on from where the last reading stopped finds what reading all of
// it again would, also from what the launch before kept.
func TestReaderGoesOn(t *testing.T) {
	home := t.TempDir()
	now := time.Now().UTC()
	log := filepath.Join(home, ".claude", "projects", "-srv", "s1.jsonl")
	codex := filepath.Join(home, ".codex", "sessions", "r.jsonl")
	keep := filepath.Join(t.TempDir(), "agents.cache")
	answer := func(id string, in int) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"r","sessionId":"s1","message":{"id":%q,"model":"m","usage":{"input_tokens":%d}}}`, now.Add(-time.Minute).Format(time.RFC3339), id, in)
	}
	count := func(in int) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%d}}}}`+"\n", now.Add(-time.Minute).Format(time.RFC3339), in)
	}
	add := func(path, text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
	}
	write(t, log, answer("a", 10)+"\n")
	write(t, codex, count(100))
	r := NewReader(keep)
	check := func(step string, claude, gpt uint64) {
		t.Helper()
		got := r.Read(home, now)
		if got[0].Week.Input != claude || got[1].Week.Input != gpt {
			t.Errorf("%s: %d and %d, not %d and %d", step, got[0].Week.Input, got[1].Week.Input, claude, gpt)
		}
		if all := NewReader("").Read(home, now); !reflect.DeepEqual(got, all) {
			t.Errorf("%s: reading it all gives %+v, not %+v", step, all, got)
		}
	}
	check("first", 10, 100)
	check("nothing new", 10, 100)
	// Codex counts up, so the last count has to be remembered.
	add(codex, count(130))
	add(log, answer("b", 5)+"\n"+answer("b", 5)+"\n")
	check("added", 15, 130)
	// A line that's only half written counts once it's whole.
	half := answer("c", 7)
	add(log, half[:40])
	check("half a line", 15, 130)
	r = NewReader(keep)
	add(log, half[40:])
	check("the next launch", 22, 130)
	add(log, "\n"+answer("d", 1)+"\n")
	check("and on", 23, 130)
	// A file written anew is read anew.
	write(t, log, answer("e", 2)+"\n")
	check("written anew", 2, 130)
	if info, err := os.Stat(keep); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("what's kept: %v %v", info, err)
	}
	// What can't be read back is no loss.
	write(t, keep, "nonsense")
	r = NewReader(keep)
	check("nonsense kept", 2, 130)
}
