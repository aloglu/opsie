package priv

import (
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

type said struct {
	mu    sync.Mutex
	lines []string
}

func (s *said) say(l string) {
	s.mu.Lock()
	s.lines = append(s.lines, l)
	s.mu.Unlock()
}

// Progress comes a line at a time, a redrawn bar's each line too, as
// words without the terminal's colours.
func TestLineWriter(t *testing.T) {
	var s said
	w := &lineWriter{say: s.say}
	w.Write([]byte("Pulling web\nlayer 1: 10%\rlayer 1: 50"))
	w.Write([]byte("%\r\x1b[32mlayer 1: done\x1b[0m\n\nleft over"))
	w.flush()
	want := []string{"Pulling web", "layer 1: 10%", "layer 1: 50%", "layer 1: done", "left over"}
	if strings.Join(s.lines, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", s.lines, want)
	}
	// A line that never ends is told in pieces.
	s.lines = nil
	w.Write([]byte(strings.Repeat("x", 5000)))
	if len(s.lines) != 1 {
		t.Errorf("a long line without an end: %d pieces", len(s.lines))
	}
}

// What a command that changes things prints reaches the progress of the
// context it runs in, while its errors are still errors.
func TestRunStreams(t *testing.T) {
	var s said
	ctx := WithProgress(context.Background(), s.say)
	if err := run(ctx, "sh", "-c", "echo one; echo two >&2"); err != nil {
		t.Fatal(err)
	}
	// Its output and its errors are told as they come, in either order.
	if got := strings.Join(s.lines, "|"); got != "one|two" && got != "two|one" {
		t.Errorf("streamed %q", s.lines)
	}
	err := run(ctx, "sh", "-c", "echo nope >&2; exit 3")
	if err == nil || err.Error() != "nope" {
		t.Errorf("error %v; want its stderr", err)
	}
	if run(context.Background(), "sh", "-c", "exit 0") != nil {
		t.Error("without progress it doesn't run")
	}
}

// What apt prints is told while it works, as an update of the whole system
// can take minutes. This only asks it for its version.
func TestAptStreams(t *testing.T) {
	if _, err := lookPath("apt-get"); err != nil {
		t.Skip("there's no apt here")
	}
	var s said
	out, err := aptGet(WithProgress(context.Background(), s.say), "--version")
	if err != nil || out == "" {
		t.Fatalf("%q, %v", out, err)
	}
	if first, _, _ := strings.Cut(out, "\n"); len(s.lines) == 0 || s.lines[0] != strings.TrimSpace(first) {
		t.Errorf("told %q of %q", s.lines, out)
	}
	if quiet, err := aptGet(context.Background(), "--version"); err != nil || quiet != out {
		t.Errorf("without progress it says %q, %v", quiet, err)
	}
}

// An update and going back check what they're asked before they ask
// Docker anything.
func TestComposeArgsChecked(t *testing.T) {
	if _, err := opComposeUpdate(context.Background(), map[string]string{"project": "x", "mode": "pull", "stage": "later"}); err == nil || !strings.Contains(err.Error(), "unknown update stage") {
		t.Errorf("an unknown stage: %v", err)
	}
	id := "sha256:" + strings.Repeat("a", 64)
	for _, images := range []string{"", "nginx", "nginx=" + strings.Repeat("a", 64), "nginx=sha256:XYZ", "-x=" + id, "nginx;rm=" + id} {
		if _, err := opComposeRollback(context.Background(), map[string]string{"project": "x", "images": images}); err == nil || strings.Contains(err.Error(), "compose") {
			t.Errorf("images %q: %v; want it turned down", images, err)
		}
	}
}

// The client hands a call's progress to its context's say, and the call
// still ends with its answer.
func TestClientProgress(t *testing.T) {
	reqR, reqW := io.Pipe()
	respR, respW := io.Pipe()
	c := &Client{cmd: exec.Command("true"), in: reqW, pending: map[uint64]*call{}, dead: make(chan struct{})}
	go c.read(respR)
	go func() {
		dec, enc := json.NewDecoder(reqR), json.NewEncoder(respW)
		var req request
		if dec.Decode(&req) != nil {
			return
		}
		enc.Encode(response{ID: req.ID, Progress: "Pulling web"})
		enc.Encode(response{ID: req.ID, Progress: "done pulling"})
		enc.Encode(response{ID: req.ID, Data: json.RawMessage(`"ok"`)})
	}()
	var s said
	var out string
	if err := c.Call(WithProgress(context.Background(), s.say), "compose.update", nil, &out); err != nil {
		t.Fatal(err)
	}
	if out != "ok" || strings.Join(s.lines, "|") != "Pulling web|done pulling" {
		t.Errorf("answer %q, progress %q", out, s.lines)
	}
	reqW.Close()
	respW.Close()
}
