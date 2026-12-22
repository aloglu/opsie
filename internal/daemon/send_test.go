package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/watch"
)

// post stands in for the services alerts go to.
type post struct {
	mu     sync.Mutex
	broken map[string]bool
	got    map[string][]string
}

func (p *post) to(_ context.Context, target string, _ config.Notify, m notify.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.broken[target] {
		return errors.New(target + ": no answer")
	}
	p.got[target] = append(p.got[target], m.Text())
	return nil
}

func testSender(t *testing.T, dir string) (*sender, *post, config.Notify, []string) {
	t.Helper()
	n := config.Default().Notify
	n.NtfyURL, n.WebhookURL = "https://ntfy.example/topic", "https://hook.example"
	names := notify.Targets(n)
	if len(names) != 2 {
		t.Fatalf("targets %v", names)
	}
	p := &post{broken: map[string]bool{}, got: map[string][]string{}}
	s := newSender(dir, t.Logf)
	s.to = p.to
	return s, p, n, names
}

func words(s string) notify.Message { return notify.Message{Lines: []string{s}} }

// An alert counts as sent only for the target it reached.
func TestAlertsReachEachTargetByItself(t *testing.T) {
	s, p, n, names := testSender(t, t.TempDir())
	p.broken[names[0]] = true
	sent := map[string]bool{}
	var list []watch.Alert
	for _, name := range names {
		list = append(list, watch.Alert{Target: name, Message: words("disk full"), Sent: func() { sent[name] = true }})
	}
	s.alerts(context.Background(), n, list)
	if sent[names[0]] || !sent[names[1]] {
		t.Errorf("counted as sent: %v", sent)
	}
	var st Status
	now := time.Now()
	s.round(&st, now)
	if !st.LastSent.Equal(now) || !strings.Contains(st.SendError, names[0]) {
		t.Errorf("status %+v; want both that one was sent and that one failed", st)
	}
	// The next one that works clears it.
	p.broken[names[0]] = false
	s.alerts(context.Background(), n, list)
	s.round(&st, now)
	if st.SendError != "" {
		t.Errorf("still says %q", st.SendError)
	}
}

// A login is told once to each target: the one that's down has it when it's
// back, though the service was restarted meanwhile, and the other isn't told
// twice.
func TestLoginsWaitForATargetThatIsDown(t *testing.T) {
	dir := t.TempDir()
	s, p, n, names := testSender(t, dir)
	p.broken[names[0]] = true
	ctx, now := context.Background(), time.Now()
	s.tell(ctx, n, words("first login"), now)
	s.tell(ctx, n, words("second login"), now.Add(time.Minute))
	if info, err := os.Stat(filepath.Join(dir, unsentFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("what waits isn't kept, or not only for root: %v %v", info, err)
	}

	s, again, n, _ := testSender(t, dir)
	s.flush(ctx, n, now.Add(time.Hour))
	if got := strings.Join(again.got[names[0]], "|"); got != "first login|second login" {
		t.Errorf("once it's back it got %q", got)
	}
	if len(p.got[names[1]]) != 2 || len(again.got[names[1]]) != 0 {
		t.Errorf("the other got %v, then %v", p.got[names[1]], again.got[names[1]])
	}
	if _, err := os.Stat(filepath.Join(dir, unsentFile)); err == nil {
		t.Error("the file stays with nothing waiting")
	}
}

// Nothing waits forever.
func TestOldMessagesAreDropped(t *testing.T) {
	s, p, n, names := testSender(t, t.TempDir())
	p.broken[names[0]] = true
	ctx, now := context.Background(), time.Now()
	for i := range unsentMost + 5 {
		s.tell(ctx, n, words("login"), now.Add(time.Duration(i)*time.Second))
	}
	if len(s.waiting) != unsentMost {
		t.Errorf("%d wait; want at most %d", len(s.waiting), unsentMost)
	}
	p.broken[names[0]] = false
	s.flush(ctx, n, now.Add(unsentFor+time.Hour))
	if len(p.got[names[0]]) != 0 || len(s.waiting) != 0 {
		t.Errorf("a day later %d were still sent and %d wait", len(p.got[names[0]]), len(s.waiting))
	}
}
