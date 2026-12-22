package priv

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func TestParseContainerLog(t *testing.T) {
	var out bytes.Buffer
	say := func(stream byte, text string) {
		head := [8]byte{stream}
		binary.BigEndian.PutUint32(head[4:], uint32(len(text)))
		out.Write(head[:])
		out.WriteString(text)
	}
	say(1, "2026-12-19T10:00:00.5Z second\n")
	say(2, "2026-12-19T10:00:00.1Z first\n")
	list, err := ParseContainerLog(&out, "web")
	if err != nil || len(list) != 2 || list[0].Text != "first" || list[1].Text != "second" || list[0].Of != "ctr:web" {
		t.Errorf("it's %+v, %v", list, err)
	}
	// A container with a terminal has its lines as they are.
	list, err = ParseContainerLog(strings.NewReader("2026-12-19T10:00:00Z a b\r\n2026-12-19T10:00:01Z c"), "web")
	if err != nil || len(list) != 2 || list[0].Text != "a b" || list[1].Text != "c" {
		t.Errorf("a terminal's is %+v, %v", list, err)
	}
	if list, err := ParseContainerLog(strings.NewReader(""), "web"); err != nil || len(list) != 0 {
		t.Errorf("an empty one is %+v, %v", list, err)
	}
}

func TestParseJournal(t *testing.T) {
	out := []byte(`{"MESSAGE":"two\nlines","__REALTIME_TIMESTAMP":"1000000","PRIORITY":"6","_SYSTEMD_UNIT":"docker.service","SYSLOG_IDENTIFIER":"dockerd"}
{"MESSAGE":"Started cron.","__REALTIME_TIMESTAMP":"2000000","PRIORITY":"6","_SYSTEMD_UNIT":"init.scope","UNIT":"cron.service","SYSLOG_IDENTIFIER":"systemd"}
{"MESSAGE":"in a container","__REALTIME_TIMESTAMP":"3000000","CONTAINER_NAME":"web","_SYSTEMD_UNIT":"docker.service"}
{"MESSAGE":"pam_unix(sudo:session): session opened for user root","__REALTIME_TIMESTAMP":"4000000","SYSLOG_IDENTIFIER":"sudo","_SYSTEMD_UNIT":"session-1.scope"}
{"MESSAGE":"  me : TTY=pts/2 ; PWD=/home/me ; USER=root ; COMMAND=/usr/bin/apt update","__REALTIME_TIMESTAMP":"4000000","PRIORITY":"5","SYSLOG_IDENTIFIER":"sudo","_SYSTEMD_UNIT":"session-1.scope"}
{"MESSAGE":"  me : PWD=/home/me ; USER=root ; COMMAND=/usr/bin/true","__REALTIME_TIMESTAMP":"4000000","PRIORITY":"5","SYSLOG_IDENTIFIER":"sudo","_SYSTEMD_UNIT":"session-1.scope"}
{"MESSAGE":"  me : TTY=pts/2 ; PWD=/home/me ; USER=root ; COMMAND=/home/me/.local/bin/opsie helper","__REALTIME_TIMESTAMP":"4000000","PRIORITY":"5","SYSLOG_IDENTIFIER":"sudo","_SYSTEMD_UNIT":"user@1000.service","_SYSTEMD_USER_UNIT":"bot.service"}
{"MESSAGE":[104,105,255],"__REALTIME_TIMESTAMP":"5000000","PRIORITY":"0","SYSLOG_IDENTIFIER":"kernel"}
{"MESSAGE":"mine","__REALTIME_TIMESTAMP":"6000000","PRIORITY":"6","_SYSTEMD_UNIT":"user@1000.service","_SYSTEMD_USER_UNIT":"bot.service","SYSLOG_IDENTIFIER":"python3"}
`)
	var got []string
	for _, e := range ParseJournal(out, "") {
		got = append(got, e.Of+" "+e.Who+" "+e.Text)
	}
	want := "unit:docker.service docker two|unit:docker.service docker lines|unit:cron.service cron Started cron.| sudo   me : TTY=pts/2 ; PWD=/home/me ; USER=root ; COMMAND=/usr/bin/apt update| kernel hi\ufffd| bot mine"
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("it's\n%s\nnot\n%s", s, want)
	}
	if list := ParseJournal(out, ""); list[4].Priority != 1 {
		t.Errorf("the worst is %d", list[4].Priority)
	}
}

// What sudo says of opsie's own way in is left out, and nothing like it.
func TestOwnSudo(t *testing.T) {
	const by = "  me : PWD=/home/me ; USER=root ; COMMAND="
	for text, own := range map[string]bool{
		by + "/usr/bin/true": true, by + "/usr/local/bin/opsie helper": true, by + "/home/me/dev/opsie helper": true,
		by + "/usr/bin/true false": false, by + "/usr/bin/sh -c /tmp/opsie helper": false, by + "/usr/local/bin/opsie daemon": false,
		"  me : a password is required ; PWD=/ ; USER=root ; COMMAND=/usr/bin/apt update": false, "nothing": false,
		"  me : PWD=/ ; USER=web ; COMMAND=/usr/bin/true": false,
	} {
		if ownSudo(text) != own {
			t.Errorf("%q: %v", text, !own)
		}
	}
}

// A log that has older lines than were read can't be told from one that was
// quiet, so nothing from before its oldest is there.
func TestMergeLogs(t *testing.T) {
	log := func(who string, at ...int) (out []LogEntry) {
		for _, s := range at {
			out = append(out, LogEntry{At: time.Unix(int64(s), 0), Who: who})
		}
		return out
	}
	who := func(r LogRead) string {
		s := ""
		for _, e := range r.Lines {
			s += e.Who
		}
		return s
	}
	if r := MergeLogs([][]LogEntry{log("a", 1, 5), log("b", 3)}, 4); who(r) != "aba" || r.More {
		t.Errorf("all of it is %q, more %v", who(r), r.More)
	}
	if r := MergeLogs([][]LogEntry{log("a", 1, 5), log("b", 4, 6, 7)}, 3); who(r) != "abb" || !r.More {
		t.Errorf("the newest are %q", who(r))
	}
	if r := MergeLogs([][]LogEntry{log("a", 1, 2), log("b", 4, 5, 6, 7)}, 4); who(r) != "bbbb" || !r.More {
		t.Errorf("without what's older than b's it's %q, more %v", who(r), r.More)
	}
}

func TestParseDockerTimestampValidation(t *testing.T) {
	if ts, ok := parseDockerTimestamp([]byte("2026-12-20T04:05:06.123456789Z")); !ok || ts.Year() != 2026 || ts.Nanosecond() != 123456789 {
		t.Fatalf("valid timestamp failed: %v %v", ts, ok)
	}
	for _, bad := range []string{
		"2026-99-99T99:99:99Z",
		"2026-12-20T24:00:00Z",
		"2026-12-20T04:00:00.Z",
	} {
		if _, ok := parseDockerTimestamp([]byte(bad)); ok {
			t.Errorf("parseDockerTimestamp accepted invalid %q", bad)
		}
	}
}
