package tui

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	colorful "github.com/lucasb-eyer/go-colorful"
)

// ---------------------------------------------------------------- themes


// Theme is a named accent color with a variant for dark and light terminals.
type Theme struct {
	Name        string
	Dark, Light string
}

// Themes are the built-in presets; the first one is the default.
var Themes = []Theme{
	{"cyan", "#22D3EE", "#0E7490"},
	{"blue", "#60A5FA", "#1D4ED8"},
	{"green", "#4ADE80", "#15803D"},
	{"purple", "#A78BFA", "#6D28D9"},
	{"pink", "#F472B6", "#BE185D"},
	{"orange", "#FB923C", "#C2410C"},
	{"mono", "#E5E7EB", "#111827"},
}

// ThemeNames lists the preset names.
func ThemeNames() []string {
	out := make([]string, len(Themes))
	for i, t := range Themes {
		out[i] = t.Name
	}
	return out
}

var (
	current  = Themes[0]
	darkOnce sync.Once
	darkBg   = true
)

func isDark() bool {
	darkOnce.Do(func() { darkBg = lipgloss.HasDarkBackground() })
	return darkBg
}

// pick returns the dark or light variant for the current terminal.
func pick(dark, light string) string {
	if isDark() {
		return dark
	}
	return light
}

// SetTheme selects a preset by name or a custom "#RRGGBB" accent.
// An empty spec selects the default.
func SetTheme(spec string) error {
	spec = strings.ToLower(strings.TrimSpace(spec))
	switch {
	case spec == "":
		current = Themes[0]
	case strings.HasPrefix(spec, "#"):
		if _, err := colorful.Hex(spec); err != nil || len(spec) != 7 {
			return fmt.Errorf("invalid color %q (use #RRGGBB)", spec)
		}
		current = Theme{Name: spec, Dark: spec, Light: spec}
	default:
		found := false
		for _, t := range Themes {
			if t.Name == spec {
				current, found = t, true
			}
		}
		if !found {
			return fmt.Errorf("unknown theme %q (choose %s or #RRGGBB)", spec, strings.Join(ThemeNames(), ", "))
		}
	}
	applyStyles()
	return nil
}

// CurrentTheme returns the active theme name.
func CurrentTheme() string { return current.Name }

// nextTheme cycles through the presets.
func nextTheme() string {
	idx := -1
	for i, t := range Themes {
		if t.Name == current.Name {
			idx = i
		}
	}
	current = Themes[(idx+1)%len(Themes)]
	applyStyles()
	return current.Name
}

// ---------------------------------------------------------------- palette

const (
	textDark, textLight     = "#E5E7EB", "#1F2937"
	mutedDark, mutedLight   = "#8B8FA3", "#6B7280"
	subtleDark, subtleLight = "#3A3D4A", "#D1D5DB"
	dangerDark, dangerLight = "#F87171", "#B91C1C"
)

var (
	cAccent lipgloss.Color
	cText   = lipgloss.AdaptiveColor{Light: textLight, Dark: textDark}
	cMuted  = lipgloss.AdaptiveColor{Light: mutedLight, Dark: mutedDark}
	cSubtle = lipgloss.AdaptiveColor{Light: subtleLight, Dark: subtleDark}
	cDanger = lipgloss.AdaptiveColor{Light: dangerLight, Dark: dangerDark}
)

func accentHex() string { return pick(current.Dark, current.Light) }
func subtleHex() string { return pick(subtleDark, subtleLight) }
func dangerHex() string { return pick(dangerDark, dangerLight) }

// ---------------------------------------------------------------- styles

var (
	sText, sMuted, sSubtle, sAccent, sDanger, sBold lipgloss.Style
	sCard, sKey, sDesc                              lipgloss.Style
	sButton, sButtonActive, sButtonDanger           lipgloss.Style
)

func init() { applyStyles() }

