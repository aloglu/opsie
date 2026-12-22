package notify

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"slices"
	"strings"
	"unicode"
)

// Message is one alert. Its title says what happened, and two pictures in
// front of it how bad that is and what it's about, so it's understood without
// opening it.
type Message struct {
	Title string
	// Lines are what matters most, as a phone shows only the first line or
	// two. More is the rest, for who opens it.
	Lines []string
	More  []string
	Level Level
	About About
	// Link is a page about it, and Buttons are what can be done from the
	// message itself.
	Link    string   `json:",omitempty"`
	Buttons []Button `json:",omitempty"`
	// Host is the server it's from.
	Host string
	// Thread is the same in messages about the same thing: that something's
	// wrong, that it still is, and that it's fine again. The newest takes the
	// place of the ones before, where the service can do that.
	Thread string
}

// Button is something to do about a message. It opens URL, or with a Post
// sends that there as a form, without opening anything. Only ntfy can do that:
// in the others there's the Link.
type Button struct {
	Label, URL, Post string
}

// About is what a message is about.
type About string

const (
	AboutCPU      About = "cpu"
	AboutMemory   About = "memory"
	AboutDisk     About = "disk"
	AboutService  About = "service"
	AboutApp      About = "app"
	AboutDocker   About = "docker"
	AboutLogs     About = "logs"
	AboutSite     About = "site"
	AboutLogin    About = "login"
	AboutFirewall About = "firewall"
	AboutUpdate   About = "update"
	AboutRestart  About = "restart"
	AboutBackup   About = "backup"
	AboutClock    About = "clock"
	AboutSpending About = "spending"
	AboutWatching About = "watching"
	AboutWeek     About = "week"
	AboutAgent    About = "agent"
	AboutTest     About = "test"
)

// picture is an emoji, and the tag ntfy has for it: see
// https://docs.ntfy.sh/emojis/.
type picture struct{ emoji, tag string }

var levels = map[Level]picture{
	LevelCrit: {"🔴", "red_circle"},
	LevelWarn: {"🟡", "yellow_circle"},
	LevelOK:   {"🟢", "green_circle"},
	LevelInfo: {"🔵", "large_blue_circle"},
}

var pictures = map[About]picture{
	AboutCPU:      {"🔥", "fire"},
	AboutMemory:   {"🧠", "brain"},
	AboutDisk:     {"💽", "minidisc"},
	AboutService:  {"⚙️", "gear"},
	AboutApp:      {"📦", "package"},
	AboutDocker:   {"🐳", "whale"},
	AboutLogs:     {"📜", "scroll"},
	AboutSite:     {"🌐", "globe_with_meridians"},
	AboutLogin:    {"🔑", "key"},
	AboutFirewall: {"🛡️", "shield"},
	AboutUpdate:   {"⬆️", "arrow_up"},
	AboutRestart:  {"🔄", "arrows_counterclockwise"},
	AboutBackup:   {"💾", "floppy_disk"},
	AboutClock:    {"⏰", "alarm_clock"},
	AboutSpending: {"💳", "credit_card"},
	AboutWatching: {"👀", "eyes"},
	AboutWeek:     {"📊", "bar_chart"},
	AboutAgent:    {"🤖", "robot"},
	AboutTest:     {"👋", "wave"},
}

// Mark is the level's emoji.
func (l Level) Mark() string { return levels[l].emoji }

// Mark is the emoji of what it's about.
func (a About) Mark() string { return pictures[a].emoji }

// Test is the message that shows alerts arrive.
func Test(host string) Message {
	return Message{Title: "Alerts reach you here", Level: LevelOK, About: AboutTest, Host: host,
		Lines: []string{"This is a test from opsie."},
		More: []string{"What the colors mean:",
			LevelCrit.Mark() + " needs you now",
			LevelWarn.Mark() + " needs a look",
			LevelOK.Mark() + " is fine again",
			LevelInfo.Mark() + " is good to know"}}
}

