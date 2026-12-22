package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/facts"
	"github.com/aloglu/opsie/internal/notify"
	"github.com/aloglu/opsie/internal/priv"
	"github.com/aloglu/opsie/internal/watch"
)

// A login says who, from where and with what. One from a new address stands
// out, and says what to do if it wasn't you.
func TestLoginMessages(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	login := func(from string, ago time.Duration) priv.Login {
		return priv.Login{User: "deploy", From: from, Method: "publickey", Fingerprint: "SHA256:x", At: now.Add(-ago)}
	}
	var f facts.Facts
	f.Keys = []priv.KeySet{{User: "deploy", Keys: []priv.AuthorizedKey{{Fingerprint: "SHA256:x", Comment: "laptop"}}}}
	f.Failures.Accepted = []priv.Login{login("203.0.113.7", time.Hour)}
	n := config.Notify{Logins: "all"}
	saveJSON(dir+"/"+loginsFile, watch.Logins{}, 0o600)
	_, save := loginAlerts(dir, f, n, "harbor.example", now) // what's there at the start isn't news
	save()

	f.Failures.Accepted = append(f.Failures.Accepted, login("198.51.100.9", time.Minute), login("203.0.113.7", time.Second))
	msgs, _ := loginAlerts(dir, f, n, "harbor.example", now)
	if len(msgs) != 2 {
		t.Fatalf("%+v", msgs)
	}
	for _, m := range msgs {
		if m.About != notify.AboutLogin || m.Host != "harbor.example" || !strings.Contains(m.Lines[0], "with laptop") {
			t.Errorf("%+v", m)
		}
		if strings.Contains(m.Lines[0], "198.51.100.9") != (m.Title == "deploy logged in from a new address" && m.Level == notify.LevelWarn && len(m.More) == 2) {
			t.Errorf("which address is new: %+v", m)
		}
	}
}
