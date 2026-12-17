package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/aloglu/opsie/internal/health"
	"github.com/aloglu/opsie/internal/human"
)

// A detail view is drawn in one of four places: on all of a phone's
// screen, in a popup over the page, in a drawer beside the item it's
// about on a wide screen, and on Apps always beside the list.

// --- letters ---

// usual are the letters of the actions that come up most, so each is the
// same everywhere.
var usual = map[string]string{
	"logs": "l", "restart": "r", "restart all": "r", "update": "u", "stop": "s", "stop all": "s",
	"start": "a", "start all": "a", "shell": "e", "remove": "x", "delete": "x",
	"backups": "b", "back up now": "b", "folder": "o", "tomorrow": "z",
}

// taken are the letters that move around in a detail view, and the m of
// More.
const taken = "hjkmq"

// letters gives each action a letter: the usual one, or the first of its
// name that's free. The rest get none.
func letters(fixes []health.Fix) []string {
	out := make([]string, len(fixes))
	used := map[string]bool{}
	for _, r := range taken {
		used[string(r)] = true
	}
	for i, f := range fixes {
		if k := usual[strings.ToLower(f.Label)]; k != "" && !used[k] {
			out[i], used[k] = k, true
		}
	}
	for i, f := range fixes {
		if out[i] != "" {
			continue
		}
		name := strings.ToLower(f.Label)
		var try []rune
		for _, word := range strings.Fields(name) {
			try = append(try, []rune(word)[0])
		}
		for _, r := range append(try, []rune(name)...) {
			if k := string(r); r < unicode.MaxASCII && unicode.IsLetter(r) && !used[k] {
				out[i], used[k] = k, true
				break
			}
		}
	}
	return out
}

// --- the view itself ---

// place is how a detail view is laid out where it's drawn.
type place struct {
	// inner and h are the room it has.
	inner, h int
	// onTop puts the buttons above the text, where they stay put as the
	// selection beside them changes; otherwise they're under it.
	onTop bool
	// thumbs makes the buttons big enough for one.
	thumbs bool
	// live is false for a view that's only looked at: nothing in it is
	// chosen yet.
	live bool
}