// Join makes one message of several that came at once, named for the worst:
// what to know about that one, and then the others. fine is its title when
// nothing in it is wrong.
func Join(list []Message, fine string) Message {
	if len(list) == 1 {
		return list[0]
	}
	wrong := 0
	for _, m := range list {
		if m.Level >= LevelWarn {
			wrong++
		}
	}
	list = worstFirst(list)
	if wrong == 0 {
		return List(list, fine)
	}
	out := List(list[1:], list[0].Title)
	out.Level, out.About, out.Lines = list[0].Level, list[0].About, slices.Concat(list[0].Lines, out.Lines)
	if first := list[0].More; len(first) > 0 && len(out.More) > 0 {
		out.More = slices.Concat(first, []string{""}, out.More)
	} else if len(first) > 0 {
		out.More = first
	}
	if wrong > 1 {
		out.Title += fmt.Sprintf(", and %d more", wrong-1)
	}
	return out
}

// List is a message that names each of several, the worst first, with what to
// know about them for who opens it.
func List(list []Message, title string) Message {
	list = worstFirst(list)
	out := Message{Title: title, Level: list[0].Level, About: list[0].About, Host: list[0].Host}
	for _, m := range list {
		out.Lines = append(out.Lines, m.Level.Mark()+" "+m.Title)
		if len(m.Lines) == 0 {
			continue
		}
		if len(out.More) > 0 {
			out.More = append(out.More, "")
		}
		out.More = append(append(out.More, m.Title), m.Lines...)
	}
	return out
}

func worstFirst(list []Message) []Message {
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b Message) int { return cmp.Compare(b.Level, a.Level) })
	return list
}

// Text is the whole message as plain text.
func (m Message) Text() string {
	head := m.title()
	for _, mark := range []string{m.About.Mark(), m.Level.Mark()} {
		if mark != "" {
			head = mark + " " + head
		}
	}
	return head + "\n" + m.Body()
}

// Log is the message on one line, for the service's log.
func (m Message) Log() string {
	return strings.Join(append([]string{m.title()}, m.Lines...), " · ")
}

// bodyMost is how many bytes the text may have: ntfy makes a file of what's
// longer than 4096, and Telegram refuses it.
const bodyMost = 3500

// Body is what's under the title: what matters, the rest, and the server.
func (m Message) Body() string {
	lines, more := m.parts()
	parts := []string{lines, more, m.from()}
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "\n\n")
}

// parts are what matters and the rest, as much of them as there's room for.
func (m Message) parts() (lines, more string) {
	left := bodyMost
	upTo := func(list []string) string {
		for i, l := range list {
			if len(l) >= left {
				cut := strings.ToValidUTF8(l[:max(left, 0)], "")
				left = 0
				return strings.TrimSpace(strings.Join(append(slices.Clone(list[:i]), cut), "\n")) + "…"
			}
			left -= len(l) + 1
		}
		return strings.Join(list, "\n")
	}
	lines = upTo(m.Lines)
	return lines, upTo(m.More)
}

func (m Message) from() string {
	if m.Host == "" {
		return ""
	}
	return "Server: " + m.server()
}

// server is the host's name without its domain.
func (m Message) server() string {
	name, _, _ := strings.Cut(m.Host, ".")
	return name
}

// title is the title on one line, as it goes in a header.
func (m Message) title() string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, m.Title)
}

func (m Message) tags() []string {
	out := []string{levels[m.Level].tag}
	if p, ok := pictures[m.About]; ok {
		out = append(out, p.tag)
	}
	return out
}

// html is the message for Telegram: the title in bold, and the rest folded
// up, to be opened with a tap.
func (m Message) html() string {
	head, _, _ := strings.Cut(m.Text(), "\n")
	out := "<b>" + html.EscapeString(head) + "</b>"
	lines, more := m.parts()
	if lines != "" {
		out += "\n" + html.EscapeString(lines)
	}
	if more != "" {
		out += "\n<blockquote expandable>" + html.EscapeString(more) + "</blockquote>"
	}
	if from := m.from(); from != "" {
		out += "\n<i>" + html.EscapeString(from) + "</i>"
	}
	return out
}

// sequence is the thread as ntfy takes it: letters and digits, and different
// for each server, as several may send to the same place.
func (m Message) sequence() string {
	if m.Thread == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(m.Host + "\n" + m.Thread))
	return "opsie-" + hex.EncodeToString(sum[:10])
}
