package tui

import (
	"slices"
	"strings"

	tea "github.com/aloglu/opsie/internal/term"

	"github.com/aloglu/opsie/internal/design"
	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// Settings that are a list of things opsie knows, such as apps, are chosen
// from all of those: each has a box, and choosing it ticks that, saved right
// away.

// pickRow starts the ID of a row that's ticked: then come the setting and
// the item.
const pickRow = "pick:"

// picks reports whether a setting is chosen from a list.
func (s setting) picks() bool {
	return s.kind == "list" && !s.secret
}

// pickDetail is everything the setting can have, with what it has ticked.
func (m *Model) pickDetail(s setting, b *detailBuilder) detail {
	have := m.picked(s.key)
	rows, title := m.pickable(s.key)
	if left := m.notPickable(s.key); left != "" {
		b.text(left, m.th.subtle)
	}
	all := make([]string, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		if r.Box = design.Empty; slices.Contains(have, r.Name) {
			r.Box = design.Ticked
		}
		all = append(all, r.Name)
	}
	// What it has that isn't there now can only be taken out. A log that's left
	// out isn't read, so opsie doesn't know whether it's still written.
	n, gone := len(rows), "not on this server now"
	if s.key == "logs.hide" {
		gone = "left out"
	}
	for _, name := range have {
		if !slices.Contains(all, name) {
			rows = append(rows, design.Line{Name: name, Text: gone, Box: design.Ticked, Tone: design.Unset})
		}
	}
	for i := range rows {
		rows[i].ID = pickRow + s.key + ":" + rows[i].Name
	}
	d := detail{title: s.name(), headline: state{status: health.Info, text: "none"}, body: b.body, list: true}
	if len(have) > 0 {
		d.headline.text = human.Plural(len(have), "chosen", "chosen")
	}
	if len(rows) > 0 {
		d.tables = []design.Table{{Title: title, Rows: rows}}
	}
	args := func(value string) map[string]string { return map[string]string{"key": s.key, "value": value} }
	if s.adds() {
		d.fixes = append(d.fixes, health.Fix{Label: "Add by name", Say: "one that isn't listed", Special: "config:add", Args: args(""),
			Input: &health.Input{Prompt: s.name(), Arg: "value", Placeholder: s.placeholder, Kind: s.kind}})
	} else if n > 1 && slices.ContainsFunc(rows, func(r design.Line) bool { return r.Box == design.Empty }) {
		d.fixes = append(d.fixes, health.Fix{Label: "Choose all", Say: "all " + human.Plural(n, "app", "apps"), Special: "config:pick", Args: args(strings.Join(slices.Compact(slices.Sorted(slices.Values(append(all, have...)))), "\n"))})
	}
	if len(have) > 0 {
		d.fixes = append(d.fixes, health.Fix{Label: "Clear", Say: "none of them", Special: "config:unset", Args: args("")})
	}
	return d
}

// adds reports whether it can have what opsie doesn't know of: a log that
// hasn't written lately, or a port of a container that isn't there yet.
func (s setting) adds() bool { return s.key == "logs.hide" || s.key == "docker.public_ports" }

// picked is what a list setting has.
func (m *Model) picked(key string) []string {
	eff, _ := m.settingValues()
	return splitList(formatValue(eff[key]))
}

// pickable is what a list setting can have, with a few words on each, and
// what those are.
func (m *Model) pickable(key string) (rows []design.Line, title string) {
	switch key {
	case "backup.nightly", "backup.skip":
		for _, r := range m.lastBackups().Rows {
			rows = append(rows, design.Line{Name: r.Name, Text: r.Text, Side: r.Side})
		}
		return rows, "Apps"
	case "updates.apps":
		u := m.appUpdates()
		for _, p := range m.projects() {
			from, moves := registryImages(p.containers)
			if p.name == "" || !from {
				continue
			}
			row := design.Line{Name: p.name, Text: "nothing new"}
			switch run, ok := u.Last(p.name); {
			case slices.Contains(m.newImages(), p.name):
				row.Text, row.New = "a newer image is out", true
			case ok:
				row.Text = runWord(run) + " " + human.Duration(m.now.Sub(run.At)) + " ago"
			case !moves:
				row.Text = "names an exact version"
			case !m.env.Config.Images.Check:
				row.Text = "not known: image checks are off"
			}
			rows = append(rows, row)
		}
		return rows, "Apps"
	case "docker.public_ports":
		for _, c := range m.facts.Containers {
			for _, p := range health.PublicPorts(c) {
				rows = append(rows, design.Line{Name: p.Key(c.Name), Text: "open to the internet"})
			}
		}
		return rows, "Published ports"
	case "logs.hide":
		seen := map[string]bool{}
		add := func(name, say string) {
			if name != "" && !seen[name] {
				seen[name] = true
				rows = append(rows, design.Line{Name: name, Text: say})
			}
		}
		for _, l := range m.logs.lines {
			add(l.who, "wrote lately")
		}
		for _, c := range m.facts.Containers {
			add(c.Name, "container")
		}
		slices.SortFunc(rows, func(a, b design.Line) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
		return rows, "Who writes logs"
	}
	return nil, ""
}

// notPickable says what isn't in the list, and why.
func (m *Model) notPickable(key string) string {
	if key != "updates.apps" {
		return ""
	}
	var built []string
	for _, p := range m.projects() {
		if from, _ := registryImages(p.containers); p.name != "" && !from {
			built = append(built, p.name)
		}
	}
	switch n := len(built); n {
	case 0:
		return ""
	case 1:
		return built[0] + " is built on this server, so nothing new comes out for it."
	default:
		return strings.Join(built[:n-1], ", ") + " and " + built[n-1] + " are built on this server, so nothing new comes out for them."
	}
}

// pick ticks an item of the setting that's open, or takes that away. rest is
// the setting and the item.
func (m *Model) pick(id, rest string) tea.Cmd {
	key, name, _ := strings.Cut(rest, ":")
	s, ok := settingFor(key)
	if !ok || m.modal == nil {
		return nil
	}
	m.modal.link, m.modal.arrived = id, true
	special, done := "config:add", name+" is chosen for "+strings.ToLower(s.name())
	if slices.Contains(m.picked(key), name) {
		special, done = "config:remove", name+" isn't in "+strings.ToLower(s.name())+" any more"
	}
	return m.saveSetting(health.Fix{Special: special, Args: map[string]string{"key": key, "value": name}, Done: done})
}
