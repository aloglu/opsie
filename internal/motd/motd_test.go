package motd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilePicksWhatTheShellReads(t *testing.T) {
	home := t.TempDir()
	if got := File(home, "/bin/bash"); got != filepath.Join(home, ".profile") {
		t.Errorf("bash with nothing: %s", got)
	}
	os.WriteFile(filepath.Join(home, ".bash_profile"), nil, 0o644)
	if got := File(home, "/bin/bash"); got != filepath.Join(home, ".bash_profile") {
		t.Errorf("bash with .bash_profile: %s", got)
	}
	if got := File(home, "/usr/bin/zsh"); got != filepath.Join(home, ".zprofile") {
		t.Errorf("zsh: %s", got)
	}
}

func TestInstallAndRemoveKeepTheRest(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".profile")
	orig := "# my profile\nexport FOO=1\n"
	os.WriteFile(path, []byte(orig), 0o600)

	if _, err := Install(home, "/bin/bash", "/home/me/.local/bin/opsie"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	text := string(data)
	if !strings.HasPrefix(text, orig) || !strings.Contains(text, "'/home/me/.local/bin/opsie' motd") || !Installed(home, "/bin/bash") {
		t.Fatalf("after install:\n%s", text)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("permissions changed to %v", info.Mode().Perm())
	}
	// Installing again doesn't add a second copy.
	Install(home, "/bin/bash", "/home/me/.local/bin/opsie")
	data, _ = os.ReadFile(path)
	if n := strings.Count(string(data), begin); n != 1 {
		t.Errorf("%d hooks after installing twice", n)
	}
	_, had, err := Remove(home, "/bin/bash")
	if err != nil || !had {
		t.Fatal(had, err)
	}
	data, _ = os.ReadFile(path)
	if string(data) != orig {
		t.Errorf("after remove:\n%q\nwant\n%q", data, orig)
	}
}

func TestFishGetsItsOwnFile(t *testing.T) {
	home := t.TempDir()
	path, err := Install(home, "/usr/bin/fish", "/x/opsie")
	if err != nil || !strings.HasSuffix(path, "conf.d/opsie.fish") {
		t.Fatal(path, err)
	}
	if _, _, err := Remove(home, "/usr/bin/fish"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("fish file left behind")
	}
}

func TestQuoting(t *testing.T) {
	if got := shellQuote("/a b/it's"); got != `'/a b/it'\''s'` {
		t.Error(got)
	}
}

// It's on only if logging in prints it: an opsie that's gone says nothing.
func TestShowsOnlyWhatRuns(t *testing.T) {
	home := t.TempDir()
	exe := filepath.Join(home, "it's here", "opsie")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	for _, shell := range []string{"/bin/bash", "/usr/bin/zsh", "/usr/bin/fish"} {
		os.WriteFile(exe, nil, 0o755)
		if Shows(home, shell) {
			t.Errorf("%s: on before it's added", shell)
		}
		Install(home, shell, exe)
		if !Shows(home, shell) {
			t.Errorf("%s: off after it's added", shell)
		}
		os.Chmod(exe, 0o644)
		if Shows(home, shell) {
			t.Errorf("%s: on with an opsie that can't run", shell)
		}
		os.Remove(exe)
		if Shows(home, shell) || !Installed(home, shell) {
			t.Errorf("%s: on without opsie", shell)
		}
	}
}

func TestTheShellYouLogInWith(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\nme:x:1000:1000:Me,,,:/home/me:/usr/bin/fish\n"
	for uid, want := range map[int]string{0: "/bin/bash", 1000: "/usr/bin/fish", 1001: ""} {
		if got := shellOf(passwd, uid); got != want {
			t.Errorf("%d: %q", uid, got)
		}
	}
}