// panel lays a detail view out in at most p.h lines. Its hits are relative
// to the first of them.
func (m *Model) panel(d *modal, p place) (title string, body []string, hits []hit) {
	t := m.th
	inner := p.inner
	content := m.detailFor(d.key, inner)

	var text []string
	if content.headline != "" {
		text = append(text, fit(content.headline, inner), "")
	}
	if d.stage == stageConfirm {
		// What's about to happen is what matters now.
		text = append(text, m.confirmText(d.fix, inner)...)
	} else {
		text = append(text, content.body...)
	}
	if d.err != "" {
		text = append(text, "")
		for _, line := range wrap("✗ "+d.err, inner) {
			text = append(text, t.dangerText.Render(line))
		}
	}
	switch d.stage {
	case stageCountdown:
		text = append(text, "", t.warnText.Bold(true).Render(fmt.Sprintf("%s in %d…", d.fix.Label, d.count)))
	case stageInput:
		in := d.fix.Input
		text = append(text, "")
		for _, line := range wrap(in.Prompt, inner) {
			text = append(text, t.bold.Render(line))
		}
		d.input.SetWidth(max(inner-3, 4))
		text = append(text, d.input.View())
		if note, _ := checkInput(in.Kind, strings.TrimSpace(d.input.Value())); note != "" {
			for _, line := range wrap(note, inner) {
				text = append(text, t.okText.Render(line))
			}
		}
	case stageRunning:
		working := "Working…"
		if since := time.Since(d.started); since >= 3*time.Second {
			working = "Working… " + human.Duration(since)
		}
		text = append(text, "", t.subtle.Render(d.fix.Label+": "+working))
		step := m.moving().doing()
		if step == "" {
			step = m.steps.doing()
		}
		if step != "" {
			text = append(text, t.dim.Render(fit(step, inner)))
		}
	}

	btns := m.buttonsOf(d)
	if p.live {
		if d.stage == stageView && (!d.drawn || d.shown != stageView) {
			// Arriving at the actions, start on a harmless one, so a quick
			// Enter can't head for anything drastic.
			d.focus = safeButton(btns)
		}
		d.shown, d.drawn = d.stage, true
		d.focus = min(d.focus, max(len(btns)-1, 0))
	}

	// The links are part of the text; the rest are buttons.
	n := len(btns)
	if d.stage == stageView {
		n -= len(content.links)
	}
	links := btns[n:]
	linkAt := 0
	if len(links) > 0 {
		if len(text) > 0 {
			text = append(text, "")
		}
		text = append(text, t.heading(content.linksTitle, "", inner, false))
		linkAt = len(text)
		for i, l := range content.links {
			line := fit(l.line, inner)
			if p.live && d.focus == n+i {
				line = t.highlight(fit(" "+ansi.Cut(line, 0, inner-1), inner))
			}
			text = append(text, line)
		}
	}

	if d.stage == stageView && len(content.after) > 0 {
		text = append(append(text, ""), content.after...)
	}

	// On a view that's only looked at, the buttons that fit in a row are
	// there with their letters, and the rest behind the last of them.
	shown := btns[:n]
	focus := d.focus
	if !p.live {
		shown, focus = m.quickButtons(content, inner), -1
	}
	var btnLines []string
	var spots []btnSpot
	menuTop, head := 0, 0
	if len(shown) > 0 {
		if p.thumbs {
			btnLines, spots = m.thumbButtons(shown, inner, focus, p.h/2)
		}
		if btnLines == nil {
			btnLines, spots = m.buttonRow(shown, inner, focus)
		}
		if btnLines == nil {
			btnLines, spots, menuTop = m.buttonMenu(shown, inner, max(p.h/2, 3), focus)
			head = 1
		}
	}
	rows := 0
	for _, sp := range spots {
		rows = max(rows, sp.y+1)
	}
	if p.live {
		d.spots = append([]btnSpot{}, spots...)
		// The links are rows above the buttons, or below them.
		if p.onTop {
			for i := range links {
				d.spots = append(d.spots, btnSpot{y: rows + i, w: inner})
			}
		} else {
			for i := range links {
				d.spots = append(d.spots, btnSpot{y: i - len(links), w: inner})
			}
		}
		d.rows = rows + len(links)
	}

	// The text scrolls; the buttons stay put.
	room := p.h - len(btnLines)
	if len(btnLines) > 0 {
		room--
	}
	room = max(room, 1)
	maxScroll := max(len(text)-room, 0)
	if p.live && d.focus >= n && d.focus != d.was {
		row := linkAt + d.focus - n
		d.scroll = min(max(d.scroll, row-room+2), row)
	}
	d.was = d.focus
	d.scroll = min(max(d.scroll, 0), maxScroll)
	visible := append([]string{}, text[d.scroll:min(d.scroll+room, len(text))]...)
	if d.scroll < maxScroll {
		visible[len(visible)-1] = t.dim.Render("↓ more")
	}
	textTop, btnTop := 0, len(visible)
	if len(btnLines) > 0 {
		btnTop++
	}
	switch {
	case len(btnLines) == 0:
		body = visible
	case p.onTop:
		btnTop, textTop = 0, len(btnLines)+1
		body = append(append(append(body, btnLines...), ""), visible...)
	default:
		body = append(append(append(body, visible...), ""), btnLines...)
	}
	for i, l := range links {
		row := linkAt + i - d.scroll
		if row < 0 || row >= len(visible) || (d.scroll < maxScroll && row == len(visible)-1) {
			continue
		}
		hits = append(hits, hit{x: 0, y: textTop + row, w: inner, h: 1, click: func(m *Model) tea.Cmd { return m.pressOn(d, l) }})
	}
	for i, sp := range spots {
		// Menu rows scrolled out of sight can't be tapped.
		row := sp.top
		if head > 0 {
			row = sp.y - menuTop + head
			if row < head || row >= len(btnLines) {
				continue
			}
		}
		b := shown[i]
		hits = append(hits, hit{x: sp.x, y: btnTop + row, w: sp.w, h: max(sp.h, 1), click: func(m *Model) tea.Cmd { return m.pressOn(d, b) }})
	}
	return content.title, body, hits
}

