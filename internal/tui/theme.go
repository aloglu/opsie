package tui

import (
	"embed"
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/BurntSushi/toml"

	"github.com/aloglu/opsie/internal/health"
)

// theme holds every color and style, and the shapes things are drawn
// with. Plain text has no color of its own, so it's the terminal's, and
// opsie never paints the background.
//
// A color means one thing: accent is the selection, nav is what you can
// press (tabs, keys, links), the statuses say how things are, and the
// chart colors say how much matters: see rangeColor. Themes are data, in
// themes/*.toml and the themes folder beside config.toml.
type theme struct {
	name string
	look look

	text, muted, faint, border color.Color
	accent, accent2, nav       color.Color
	// primary is the reading that matters most in a chart, secondary the
	// one beside it, and parts tell the parts of a whole apart.
	primary, secondary            color.Color
	parts                         []color.Color
	ok, info, warn, danger, track color.Color

	bold, subtle, dim, accentText lipgloss.Style
	// navText is a link or an action; tab is the tab you're on.
	navText, tab                lipgloss.Style
	okText, infoText, warnText  lipgloss.Style
	dangerText, borderText, key lipgloss.Style
	button, buttonFocus         lipgloss.Style
	buttonDanger                lipgloss.Style
	// selected is the band across the selected row when the background
	// isn't known; backdrop is the page behind a popup.
	selected, backdrop lipgloss.Style
	// tint, surface and raised are shades a step away from the terminal's
	// background: behind the selected row, a panel and a button. They're
	// nil when the background isn't known.
	tint, surface, raised color.Color
	// bg is the terminal's background, when it's known, and ink the text
	// that goes on a color.
	bg, ink color.Color
	// flat charts are one color, whatever their readings: see rangeColor.
	flat bool
}

// look is the shapes a theme draws with: its borders, bars and charts.
type look struct {
	// The corners and sides of a card.
	tl, tr, bl, br, h, v string
	// fill and rest are the two halves of a bar.
	fill, rest string
	// bars are a chart column's heights, from empty to full.
	bars []rune
}

var blockBars = []rune(" ▁▂▃▄▅▆▇█")

// corners and barShapes are what a theme file can choose from.
var (
	corners = map[string][6]string{
		"round":  {"╭", "╮", "╰", "╯", "─", "│"},
		"square": {"┌", "┐", "└", "┘", "─", "│"},
		"double": {"╔", "╗", "╚", "╝", "═", "║"},
	}
	barShapes = map[string][2]string{
		"thin":  {"━", "─"},
		"solid": {"█", "░"},
		"block": {"▰", "▱"},
	}
)

// ground is what the colors are drawn on: a dark terminal, a light one, or
// one opsie couldn't ask.
type ground int

const (
	groundUnknown ground = iota
	groundDark
	groundLight
)

// tone is how colors are fitted to a ground: how far their lightness may
// go (lo to hi, where they still read), what text goes on a color, and
// how light the greys and borders are.
type tone struct {
	lo, hi       float64
	soft         float64
	ink          string
	grey, border float64
}

var tones = map[ground]tone{
	groundDark:    {lo: 0.62, hi: 0.90, soft: -0.13, ink: "#101010", grey: 0.68, border: 0.46},
	groundLight:   {lo: 0.36, hi: 0.60, soft: 0.12, ink: "#ffffff", grey: 0.50, border: 0.72},
	groundUnknown: {lo: 0.52, hi: 0.64, soft: -0.08, ink: "#111111", grey: 0.60, border: 0.60},
}

// ink is a theme's color as the file writes it, and what it is in OKLCH.
type ink struct {
	hex          string
	l, chroma, h float64
	// quiet is the second of two shades of one hue.
	quiet bool
	c     float64
}

func exact(hex string) ink {
	l, c, h := toOKLCH(hex)
	return ink{hex: hex, l: l, chroma: c, h: h, c: 1}
}

// themeFile is a theme as it's written: see themes/dusk.toml.
type themeFile struct {
	Name    string      `toml:"name"`
	Corners string      `toml:"corners"`
	Bars    string      `toml:"bars"`
	Colors  themeColors `toml:"colors"`
	// Light is for light terminals; what it leaves out is made from
	// Colors.
	Light themeColors `toml:"light"`
}

type themeColors struct {
	Accent, Accent2, Nav, Grey string
	OK                         string `toml:"ok"`
	Info, Warn, Danger         string
	Primary, Secondary         string
	Parts                      []string
}

