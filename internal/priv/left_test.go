package priv

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// inTempState has root's state kept in a folder of the test's.
func inTempState(t *testing.T) {
	t.Helper()
	was := stateDir
	stateDir = t.TempDir()
	t.Cleanup(func() { stateDir = was })
}

// standIn has an operation do something harmless for a test.
func standIn(t *testing.T, op string, do func(ctx context.Context, args map[string]string) (any, error)) {
	t.Helper()
	was, ok := ops[op]
	if !ok {
		t.Fatalf("there's no %s", op)
	}
	ops[op] = do
	t.Cleanup(func() { ops[op] = was })
}

// talk starts a helper and gives what's needed to speak with it.
func talk(t *testing.T) (ask func(request), hangUp func(), answers <-chan response, ended <-chan error, stop chan struct{}) {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	got, over := make(chan response, 20), make(chan error, 1)
	stop = make(chan struct{})
	go func() {
		over <- serve(inR, outW, stop)
		outW.Close()
	}()
	go func() {
		dec := json.NewDecoder(outR)
		for {
			var r response
			if dec.Decode(&r) != nil {
				close(got)
				return
			}
			got <- r
		}
	}()
	enc := json.NewEncoder(inW)
	return func(r request) {
			if err := enc.Encode(r); err != nil {
				t.Error(err)
			}
		}, func() { inW.Close(); outR.Close() }, // the other end is gone
		got, over, stop
}

func within(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("waited too long for %s", what)
	}
}

// When opsie is closed or its connection breaks, what's being changed is seen
// through and what's only being read is dropped, and the next opsie hears how
// it went.
func TestChangesAreSeenThrough(t *testing.T) {
	inTempState(t)
	changing, goOn, reading, dropped := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	standIn(t, "docker.restart", func(ctx context.Context, _ map[string]string) (any, error) {
		close(changing)
		<-goOn
		if ctx.Err() != nil {
			t.Error("it was cancelled")
		}
		return "it went well", nil
	})
	standIn(t, "docker.list", func(ctx context.Context, _ map[string]string) (any, error) {
		close(reading)
		<-ctx.Done()
		close(dropped)
		return nil, ctx.Err()
	})
	ask, hangUp, _, ended, _ := talk(t)
	ask(request{ID: 1, Op: "docker.restart", Args: map[string]string{"container": "web", "identity": "AGE-SECRET-KEY-1"},
		Job: &Job{Title: "Restart web", Op: "docker.restart", Args: map[string]string{"container": "web", "identity": "AGE-SECRET-KEY-1"}, Steps: []string{"Restart"}}})
	ask(request{ID: 2, Op: "docker.list"})
	within(t, "the change to start", changing)
	within(t, "the reading to start", reading)
	hangUp()
	within(t, "the reading to be dropped", dropped)

	list := func(id string) []Left {
		t.Helper()
		args := map[string]string{}
		if id != "" {
			args["id"] = id
		}
		out, err := opLeft(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		return out.([]Left)
	}
	var left []Left
	for range 200 {
		if left = list(""); len(left) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(left) != 1 || !left[0].Running || left[0].Op != "docker.restart" || left[0].Job == nil || left[0].Job.Title != "Restart web" {
		t.Fatalf("while it goes on: %+v", left)
	}
	files, _ := filepath.Glob(filepath.Join(leftDir(), "*.json"))
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "AGE-SECRET-KEY") {
		t.Error("a key is written down")
	}
	if info, _ := os.Stat(files[0]); info.Mode().Perm() != 0o600 {
		t.Errorf("others can read it: %v", info.Mode())
	}
	// Asked for by name while it's running, it stays.
	if got := list(left[0].ID); len(got) != 1 || !got[0].Running {
		t.Fatalf("asked for by name: %+v", got)
	}
	select {
	case <-ended:
		t.Fatal("the helper ended before the change did")
	default:
	}
	close(goOn)
	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the helper never ended")
	}
	got := list(left[0].ID)
	if len(got) != 1 || got[0].Running || got[0].Ended.IsZero() || got[0].Err != "" || string(got[0].Data) != `"it went well"` {
		t.Fatalf("once it's over: %+v", got)
	}
	if len(list("")) != 0 {
		t.Error("it's still listed after it was told")
	}
	// Another dashboard that was waiting for it hears it too, and that it was
	// told already.
	if !got[0].Told.IsZero() {
		t.Error("the first to hear is told that it isn't")
	}
	if again := list(left[0].ID); len(again) != 1 || again[0].Told.IsZero() || again[0].Running {
		t.Errorf("a second dashboard gets %+v", again)
	}
}

// Told to end, as when the server shuts down, it sees the change through too.
func TestEndingSeesChangesThrough(t *testing.T) {
	inTempState(t)
	changing, goOn := make(chan struct{}), make(chan struct{})
	standIn(t, "docker.restart", func(context.Context, map[string]string) (any, error) {
		close(changing)
		<-goOn
		return nil, errors.New("no such container")
	})
	ask, _, _, ended, stop := talk(t)
	ask(request{ID: 1, Op: "docker.restart"})
	within(t, "the change to start", changing)
	close(stop)
	time.AfterFunc(50*time.Millisecond, func() { close(goOn) })
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the helper never ended")
	}
	out, _ := opLeft(context.Background(), nil)
	if left := out.([]Left); len(left) != 1 || left[0].Err != "no such container" {
		t.Errorf("%+v", left)
	}
}

// With opsie still there, the answer goes to it and nothing is written down.
func TestAnswersGoToWhoAsked(t *testing.T) {
	inTempState(t)
	standIn(t, "docker.restart", func(context.Context, map[string]string) (any, error) { return "ok", nil })
	ask, hangUp, answers, ended, _ := talk(t)
	ask(request{ID: 7, Op: "docker.restart"})
	select {
	case r := <-answers:
		if r.ID != 7 || r.Err != "" || string(r.Data) != `"ok"` {
			t.Errorf("%+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
	}
	hangUp()
	<-ended
	if out, _ := opLeft(context.Background(), nil); len(out.([]Left)) != 0 {
		t.Error("something that was answered is left behind")
	}
}

// One whose helper died with it isn't said to be running, nor to have worked.
func TestCutShortIsSaid(t *testing.T) {
	inTempState(t)
	l := newLeft(request{ID: 1, Op: "compose.update"})
	l.leave()
	if l.lock == nil {
		t.Fatal("it isn't locked")
	}
	if got, ok := readLeft(l.file()); !ok || !got.Running {
		t.Fatalf("while it's held: %+v", got)
	}
	l.lock.Close() // as when its process is gone
	if got, ok := readLeft(l.file()); !ok || got.Running || got.Err != errCutShort {
		t.Errorf("once it's gone: %+v", got)
	}
	// Another account's isn't shown.
	l.User = "someone-else"
	data, _ := json.Marshal(l)
	if err := os.WriteFile(l.file(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := opLeft(context.Background(), nil); len(out.([]Left)) != 0 {
		t.Error("another account's is listed")
	}
}

// The step it's part of goes along with what's asked.
func TestJobGoesAlong(t *testing.T) {
	ctx := WithJob(context.Background(), Job{Title: "Update wiki", At: 1})
	if j := jobOf(ctx); j == nil || j.Title != "Update wiki" || j.At != 1 {
		t.Errorf("%+v", j)
	}
	if jobOf(context.Background()) != nil {
		t.Error("a job out of nowhere")
	}
}
