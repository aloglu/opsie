package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPendingIsNewestFirstAndSkipsDrafts(t *testing.T) {
	releases := []Release{
		{Tag: "v0.2.0"}, {Tag: "v0.4.0"}, {Tag: "v0.3.0", Draft: true},
		{Tag: "v0.5.0-rc1", Prerelease: true}, {Tag: "v0.1.0"}, {Tag: "v0.3.1"},
	}
	var got []string
	for _, r := range Pending("v0.2.0", releases) {
		got = append(got, r.Tag)
	}
	if want := []string{"v0.4.0", "v0.3.1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(Pending("dev", releases)) != 0 {
		t.Fatal("development builds have nothing pending")
	}
}

func TestHighlights(t *testing.T) {
	notes := "## What's new\n\n- **Docker** tab with `logs`\n* Faster startup\n-not a bullet\n- \n- Third\n- Fourth"
	got := Highlights(notes, 3)
	want := []string{"Docker tab with logs", "Faster startup", "Third"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func archive(t *testing.T, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{{"README.md", "readme"}, {"opsie", content}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(f.body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// files are a release's, signed with a key made for the test.
func files(t *testing.T, tag string, data []byte) map[string][]byte {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key := appendField(appendField(nil, []byte("ssh-ed25519")), public)
	old := signers
	signers = []string{base64.StdEncoding.EncodeToString(key)}
	t.Cleanup(func() { signers = old })

	sum := sha256.Sum256(data)
	sums := []byte("# opsie " + tag + "\n" + hex.EncodeToString(sum[:]) + "  " + AssetName(runtime.GOARCH) + "\n")
	hash := sha512.Sum512(sums)
	signed, blob := []byte("SSHSIG"), []byte("SSHSIG\x00\x00\x00\x01")
	blob = appendField(blob, key)
	for _, part := range []string{signedFor, "", "sha512"} {
		signed, blob = appendField(signed, []byte(part)), appendField(blob, []byte(part))
	}
	signed = appendField(signed, hash[:])
	blob = appendField(blob, appendField(appendField(nil, []byte("ssh-ed25519")), ed25519.Sign(private, signed)))
	return map[string][]byte{
		AssetName(runtime.GOARCH): data, "checksums.txt": sums,
		"checksums.txt.sig": pem.EncodeToMemory(&pem.Block{Type: "SSH SIGNATURE", Bytes: blob}),
	}
}

func serve(t *testing.T, tag string, files map[string][]byte) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if data, ok := files[strings.TrimPrefix(r.URL.Path, "/download/"+tag+"/")]; ok {
			w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	old := DownloadBase
	DownloadBase = srv.URL
	t.Cleanup(func() { DownloadBase = old })
}

func TestInstallReleaseReplacesBinary(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("releases are Linux-only")
	}
	serve(t, "v1.0.0", files(t, "v1.0.0", archive(t, "new binary")))
	target := filepath.Join(t.TempDir(), "opsie")
	os.WriteFile(target, []byte("old"), 0o755)
	if err := InstallRelease(context.Background(), "v1.0.0", target); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(target)
	if string(got) != "new binary" {
		t.Fatalf("target holds %q", got)
	}
	if info, _ := os.Stat(target); info.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", info.Mode())
	}
}

// Whoever can change what's on GitHub can't have opsie install it.
func TestInstallReleaseTakesOnlyWhatsSigned(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("releases are Linux-only")
	}
	name := AssetName(runtime.GOARCH)
	evil := archive(t, "evil")
	for what, change := range map[string]func(*testing.T, map[string][]byte){
		"another archive": func(_ *testing.T, f map[string][]byte) { f[name] = evil },
		"its checksum too": func(_ *testing.T, f map[string][]byte) {
			sum := sha256.Sum256(evil)
			f[name], f["checksums.txt"] = evil, []byte("# opsie v1.0.0\n"+hex.EncodeToString(sum[:])+"  "+name+"\n")
		},
		"no signature":       func(_ *testing.T, f map[string][]byte) { delete(f, "checksums.txt.sig") },
		"an empty signature": func(_ *testing.T, f map[string][]byte) { f["checksums.txt.sig"] = nil },
		"a cut signature": func(_ *testing.T, f map[string][]byte) {
			b, _ := pem.Decode(f["checksums.txt.sig"])
			f["checksums.txt.sig"] = pem.EncodeToMemory(&pem.Block{Type: b.Type, Bytes: b.Bytes[:len(b.Bytes)-9]})
		},
		"another key":              func(*testing.T, map[string][]byte) { signers = []string{"AAAA"} },
		"an older release, signed": func(t *testing.T, f map[string][]byte) { maps.Copy(f, files(t, "v0.9.0", evil)) },
	} {
		t.Run(what, func(t *testing.T) {
			f := files(t, "v1.0.0", archive(t, "new"))
			change(t, f)
			serve(t, "v1.0.0", f)
			target := filepath.Join(t.TempDir(), "opsie")
			os.WriteFile(target, []byte("old"), 0o755)
			if err := InstallRelease(context.Background(), "v1.0.0", target); err == nil {
				t.Error("it's installed")
			}
			if got, _ := os.ReadFile(target); string(got) != "old" {
				t.Error("the old binary must be left alone")
			}
		})
	}
}

// What ssh-keygen signs is what's checked, and only for a release.
func TestSignatureOfSSHKeygen(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen here")
	}
	dir := t.TempDir()
	key, file := filepath.Join(dir, "key"), filepath.Join(dir, "sums")
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("ssh-keygen", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	run("-q", "-t", "ed25519", "-N", "", "-C", "", "-f", key)
	public, _ := os.ReadFile(key + ".pub")
	old := signers
	defer func() { signers = old }()
	signers = []string{strings.Fields(string(public))[1]}
	os.WriteFile(file, []byte("sums\n"), 0o600)
	for purpose, good := range map[string]bool{signedFor: true, "git": false} {
		os.Remove(file + ".sig")
		run("-q", "-Y", "sign", "-n", purpose, "-f", key, file)
		sig, _ := os.ReadFile(file + ".sig")
		if err := checkSignature([]byte("sums\n"), sig); (err == nil) != good {
			t.Errorf("signed for %s: %v", purpose, err)
		}
		if checkSignature([]byte("other\n"), sig) == nil {
			t.Error("it does for another text too")
		}
	}
}

func TestInstallScriptHasTheSameSigners(t *testing.T) {
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, list, _ := strings.Cut(string(script), "SIGNERS=\"")
	list, _, _ = strings.Cut(list, "\"")
	var have []string
	for _, line := range strings.Split(list, "\n") {
		have = append(have, strings.TrimPrefix(line, "ssh-ed25519 "))
	}
	if !slices.Equal(have, signers) {
		t.Errorf("install.sh has %v, opsie %v", have, signers)
	}
}

func TestCheckAsksEveryTime(t *testing.T) {
	calls, fail := 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if fail {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`{"tag_name":"v0.3.0"}`))
	}))
	defer srv.Close()
	old := APIBase
	APIBase = srv.URL
	defer func() { APIBase = old }()

	path := filepath.Join(t.TempDir(), "meta.json")
	if latest, at := Last(path); latest != "" || !at.IsZero() {
		t.Fatalf("nothing has been checked yet: %s %s", latest, at)
	}
	for i := 0; i < 2; i++ {
		if latest, err := Check(context.Background(), path); latest != "v0.3.0" || err != nil {
			t.Fatalf("got %s %v", latest, err)
		}
	}
	if calls != 2 {
		t.Fatalf("asked GitHub %d times, want twice", calls)
	}
	// A check that fails says so and keeps what was known.
	fail = true
	if _, err := Check(context.Background(), path); err == nil {
		t.Fatal("a refused check should be an error")
	}
	if latest, at := Last(path); latest != "v0.3.0" || at.IsZero() {
		t.Fatalf("forgot what it knew: %s %s", latest, at)
	}
}

