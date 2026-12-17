package tui

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/term"

	"github.com/aloglu/opsie/internal/app"
	"github.com/aloglu/opsie/internal/config"
	"github.com/aloglu/opsie/internal/health"
)

// askGround asks the terminal whether its background is dark or light. It
// only asks a real terminal, since the question is typed into it.
func askGround() ground {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return groundUnknown
	}
	if lipgloss.HasDarkBackground(os.Stdin, os.Stdout) {
		return groundDark
	}
	return groundLight
}

// useThemes lets env's own themes be chosen: the files in the themes
// folder beside its config file.
func useThemes(env *app.Env) { themeDir = config.ThemeDir(env.Paths.ConfigFile()) }

// PrintThemes shows a sample of each theme, for picking one: a card in its
// shapes, its statuses, how a chart ranks what it shows, how a reading
// turns past its warning, and the parts of a whole.
func PrintThemes(env *app.Env) error {
	useThemes(env)
	g := askGround()
	var b strings.Builder
	b.WriteString("\n")
	sample := []float64{12, 30, 22, 48, 70, 55, 90, 64, 38, 20, 44, 86, 97}
	for _, name := range config.ThemeNames(themeDir) {
		cfg := env.Config
		cfg.Theme = name
		t := themeOn(cfg, g)
		badge := ""
		if name == env.Config.Theme {
			badge = t.okText.Render("in use")
		}
		paint := func(c colorT, s string) string { return lipgloss.NewStyle().Foreground(c).Render(s) }
		bar, legend := t.stackBar([]barPart{{name: "one", size: 5, c: t.part(0)}, {name: "two", size: 3, c: t.part(1)}, {name: "three", size: 2, c: t.part(2)}, {name: "rest", size: 2, c: t.muted, other: true}, {name: "free", size: 4, free: true}}, 46)
		chart := t.chart(sample, len(sample), 3, 100, func(v float64) colorT { return t.rangeColor(v, 80, 95) })
		body := []string{
			t.tab.Render("1 Page") + "   " + t.dim.Render("2 ") + t.subtle.Render("Page") + "   " + t.key.Render("⏎") + " " + t.subtle.Render("open") + "   " + t.navText.Render("Link ›"),
			t.highlight(fit(" A selected row", 46)),
			t.statusIcon(health.OK) + " " + t.statusIcon(health.Info) + " " + t.statusIcon(health.Warn) + " " + t.statusIcon(health.Crit) + "   " + paint(t.primary, "━━ primary") + "  " + paint(t.secondary, "━━ secondary"),
		}
		for i, row := range chart {
			if i == len(chart)-1 {
				row += "  " + t.rangeGauge(90, 30, 80, 95)
			}
			body = append(body, row)
		}
		body = append(body, bar)
		body = append(body, legend...)
		body = append(body, t.buttonFocus.Render("r Restart")+" "+t.button.Render("l Logs")+" "+t.buttonDanger.Render("x Remove"))
		card := t.frame(name, badge, body, 50)
		for _, line := range card.lines {
			b.WriteString("  " + line + "\n")
		}
	}
	b.WriteString("\n  " + "Pick one in " + tildePath(env.Paths.ConfigFile()) + ", or in Settings. To make your own, copy a theme\n")
	b.WriteString("  into " + tildePath(themeDir) + "/<name>.toml and change what you like:\n\n")
	b.WriteString("      " + themeOn(env.Config, g).key.Render(`theme = "dusk"`) + "\n\n")
	_, err := lipgloss.Fprint(env.Out, b.String())
	return err
}
