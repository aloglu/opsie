package past

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestBoots(t *testing.T) {
	got, err := parseBoots([]byte(`[{"index":-1,"boot_id":"a","first_entry":1797598384514442,"last_entry":1797763916106605},{"index":0,"boot_id":"b","first_entry":1797764036106605,"last_entry":1797940241523163}]`))
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	if got[0].Off != 0 || got[1].Off != 2*time.Minute || got[1].At.Unix() != 1797764036 {
		t.Errorf("%+v", got)
	}
	if _, err := parseBoots([]byte("not JSON: an older systemd")); err == nil {
		t.Error("what can't be read is no error")
	}
}

func TestInstalls(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.log")
	log := `
Start-Date: 2026-12-01  04:33:26
Commandline: apt-get -y upgrade
Upgrade: old:amd64 (1, 2)
End-Date: 2026-12-01  04:33:27

Start-Date: 2026-12-22  06:47:01
Commandline: /usr/bin/unattended-upgrade
Install: linux-image-6.12.122:amd64 (6.12.122-1, automatic)
Upgrade: libssl3t64:amd64 (3.5.4-1, 3.5.4-2), openssl:amd64 (3.5.4-1, 3.5.4-2), openssl:i386 (3.5.4-1, 3.5.4-2)
End-Date: 2026-12-22  06:48:09

Start-Date: 2026-12-22  09:00:00
Commandline: apt install -y nginx
Install: nginx:amd64 (1.26.3-3), nginx-common:amd64 (1.26.3-3, automatic)
`
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readInstalls(path, time.Date(2026, 12, 21, 0, 0, 0, 0, time.Local))
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if u := got[0]; !slices.Equal(u.Updated, []string{"libssl3t64", "openssl"}) || len(u.Installed) != 0 || u.End.Sub(u.At) != 68*time.Second {
		t.Errorf("%+v", u)
	}
	if n := got[1]; !slices.Equal(n.Installed, []string{"nginx"}) || !n.End.Equal(n.At) {
		t.Errorf("one that isn't finished: %+v", n)
	}
	if readInstalls(filepath.Join(t.TempDir(), "none"), time.Time{}) != nil {
		t.Error("no file is something")
	}
}