// pressOn presses a button of a view that may only be looked at so far,
// which opens it first.
func (m *Model) pressOn(d *modal, b button) tea.Cmd {
	if m.modal == nil && b.line != "" {
		m.modal = &modal{key: d.key}
	}
	return b.press(m)
}

// confirmText is what an action is about to do, for deciding whether to
// go ahead.
func (m *Model) confirmText(f health.Fix, inner int) []string {
	t := m.th
	if steps, after := m.stepsOf(f); len(steps) > 0 {
		out := []string{t.bold.Render("What will happen"), ""}
		for i, s := range steps {
			lines := wrap(s.about, max(inner-16, 10))
			for j, line := range lines {
				head := strings.Repeat(" ", 16)
				if j == 0 {
					head = t.accentText.Render(fmt.Sprint(i+1)) + "  " + t.bold.Render(fit(s.name, 12)) + " "
				}
				out = append(out, head+t.subtle.Render(line))
			}
		}
		out = append(out, "")
		out = append(out, wrap(after, inner)...)
		if hand := m.byHand(f); len(hand) > 0 {
			out = append(out, "", t.heading("Same thing by hand", "", inner, false))
			for _, line := range hand {
				out = append(out, t.subtle.Render(fit(line, inner)))
			}
		}
		return out
	}
	var out []string
	for _, line := range wrap(f.Confirm, inner) {
		out = append(out, t.warnText.Bold(true).Render(line))
	}
	return out
}

// shift moves hits by x and y.
func shift(hits []hit, x, y int) []hit {
	for i := range hits {
		hits[i].x += x
		hits[i].y += y
	}
	return hits
}

func blankLines(w, h int) []string {
	out := make([]string, h)
	for i := range out {
		out[i] = strings.Repeat(" ", w)
	}
	return out
}

// fullPanel is a detail view on all of the screen.
func (m *Model) fullPanel(w, h, top int) []string {
	const pad = 1
	title, body, hits := m.panel(m.modal, place{inner: w - 2*pad, h: h - 1, thumbs: h >= tallFrom-6, live: true})
	out := blankLines(w, h)
	out[0] = " " + m.th.heading(title, "", w-2, true) + " "
	for i, line := range body {
		if i+1 < h {
			out[i+1] = " " + fit(line, w-2) + " "
		}
	}
	m.hits = append(m.hits, shift(hits, pad, top+1)...)
	return out
}

// popup draws the detail view over bg, the page behind it, which is
// dimmed so the popup stands out. Tapping outside the popup closes it.
func (m *Model) popup(bg []string, w, h, top int) []string {
	cw := min(w-2, 78)
	title, body, hits := m.panel(m.modal, place{inner: cw - 4, h: h - 2, live: true})
	return m.float(bg, m.th.frame(title, "", body, cw), hits, w, h, top, func(m *Model) tea.Cmd { return m.modalKey("esc") })
}

// float draws box in the middle of a dimmed page, with hits that are
// relative to what's inside it. A tap beside it calls leave.
func (m *Model) float(bg []string, box block, hits []hit, w, h, top int, leave func(m *Model) tea.Cmd) []string {
	t := m.th
	cw := box.w
	x0 := (w - cw) / 2
	// Centered, a little above the middle where the eye goes first.
	y0 := max((h-len(box.lines))*2/5, 0)
	out := make([]string, h)
	for i := range out {
		plain := ""
		if i < len(bg) {
			plain = ansi.Strip(bg[i])
		}
		plain = fit(plain, w)
		if i < y0 || i >= y0+len(box.lines) {
			out[i] = t.backdrop.Render(plain)
			continue
		}
		left := t.backdrop.Render(ansi.Cut(plain, 0, x0))
		right := t.backdrop.Render(ansi.Cut(plain, x0+cw, w))
		out[i] = fit(left+box.lines[i-y0]+right, w)
	}
	// Taps beside it close it; its own hits come after, so they win where
	// they overlap.
	m.hits = append(m.hits, hit{x: 0, y: top, w: w, h: h, click: leave},
		hit{x: x0, y: top + y0, w: cw, h: len(box.lines), click: func(*Model) tea.Cmd { return nil }})
	m.hits = append(m.hits, shift(hits, x0+2, top+y0+1)...)
	return out
}

