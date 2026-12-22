package notify

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Two servers that send to the same place don't take each other's messages
// away, and what has no thread takes away nothing.
func TestThreadsAreOneServers(t *testing.T) {
	a, b := Message{Host: "a", Thread: "disk:/@1"}, Message{Host: "b", Thread: "disk:/@1"}
	if a.sequence() == b.sequence() || a.sequence() != (Message{Title: "x", Host: "a", Thread: "disk:/@1"}).sequence() {
		t.Errorf("%q and %q", a.sequence(), b.sequence())
	}
	if s := (Message{Host: "a"}).sequence(); s != "" {
		t.Errorf("without a thread: %q", s)
	}
}

func TestLongMessagesFit(t *testing.T) {
	long := strings.Repeat("word ", 100)
	m := Message{Title: "x", Lines: []string{"first"}, Host: "harbor"}
	for range 30 {
		m.More = append(m.More, long)
	}
	for _, body := range []string{m.Body(), Message{Title: "x", Lines: m.More, Host: "harbor"}.Body()} {
		if len(body) > 4096 || !strings.Contains(body, "…") || !strings.HasSuffix(body, "Server: harbor") {
			t.Errorf("%d bytes, ending %q", len(body), body[len(body)-40:])
		}
	}
	one := Message{Lines: []string{strings.Repeat("é", 5000)}, More: []string{"rest"}}.Body()
	if len(one) > 4096 || !utf8.ValidString(one) || !strings.HasPrefix(one, "é") {
		t.Errorf("one long line: %d bytes", len(one))
	}
}

// A header can't have a line break, and a name could.
func TestTitlesAreOneLine(t *testing.T) {
	if got := (Message{Title: "a\nb\x1b[1m"}).title(); got != "a b [1m" {
		t.Errorf("%q", got)
	}
}

func TestEveryLevelAndSubjectHasAPicture(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range pictures {
		if p.emoji == "" || p.tag == "" || seen[p.tag] {
			t.Errorf("%+v", p)
		}
		seen[p.tag] = true
	}
	for l := LevelInfo; l <= LevelCrit; l++ {
		if l.Mark() == "" || levels[l].tag == "" {
			t.Errorf("level %d", l)
		}
	}
}

func TestJoin(t *testing.T) {
	bad := Message{Title: "web is down", Lines: []string{"It refused."}, More: []string{"In opsie: Logs"}, Level: LevelCrit, About: AboutSite, Thread: "a"}
	warn := Message{Title: "Disk / is 91% full", Lines: []string{"9G are left."}, Level: LevelWarn, About: AboutDisk, Thread: "b"}
	ok := Message{Title: "db is fine again", Level: LevelOK, About: AboutApp, Thread: "c"}

	if m := Join([]Message{warn}, "all fine"); m.Title != warn.Title || m.Thread != "b" {
		t.Errorf("one stays as it is: %+v", m)
	}
	m := Join([]Message{ok, warn, bad}, "all fine")
	if m.Title != "web is down, and 1 more" || m.Level != LevelCrit || m.About != AboutSite || m.Thread != "" {
		t.Errorf("%+v", m)
	}
	if got := strings.Join(m.Lines, "|"); got != "It refused.|🟡 Disk / is 91% full|🟢 db is fine again" {
		t.Error(got)
	}
	if got := strings.Join(m.More, "|"); got != "In opsie: Logs||Disk / is 91% full|9G are left." {
		t.Error(got)
	}
	if m := Join([]Message{ok, bad}, "all fine"); m.Title != "web is down" || len(m.More) != 1 {
		t.Errorf("one problem, and one that's over: %q", m.Title)
	}
	if m := Join([]Message{ok, ok}, "all fine"); m.Title != "all fine" || m.Level != LevelOK {
		t.Errorf("%+v", m)
	}
}
