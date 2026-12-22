package watch

import (
	"fmt"
	"strings"
	"time"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
	"github.com/aloglu/opsie/internal/notify"
)

// late is how long after it began a problem's start is worth saying: what's
// told right away has the time of the message.
const late = 5 * time.Minute

// problem is the message about something that's wrong: what, the one thing to
// know about it, and for who opens it the rest and what opsie can do.
func problem(r health.Result, t *Track, now time.Time) notify.Message {
	m := about(r.ID, t)
	m.Title, m.Level = r.Sentence(), level(r.Status)
	if len(r.Detail) > 0 {
		m.Lines, m.More = r.Detail[:1:1], r.Detail[1:len(r.Detail):len(r.Detail)]
	}
	if now.Sub(t.Since) > late {
		m.More = append(m.More, "It's been so since "+clock(t.Since, now)+".")
	}
	if offers := r.Offers(); len(offers) > 0 {
		if len(m.More) > 0 {
			m.More = append(m.More, "")
		}
		m.More = append(m.More, "In opsie: "+strings.Join(offers, ", "))
	}
	return m
}

// still is the reminder that it hasn't changed.
func still(r health.Result, t *Track, now time.Time) notify.Message {
	m := problem(r, t, t.Since)
	m.Lines = append([]string{"For " + human.Duration(now.Sub(t.Since)) + " now."}, m.Lines...)
	return m
}

// recovered is the message that it's over, and says what it was, as it may
// take the place of the message that did.
func recovered(id string, t *Track, now time.Time) notify.Message {
	m := about(id, t)
	m.Title, m.Level = t.Over, notify.LevelOK
	if m.Title == "" { // from before these were kept
		m.Title = t.Title + " is fine again"
	}
	if t.Says != "" && !t.Since.IsZero() {
		m.Lines = []string{"Before: " + t.Says + ", for " + human.Duration(t.Until.Sub(t.Since)) + "."}
	}
	if now.Sub(t.Until) > late {
		m.More = []string{"It was over at " + clock(t.Until, now) + "."}
	}
	return m
}

// watching is the first message: how things are when the checks begin.
func watching(list []notify.Message) notify.Message {
	if len(list) == 0 {
		return notify.Message{Title: "opsie is watching", Lines: []string{"Nothing needs attention."}, Level: notify.LevelOK, About: notify.AboutWatching}
	}
	m := notify.List(list, "opsie is watching: "+human.Plural(len(list), "thing needs", "things need")+" attention")
	m.About = notify.AboutWatching
	return m
}

// about begins the message about a result. All of one problem's have the same
// thread, and the next time it goes wrong has another.
func about(id string, t *Track) notify.Message {
	m := notify.Message{About: subject(id)}
	if !t.Since.IsZero() {
		m.Thread = fmt.Sprintf("%s@%d", id, t.Since.Unix())
	}
	return m
}

func level(s health.Status) notify.Level {
	switch s {
	case health.Crit:
		return notify.LevelCrit
	case health.Warn:
		return notify.LevelWarn
	}
	return notify.LevelInfo
}

// clock is a time as it's said now: with the day once it isn't today's.
func clock(at, now time.Time) string {
	if at.Local().YearDay() == now.Local().YearDay() && now.Sub(at) < 24*time.Hour {
		return at.Local().Format("15:04")
	}
	return at.Local().Format("Mon 2 Jan 15:04")
}

// subject is what a result is about, by its ID.
func subject(id string) notify.About {
	kind, _, _ := strings.Cut(id, ":")
	switch kind {
	case "load":
		return notify.AboutCPU
	case "memory", "swap":
		return notify.AboutMemory
	case "disk":
		return notify.AboutDisk
	case "ctr", "paused", "images":
		return notify.AboutApp
	case "docker":
		return notify.AboutDocker
	case "docker-logs":
		return notify.AboutLogs
	case "site", "sites", "tunnel", "tunnels":
		return notify.AboutSite
	case "ssh", "keys", "logins", "sudo":
		return notify.AboutLogin
	case "firewall", "ports":
		return notify.AboutFirewall
	case "updates", "appupdates":
		return notify.AboutUpdate
	case "reboot":
		return notify.AboutRestart
	case "backups":
		return notify.AboutBackup
	case "clock":
		return notify.AboutClock
	case "spend":
		return notify.AboutSpending
	}
	return notify.AboutService
}