// paneMin is the least room a detail view beside the page needs.
const paneMin = 40

// drawer draws the detail view beside the item it's about, over the other
// side of the page. The rest of the page can still be tapped.
func (m *Model) drawer(w, h, top int) []string {
	mark := len(m.hits)
	bg := m.page(w, h, top)
	// The side with more room beside the item; the right for one as wide
	// as the page.
	x, pw := w/2, w-w/2
	if s := m.spot(); s != nil {
		after, before := w-(s.x+s.w), s.x-1
		switch {
		case after >= before && after >= paneMin:
			x, pw = w-after, after
		case before > after && before >= paneMin:
			x, pw = 0, before
		}
	}
	if pw < paneMin {
		m.hits = m.hits[:mark]
		return m.popup(bg, w, h, top)
	}
	// What the drawer covers can't be tapped.
	m.hits = append(m.hits, hit{x: x, y: top, w: pw, h: h, click: func(*Model) tea.Cmd { return nil }})
	lines := m.pane(m.modal, pw, h, x, top, x == 0, true)
	for i := range bg {
		bg[i] = fit(ansi.Cut(bg[i], 0, x)+lines[i]+ansi.Cut(bg[i], x+pw, w), w)
	}
	return bg
}

// pane is a detail view in a column of its own, pw wide, with a line
// between it and the page: on its right when it's on the left side.
func (m *Model) pane(d *modal, pw, h, x, top int, left, live bool) []string {
	t := m.th
	inner := pw - 4
	title, body, hits := m.panel(d, place{inner: inner, h: h - 2, onTop: true, live: live})
	edge := t.borderText.Render("│")
	if live {
		edge = t.accentText.Render("│")
	}
	out := make([]string, h)
	for i := range out {
		line := ""
		switch {
		case i == 0:
			line = t.bold.Render(title)
		case i >= 2 && i-2 < len(body):
			line = body[i-2]
		}
		line = fit(line, inner)
		if left {
			out[i] = " " + line + "  " + edge
		} else {
			out[i] = " " + edge + " " + line + " "
		}
	}
	dx := 3
	if left {
		dx = 1
	}
	m.hits = append(m.hits, shift(hits, x+dx, top+2)...)
	return out
}

// --- buttons ---

// buttonRow lays the buttons out side by side, or returns nil when they
// don't all fit in one row.
func (m *Model) buttonRow(btns []button, inner, focus int) ([]string, []btnSpot) {
	t := m.th
	if len(btns) == 0 {
		return nil, nil
	}
	line, x := "", 0
	var spots []btnSpot
	for i, b := range btns {
		p := t.pill(b.label, b.key, i == focus, b.danger && !b.calm)
		pw := lipgloss.Width(p)
		if i > 0 {
			line += strings.Repeat(" ", btnGap)
			x += btnGap
		}
		spots = append(spots, btnSpot{x: x, w: pw, h: 1})
		line += p
		x += pw
	}
	if x > inner {
		return nil, nil
	}
	return []string{line}, spots
}