func TestDailyRemembersForADay(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"tag_name":"v0.3.0"}`))
	}))
	defer srv.Close()
	old := APIBase
	APIBase = srv.URL
	defer func() { APIBase = old }()

	path := filepath.Join(t.TempDir(), "meta.json")
	for i := 0; i < 3; i++ {
		latest, newer := Daily(context.Background(), path, "v0.2.0")
		if latest != "v0.3.0" || !newer {
			t.Fatalf("got %s %v", latest, newer)
		}
	}
	if calls != 1 {
		t.Fatalf("asked GitHub %d times, want once", calls)
	}
	if _, newer := Cached(path, "v0.3.0"); newer {
		t.Fatal("v0.3.0 isn't newer than itself")
	}
}

// A download may take as long as it needs, but not stop coming in.
func TestSlowDownloadIsWaitedFor(t *testing.T) {
	was, base := stalled, DownloadBase
	t.Cleanup(func() { stalled, DownloadBase = was, base })
	stalled = 200 * time.Millisecond
	hang := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for range 10 {
			w.Write([]byte("x"))
			w.(http.Flusher).Flush()
			time.Sleep(stalled / 4)
		}
		if strings.HasSuffix(r.URL.Path, "/hangs") {
			<-hang
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(hang) })
	DownloadBase = srv.URL
	if data, err := fetch(context.Background(), "v1.0.0", "slow"); err != nil || len(data) != 10 {
		t.Errorf("a slow one: %d bytes, %v", len(data), err)
	}
	if _, err := fetch(context.Background(), "v1.0.0", "hangs"); !errors.Is(err, errStalled) {
		t.Errorf("one that stopped: %v", err)
	}
}