func applyStyles() {
	cAccent = lipgloss.Color(accentHex())
	onAccent := lipgloss.Color(pick("#0B0D12", "#FFFFFF"))

	sText = lipgloss.NewStyle().Foreground(cText)
	sMuted = lipgloss.NewStyle().Foreground(cMuted)
	sSubtle = lipgloss.NewStyle().Foreground(cSubtle)
	sAccent = lipgloss.NewStyle().Foreground(cAccent)
	sDanger = lipgloss.NewStyle().Foreground(cDanger)
	sBold = lipgloss.NewStyle().Bold(true)

	sCard = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cSubtle).
		Padding(1, 3)
	sKey = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	sDesc = lipgloss.NewStyle().Foreground(cMuted)

	sButton = lipgloss.NewStyle().Padding(0, 3).Foreground(cMuted).
		Background(lipgloss.AdaptiveColor{Light: "#E5E7EB", Dark: "#262833"})
	sButtonActive = lipgloss.NewStyle().Padding(0, 3).Bold(true).
		Foreground(onAccent).Background(cAccent)
	sButtonDanger = sButtonActive.Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#DC2626"))
}

// AccentStyle, MutedStyle and DangerStyle let the CLI output match the interface.
func AccentStyle() lipgloss.Style { return sAccent }
func MutedStyle() lipgloss.Style  { return sMuted }
func DangerStyle() lipgloss.Style { return sDanger }

// ---------------------------------------------------------------- helpers

// brand renders text in the accent color.
func brand(s string, bold bool) string {
	if bold {
		return sAccent.Bold(true).Render(s)
	}
	return sAccent.Render(s)
}

// fade blends the accent toward the background: t=0 full accent, t=1 subtle.
func fade(t float64) lipgloss.Color {
	a, _ := colorful.Hex(accentHex())
	b, _ := colorful.Hex(subtleHex())
	return lipgloss.Color(a.BlendLab(b, clamp01(t)).Clamped().Hex())
}

// accentBlock paints a multi-line block in the accent color. Columns beyond
// reveal (0..1 of the width) stay hidden, which makes a wipe effect, and
// dim (0..1) fades it toward the background for a gentle pulse.
func accentBlock(lines []string, reveal, dim float64) string {
	width := 0
	for _, l := range lines {
		width = max(width, len([]rune(l)))
	}
	cut := int(math.Round(reveal * float64(width)))
	body := lipgloss.NewStyle().Foreground(fade(dim)).Bold(true)
	edge := lipgloss.NewStyle().Foreground(cText).Bold(true)
	out := make([]string, len(lines))
	for y, l := range lines {
		runes := []rune(l)
		var b strings.Builder
		for x := 0; x < width; x++ {
			r := ' '
			if x < len(runes) {
				r = runes[x]
			}
			switch {
			case x >= cut:
				b.WriteRune(' ')
			case reveal < 1 && cut-x <= 1 && r != ' ':
				b.WriteString(edge.Render(string(r))) // bright leading edge of the wipe
			default:
				b.WriteString(body.Render(string(r)))
			}
		}
		out[y] = b.String()
	}
	return strings.Join(out, "\n")
}

var logoLines = []string{
	"╔═╗╔═╗╔═╗╔═╗  ╔═╗╔═╗╔═╗╔═╗",
	"╚═╗╠═╣╠╣ ║╣ ══╠═╝╠═╣╚═╗╚═╗",
	"╚═╝╩ ╩╚  ╚═╝  ╩  ╩ ╩╚═╝╚═╝",
}

// keyHint renders "key desc" pairs for footers.
func keyHint(pairs ...string) string {
	parts := make([]string, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, sKey.Render(pairs[i])+" "+sDesc.Render(pairs[i+1]))
	}
	return strings.Join(parts, sSubtle.Render("  •  "))
}

// styleInput applies the current theme to a text input.
func styleInput(in *textinput.Model) {
	in.TextStyle = sText
	in.PlaceholderStyle = sSubtle
	in.PromptStyle = sAccent
	in.CompletionStyle = sSubtle
	in.Cursor.Style = sAccent
}

// newMeter creates a solid accent progress bar.
func newMeter(width int) progress.Model {
	m := progress.New(progress.WithSolidFill(accentHex()), progress.WithoutPercentage(),
		progress.WithWidth(width), progress.WithFillCharacters('━', '━'))
	m.EmptyColor = subtleHex()
	return m
}

func styleMeter(m *progress.Model) {
	m.FullColor = accentHex()
	m.EmptyColor = subtleHex()
}
