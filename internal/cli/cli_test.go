package cli

import (
	"io"
	"os"
	"testing"
)

// Asking how a command works shows the help and does nothing else, and what
// update doesn't know it doesn't take for a yes.
func TestHelpRunsNothing(t *testing.T) {
	// Should one run anyway, it finds nothing of this account's.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	run := func(args ...string) (string, int) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		was := os.Stdout
		os.Stdout = w
		code := Main(args, "v0.0.1", "release")
		os.Stdout = was
		w.Close()
		out, _ := io.ReadAll(r)
		return string(out), code
	}
	for _, cmd := range []string{"", "update", "installed", "version", "paths", "preview", "daemon", "mcp", "motd", "uninstall"} {
		for _, ask := range []string{"-h", "--help"} {
			args := []string{cmd, ask}
			if cmd == "" {
				args = args[1:]
			}
			if out, code := run(args...); out != usage || code != 0 {
				t.Errorf("opsie %v: %d, %q", args, code, out)
			}
		}
	}
	if out, code := run("update", "--hepl"); out != "" || code == 0 {
		t.Errorf("update takes anything: %d, %q", code, out)
	}
}