// thumbButtons lays the buttons out in rows of two or three, each three
// lines tall, or returns nil when they'd take more than maxRows lines.
func (m *Model) thumbButtons(btns []button, inner, focus, maxRows int) (lines []string, spots []btnSpot) {
	t := m.th
	longest := 0
	for _, b := range btns {
		longest = max(longest, lipgloss.Width(b.label))
	}
	cols := 1
	for c := 3; c > 1; c-- {
		if len(btns) >= c && (inner-btnGap*(c-1))/c >= longest+2 {
			cols = c
			break
		}
	}
	widths := split(inner, cols, btnGap)
	// Two or three that are too different for even columns can still share
	// a row, each as wide as its name asks for.
	if n := len(btns); n > 1 && n <= 3 && cols < n {
		spare := inner - btnGap*(n-1)
		for _, b := range btns {
			spare -= lipgloss.Width(b.label) + 2
		}
		if spare >= 0 {
			cols, widths = n, split(spare, n, 0)
			for i, b := range btns {
				widths[i] += lipgloss.Width(b.label) + 2
			}
		}
	}
	rows := (len(btns) + cols - 1) / cols
	if rows*4-1 > maxRows {
		return nil, nil
	}
	for r := 0; r < rows; r++ {
		if r > 0 {
			lines = append(lines, "")
		}
		top := len(lines)
		var row [3]string
		x := 0
		for c := 0; c < cols && r*cols+c < len(btns); c++ {
			i := r*cols + c
			b, w := btns[i], widths[c]
			if c > 0 {
				for k := range row {
					row[k] += strings.Repeat(" ", btnGap)
				}
				x += btnGap
			}
			side := (w - 2 - lipgloss.Width(b.label)) / 2
			name := fit(strings.Repeat(" ", max(side, 0))+b.label, w-2)
			for k := range row {
				text := strings.Repeat(" ", w-2)
				if k == 1 {
					text = name
				}
				row[k] += t.pill(text, "", i == focus, b.danger && !b.calm)
			}
			spots = append(spots, btnSpot{x: x, y: r, w: w, top: top, h: 3})
			x += w
		}
		lines = append(lines, row[:]...)
	}
	return lines, spots
}

// buttonMenu lays the buttons out as a menu under a rule: one per line,
// or in two or three even columns when there's room for their labels. The
// chosen one gets the selection band across its cell. At most maxRows of
// it show at once, the ones around the chosen button; top is the first
// row showing.
func (m *Model) buttonMenu(btns []button, inner, maxRows, focus int) (lines []string, spots []btnSpot, top int) {
	t := m.th
	const keyW, cellGap = 4, 2
	longest := 0
	for _, b := range btns {
		longest = max(longest, lipgloss.Width(b.label))
	}
	cols := 1
	for c := 3; c > 1; c-- {
		// Columns are for menus long enough to need them.
		if (inner-cellGap*(c-1))/c >= longest+keyW+2 && len(btns) > c+1 {
			cols = c
			break
		}
	}
	cellW := (inner - cellGap*(cols-1)) / cols
	rows := (len(btns) + cols - 1) / cols
	for i := range btns {
		spots = append(spots, btnSpot{x: (i % cols) * (cellW + cellGap), y: i / cols, w: cellW, h: 1})
	}
	if rows > maxRows {
		top = min(max(focus/cols-maxRows/2, 0), rows-maxRows)
	}
	shown := min(rows, maxRows)

	rule := strings.Repeat("─", inner)
	if note := map[[2]bool]string{{true, false}: " ↑ more ", {false, true}: " ↓ more ", {true, true}: " ↑↓ more "}[[2]bool{top > 0, top+shown < rows}]; note != "" {
		rule = strings.Repeat("─", max(inner-lipgloss.Width(note)-2, 0)) + note + "──"
	}
	lines = append(lines, t.borderText.Render(fit(rule, inner)))
	for r := top; r < top+shown; r++ {
		line := ""
		for c := 0; c < cols; c++ {
			i := r*cols + c
			if c > 0 {
				line += strings.Repeat(" ", cellGap)
			}
			if i >= len(btns) {
				line += strings.Repeat(" ", cellW)
				continue
			}
			b := btns[i]
			key := fit(b.key, keyW)
			label := ansi.Truncate(b.label, max(cellW-keyW-2, 1), "…")
			cell := fit(" "+key+label, cellW)
			switch {
			case i == focus && b.danger && !b.calm:
				line += t.buttonDanger.Padding(0).Render(cell)
			case i == focus:
				line += t.buttonFocus.Padding(0).Render(cell)
			case b.danger && !b.calm:
				line += " " + t.key.Render(key) + t.dangerText.Render(fit(label, cellW-keyW-1))
			default:
				line += " " + t.key.Render(key) + fit(label, cellW-keyW-1)
			}
		}
		lines = append(lines, line)
	}
	return lines, spots, top
}