// over fills what c leaves out from d.
func (c themeColors) over(d themeColors) themeColors {
	pick := func(a, b string) string {
		if validHex(a) {
			return a
		}
		return b
	}
	list := func(a, b []string) []string {
		var out []string
		for _, h := range a {
			if validHex(h) {
				out = append(out, h)
			}
		}
		if len(out) == 0 {
			return b
		}
		return out
	}
	return themeColors{
		Accent: pick(c.Accent, d.Accent), Accent2: pick(c.Accent2, d.Accent2), Nav: pick(c.Nav, d.Nav), Grey: pick(c.Grey, d.Grey),
		OK: pick(c.OK, d.OK), Info: pick(c.Info, d.Info), Warn: pick(c.Warn, d.Warn), Danger: pick(c.Danger, d.Danger),
		Primary: pick(c.Primary, d.Primary), Secondary: pick(c.Secondary, d.Secondary),
		Parts: list(c.Parts, d.Parts),
	}
}

func validHex(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

//go:embed themes/*.toml
var builtinThemes embed.FS

// themeDir is where the themes of one's own are; set from the config
// file's place when opsie starts.
var themeDir string

// readTheme is the theme called name: one opsie comes with, or a file in
// themeDir. Anything it leaves out, or a theme that can't be read, is
// dusk's.
func readTheme(name string) themeFile {
	var base themeFile
	data, _ := builtinThemes.ReadFile("themes/dusk.toml")
	toml.Decode(string(data), &base)
	if name == "dusk" || name == "" {
		return base
	}
	var f themeFile
	if data, err := builtinThemes.ReadFile("themes/" + name + ".toml"); err == nil {
		toml.Decode(string(data), &f)
	} else if themeDir == "" || strings.ContainsAny(name, `/\`) {
		return base
	} else if _, err := toml.DecodeFile(filepath.Join(themeDir, name+".toml"), &f); err != nil {
		return base
	}
	f.Name = name
	if _, ok := corners[f.Corners]; !ok {
		f.Corners = base.Corners
	}
	if _, ok := barShapes[f.Bars]; !ok {
		f.Bars = base.Bars
	}
	// A light color the theme leaves out is made from its own dark one, or
	// is dusk's when it left that out too.
	f.Light = f.Light.over(base.Light.unless(f.Colors))
	f.Colors = f.Colors.over(base.Colors)
	return f
}

// unless is c without what o sets.
func (c themeColors) unless(o themeColors) themeColors {
	drop := func(a, b string) string {
		if validHex(b) {
			return ""
		}
		return a
	}
	if len(o.Parts) > 0 {
		c.Parts = nil
	}
	return themeColors{
		Accent: drop(c.Accent, o.Accent), Accent2: drop(c.Accent2, o.Accent2), Nav: drop(c.Nav, o.Nav), Grey: drop(c.Grey, o.Grey),
		OK: drop(c.OK, o.OK), Info: drop(c.Info, o.Info), Warn: drop(c.Warn, o.Warn), Danger: drop(c.Danger, o.Danger),
		Primary: drop(c.Primary, o.Primary), Secondary: drop(c.Secondary, o.Secondary),
		Parts: c.Parts,
	}
}

func newTheme() theme { return themeNamed("dusk", groundUnknown) }

// themeNamed builds a theme for a ground. On a dark one its colors are
// as written. On a light one they're its [light] colors, and the rest are
// made from the dark ones, deepened until they read. When the ground
// isn't known, they're moved to the middle, where they read on both.
func themeNamed(name string, g ground) theme {
	f := readTheme(name)
	tn := tones[g]
	col := func(dark, light string) color.Color {
		switch {
		case g == groundLight && validHex(light):
			return lipgloss.Color(light)
		case g == groundDark:
			return lipgloss.Color(dark)
		}
		return lipgloss.Color(exact(dark).on(g, tn))
	}
	one := func(pick func(themeColors) string) color.Color { return col(pick(f.Colors), pick(f.Light)) }
	many := func(pick func(themeColors) []string) []color.Color {
		dark, light := pick(f.Colors), pick(f.Light)
		if g != groundLight || len(light) == 0 {
			light = nil
		}
		out := make([]color.Color, 0, len(dark))
		if light != nil {
			for _, h := range light {
				out = append(out, lipgloss.Color(h))
			}
			return out
		}
		for _, h := range dark {
			out = append(out, col(h, ""))
		}
		return out
	}
	return f.build(f.Name, tn, one, many)
}

// build makes the theme from its colors, as one and many give them.
func (f themeFile) build(name string, tn tone, one func(func(themeColors) string) color.Color, many func(func(themeColors) []string) []color.Color) theme {
	c := corners[f.Corners]
	b := barShapes[f.Bars]
	// The greys keep the theme's grey's hue and strength, at the ground's
	// lightness.
	gi := exact(one2hex(one(func(c themeColors) string { return c.Grey })))
	shade := func(l float64) color.Color { return lipgloss.Color(oklch(l, min(gi.chroma, 0.04), gi.h)) }
	t := theme{
		name:      name,
		look:      look{c[0], c[1], c[2], c[3], c[4], c[5], b[0], b[1], blockBars},
		text:      lipgloss.NoColor{},
		muted:     one(func(c themeColors) string { return c.Grey }),
		border:    shade(tn.border),
		track:     shade(tn.border),
		accent:    one(func(c themeColors) string { return c.Accent }),
		accent2:   one(func(c themeColors) string { return c.Accent2 }),
		nav:       one(func(c themeColors) string { return c.Nav }),
		ok:        one(func(c themeColors) string { return c.OK }),
		info:      one(func(c themeColors) string { return c.Info }),
		warn:      one(func(c themeColors) string { return c.Warn }),
		danger:    one(func(c themeColors) string { return c.Danger }),
		primary:   one(func(c themeColors) string { return c.Primary }),
		secondary: one(func(c themeColors) string { return c.Secondary }),
		parts:     many(func(c themeColors) []string { return c.Parts }),
	}
	t.faint = t.muted
	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	t.bold = lipgloss.NewStyle().Bold(true)
	t.subtle = fg(t.muted)
	t.dim = fg(t.faint)
	t.accentText = fg(t.accent)
	t.okText = fg(t.ok)
	t.infoText = fg(t.info)
	t.warnText = fg(t.warn)
	t.dangerText = fg(t.danger)
	t.borderText = fg(t.border)
	t.navText = fg(t.nav)
	t.tab = fg(t.nav).Bold(true).Underline(true)
	t.key = fg(t.nav).Bold(true)
	t.backdrop = fg(t.border).Faint(true)
	on := lipgloss.Color(tn.ink)
	t.ink = on
	t.button = lipgloss.NewStyle().Foreground(on).Background(t.muted).Padding(0, 1)
	t.buttonDanger = lipgloss.NewStyle().Foreground(on).Background(t.danger).Bold(true).Padding(0, 1)
	t.buttonFocus = lipgloss.NewStyle().Foreground(on).Background(t.accent).Bold(true).Padding(0, 1)
	t.selected = lipgloss.NewStyle().Foreground(on).Background(t.muted)
	return t
}

// one2hex is a color as #rrggbb.
func one2hex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

// part is the color of the i-th part of a whole.
func (t theme) part(i int) color.Color {
	if len(t.parts) == 0 {
		return t.primary
	}
	return t.parts[i%len(t.parts)]
}

// rangeColor is the color of a reading at pct, where it warns at warn and
// is in trouble at crit: the theme's primary color up to the warning, warn
// past it and danger past the problem line. A chart's column or a bar is
// one color, for how high it went, so the times something went past its
// line stand out whole; flat (the charts.levels setting off) has them all
// the primary color. It's the same for every reading on every page.
func (t theme) rangeColor(pct, warn, crit float64) color.Color {
	switch {
	case t.flat:
	case crit > 0 && pct >= crit:
		return t.danger
	case warn > 0 && pct >= warn:
		return t.warn
	}
	return t.primary
}

// levelColor is the color of a reading's number: the terminal's own text
// until it passes the warning, then warn's, then danger's.
func (t theme) levelColor(pct, warn, crit float64) color.Color {
	switch {
	case crit > 0 && pct >= crit:
		return t.danger
	case warn > 0 && pct >= warn:
		return t.warn
	}
	return t.text
}

// over gives the theme its shades of the terminal's background. bg is what
// the terminal says it is, or nil for what's usual on the ground.
func (t theme) over(bg color.Color, g ground) theme {
	if g == groundUnknown {
		return t
	}
	far := lipgloss.Color("#ffffff")
	if g == groundLight {
		far = lipgloss.Color("#1a1c22")
	}
	if bg == nil {
		bg = lipgloss.Color("#15171c")
		if g == groundLight {
			bg = lipgloss.Color("#ffffff")
		}
	}
	t.bg = bg
	// The selection is a lift of the ground itself, neither a color nor a
	// shade of one, with the accent's bar at its edge: it reads in any
	// terminal, rounded to 256 colors or not, and leaves the colors for
	// what they mean.
	t.tint = blend(bg, far, 0.13)
	t.surface = blend(bg, far, 0.07)
	t.raised = blend(bg, far, 0.17)
	t.button = lipgloss.NewStyle().Background(t.raised).Padding(0, 1)
	t.buttonDanger = t.buttonDanger.Bold(true)
	return t
}

// on is a scheme's color on a ground. On a dark one it's the color as
// the scheme has it. The schemes are all made for dark backgrounds, so on
// any other the color keeps its hue and is moved to where the ground's
// tone says colors read, the lighter ones staying the lighter ones.
func (i ink) on(g ground, tn tone) string {
	l, c := i.l, i.chroma
	if g != groundDark {
		const from, to = 0.50, 0.95
		l = tn.lo + (min(max(l, from), to)-from)/(to-from)*(tn.hi-tn.lo)
		if c > 0.04 {
			// A pastel that's made deep goes muddy without more color.
			c = max(c, 0.11)
		}
	} else if !i.quiet {
		return i.hex
	}
	if i.quiet {
		// The quieter shade goes towards the ground, unless the color is
		// already as near to it as reads.
		lo, hi := tn.lo, tn.hi
		if g == groundDark {
			lo, hi = 0.50, 0.95
		}
		was := l
		if l+tn.soft < lo || l+tn.soft > hi {
			l -= tn.soft
		} else {
			l += tn.soft
		}
		l = min(max(l, lo), hi)
		if math.Abs(l-was) < 0.08 {
			// No room to be lighter or darker, so it's weaker instead.
			c *= 0.5
		}
	}
	return oklch(l, c*i.c, i.h)
}

// toOKLCH is the lightness, chroma and hue of an sRGB color written as
// #rrggbb.
func toOKLCH(hex string) (l, c, h float64) {
	var r8, g8, b8 int
	fmt.Sscanf(hex, "#%02x%02x%02x", &r8, &g8, &b8)
	lin := func(v int) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, b := lin(r8), lin(g8), lin(b8)
	l_ := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m_ := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s_ := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	l = 0.2104542553*l_ + 0.7936177850*m_ - 0.0040720468*s_
	a := 1.9779984951*l_ - 2.4285922050*m_ + 0.4505937099*s_
	bb := 0.0259040371*l_ + 0.7827717662*m_ - 0.8086757660*s_
	h = math.Atan2(bb, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return l, math.Hypot(a, bb), h
}

// oklch is the sRGB color, as #rrggbb, of a lightness (0–1), a chroma
// (strength, about 0–0.3) and a hue in degrees. Colors too strong for a
// screen are weakened until they fit, keeping their lightness and hue.
func oklch(l, c, h float64) string {
	rad := h * math.Pi / 180
	for ; ; c -= 0.004 {
		if c < 0 {
			c = 0
		}
		a, b := c*math.Cos(rad), c*math.Sin(rad)
		l_ := l + 0.3963377774*a + 0.2158037573*b
		m_ := l - 0.1055613458*a - 0.0638541728*b
		s_ := l - 0.0894841775*a - 1.2914855480*b
		l3, m3, s3 := l_*l_*l_, m_*m_*m_, s_*s_*s_
		rgb := [3]float64{
			4.0767416621*l3 - 3.3077115913*m3 + 0.2309699292*s3,
			-1.2684380046*l3 + 2.6097574011*m3 - 0.3413193965*s3,
			-0.0041960863*l3 - 0.7034186147*m3 + 1.7076147010*s3,
		}
		fits := true
		for _, v := range rgb {
			if v < -0.0005 || v > 1.0005 {
				fits = false
			}
		}
		if !fits && c > 0 {
			continue
		}
		var out [3]int
		for i, v := range rgb {
			v = min(max(v, 0), 1)
			if v <= 0.0031308 {
				v *= 12.92
			} else {
				v = 1.055*math.Pow(v, 1/2.4) - 0.055
			}
			out[i] = int(math.Round(v * 255))
		}
		return fmt.Sprintf("#%02x%02x%02x", out[0], out[1], out[2])
	}
}

// statusIcon is the mark in front of a checklist line. Each status has its
// own shape as well as color, so it reads without color too.
func (t theme) statusIcon(s health.Status) string {
	switch s {
	case health.Crit:
		return t.dangerText.Bold(true).Render("✗")
	case health.Warn:
		return t.warnText.Bold(true).Render("▲")
	case health.Unknown:
		return t.dim.Render("?")
	case health.Info:
		return t.infoText.Render("●")
	}
	return t.okText.Render("✓")
}

func (t theme) statusColor(s health.Status) color.Color {
	switch s {
	case health.Crit:
		return t.danger
	case health.Warn:
		return t.warn
	case health.Info:
		return t.info
	case health.Unknown:
		return t.faint
	}
	return t.ok
}

// gradient colors each character of s along accent → accent2.
func (t theme) gradient(s string, bold bool) string {
	if _, none := t.accent.(lipgloss.NoColor); none {
		if bold {
			return t.bold.Render(s)
		}
		return s
	}
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		frac := 0.0
		if len(runes) > 1 {
			frac = float64(i) / float64(len(runes)-1)
		}
		style := lipgloss.NewStyle().Foreground(blend(t.accent, t.accent2, frac))
		if bold {
			style = style.Bold(true)
		}
		if r == ' ' {
			b.WriteRune(r)
			continue
		}
		b.WriteString(style.Render(string(r)))
	}
	return b.String()
}

func blend(a, b color.Color, frac float64) color.Color {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	mix := func(x, y uint32) uint8 {
		return uint8((float64(x>>8)*(1-frac) + float64(y>>8)*frac) + 0.5)
	}
	return color.RGBA{R: mix(ar, br), G: mix(ag, bg), B: mix(ab, bb), A: 255}
}

// wordmark is the small name in the header.
func (t theme) wordmark() string { return t.gradient("opsie", true) }

var bigWordmark = []string{
	"█▀█ █▀█ █▀▀ █ █▀▀",
	"█▄█ █▀▀ ▄▄█ █ ██▄",
}

// bigWordmark is the two-line logo shown when installing and updating.
func (t theme) bigWordmark() []string {
	out := make([]string, len(bigWordmark))
	for i, line := range bigWordmark {
		out[i] = t.gradient(line, false)
	}
	return out
}

// solid is row on c itself: the banner, selected, in the color of how bad
// things are. Text that reads on c keeps its color; text that wouldn't is
// given whichever of the theme's ink and the ground's own text reads best
// on c, so a warn-colored name on warn doesn't vanish and the rest stays
// as it was.
func (t theme) solid(c color.Color, row string) string {
	plain := t.plainText()
	bgSeq := sgrColor(48, c)
	fgSeq := func(fg color.Color) string { return sgrColor(38, t.readable(fg, c)) }
	start := "\x1b[" + bgSeq + ";" + fgSeq(plain) + "m"
	var b strings.Builder
	b.WriteString(start)
	for len(row) > 0 {
		at := strings.Index(row, "\x1b[")
		if at < 0 {
			b.WriteString(row)
			break
		}
		b.WriteString(row[:at])
		row = row[at+2:]
		end := strings.IndexByte(row, 'm')
		if end < 0 {
			break
		}
		params := strings.Split(row[:end], ";")
		row = row[end+1:]
		var out []string
		for i := 0; i < len(params); i++ {
			switch p := params[i]; {
			case p == "" || p == "0":
				out = append(out, "0", bgSeq, fgSeq(plain))
			case p == "39":
				out = append(out, fgSeq(plain))
			case (p == "38" || p == "48") && i+4 < len(params) && params[i+1] == "2":
				var rgb [3]uint8
				for k := range rgb {
					fmt.Sscan(params[i+2+k], &rgb[k])
				}
				if p == "38" {
					out = append(out, fgSeq(color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}))
				}
				i += 4
			case p == "49":
			default:
				out = append(out, p)
			}
		}
		b.WriteString("\x1b[" + strings.Join(out, ";") + "m")
	}
	b.WriteString("\x1b[m")
	return b.String()
}

// plainText is the color of text that has none of its own: the ground's,
// or ink when the ground isn't known.
func (t theme) plainText() color.Color {
	switch {
	case t.bg == nil:
		return t.ink
	case luminance(t.bg) > 0.5:
		return lipgloss.Color("#1a1c22")
	}
	return lipgloss.Color("#ffffff")
}

// readable is fg if it reads on c, or else the one of the theme's ink, the
// ground's own text and the ground itself that reads best on it, or black
// or white if none of those do.
func (t theme) readable(fg, c color.Color) color.Color {
	if contrast(fg, c) >= minContrast {
		return fg
	}
	best := t.ink
	if alt := t.plainText(); contrast(alt, c) > contrast(best, c) {
		best = alt
	}
	if t.bg != nil && contrast(t.bg, c) > contrast(best, c) {
		best = t.bg
	}
	// When none of the theme's own read, black or white will.
	for _, far := range []color.Color{color.Black, color.White} {
		if contrast(best, c) < minContrast && contrast(far, c) > contrast(best, c) {
			best = far
		}
	}
	return best
}

// minContrast is how far apart text and what it's on must be to read.
const minContrast = 4.5

func sgrColor(kind int, c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("%d;2;%d;%d;%d", kind, r>>8, g>>8, b>>8)
}

// luminance is c's relative luminance, and contrast the ratio between two.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		x := float64(v>>8) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}
