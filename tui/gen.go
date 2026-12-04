package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

const (
	genMinLen = 6
	genMaxLen = 64
)

type genScreen struct {
	opts     utils.GenOptions
	pw       string
	scr      scramble
	strength spring
	slider   spring
	meter    progress.Model
	pulse    time.Time // flash on copy
}

func newGenScreen() genScreen {
	g := genScreen{
		opts:     utils.GenOptions{Length: 20, Numbers: true, Symbols: true},
		strength: newSpring(6, 0.85),
		slider:   newSpring(14, 0.75),
		meter:    newMeter(32),
	}
	return g
}

func (g *genScreen) enter() {
	if g.pw == "" {
		g.regen()
	} else {
		g.scr.set(g.pw, 450*time.Millisecond)
	}
	g.slider.pos = float64(g.opts.Length)
}

func (g *genScreen) regen() {
	g.pw = utils.GeneratePassword(g.opts)
	g.scr.set(g.pw, 600*time.Millisecond)
	score, _ := utils.Strength(g.opts.Entropy())
	g.strength.target = score
	g.slider.target = float64(g.opts.Length)
}

func (g genScreen) animating() bool {
	return g.scr.animating() || g.strength.moving() || g.slider.moving() ||
		(!g.pulse.IsZero() && time.Since(g.pulse) < 500*time.Millisecond)
}

func (g *genScreen) step() {
	g.strength.step()
	g.strength.settle()
	g.slider.step()
	g.slider.settle()
}

func (g *genScreen) update(a *App, msg tea.Msg) tea.Cmd {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	switch km.String() {
	case "esc", "q":
		return a.goTo(ScreenVault, -1)
	case " ", "r":
		g.regen()
	case "right", "l", "+", "=":
		g.opts.Length = min(g.opts.Length+1, genMaxLen)
		g.regen()
	case "left", "h", "-":
		g.opts.Length = max(g.opts.Length-1, genMinLen)
		g.regen()
	case "shift+right", "L", "]":
		g.opts.Length = min(g.opts.Length+8, genMaxLen)
		g.regen()
	case "shift+left", "H", "[":
		g.opts.Length = max(g.opts.Length-8, genMinLen)
		g.regen()
	case "n":
		g.opts.Numbers = !g.opts.Numbers
		g.regen()
	case "s":
		g.opts.Symbols = !g.opts.Symbols
		g.regen()
	case "x":
		g.opts.NoAmbiguous = !g.opts.NoAmbiguous
		g.regen()
	case "enter", "c", "y":
		g.pulse = time.Now()
		return a.copySecret("generated password", g.pw)
	case "a":
		a.form.reset(nil, a.vault.categoryHint(), g.pw)
		return a.goTo(ScreenForm, 1)
	}
	return nil
}

func (g *genScreen) hints() string {
	return keyHint("space", "regenerate", "←/→", "length", "[/]", "±8", "n", "numbers", "s", "symbols",
		"x", "no look-alikes", "enter", "copy", "a", "save to vault", "esc", "back")
}

func toggle(on bool, key, label string) string {
	box := sSubtle.Render("○")
	text := sMuted.Render(label)
	if on {
		box = sAccent.Render("●")
		text = sText.Render(label)
	}
	return box + " " + text + " " + sKey.Render("("+key+")")
}

func (g *genScreen) view(a *App, w, h int) string {
	// password box, colored per character class once settled
	var pw string
	if g.scr.animating() {
		pw = g.scr.view(sBold.Foreground(cText), sAccent)
	} else {
		var b strings.Builder
		for _, r := range g.pw {
			st := sBold.Foreground(cText)
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
				st = sBold.Foreground(cAccent) // digits & symbols stand out
			}
			b.WriteString(st.Render(string(r)))
		}
		pw = b.String()
	}
	var boxBorder lipgloss.TerminalColor = cAccent
	if !g.pulse.IsZero() && time.Since(g.pulse) < 500*time.Millisecond {
		boxBorder = cAccent
	}
	boxW := min(max(g.opts.Length+6, 36), w-6)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(boxBorder).
		Padding(1, 2).
		Width(boxW).
		Align(lipgloss.Center).
		Render(pw)

	// strength
	_, label := utils.Strength(g.opts.Entropy())
	strength := f2(g.opts.Entropy()) + sMuted.Render(" bits  ") + g.meter.ViewAs(g.strength.pos) + "  " + strengthStyle(label).Bold(true).Render(label)

	// length slider with a spring knob
	const trackW = 32
	knob := int(math.Round((g.slider.pos - genMinLen) / (genMaxLen - genMinLen) * (trackW - 1)))
	knob = max(0, min(trackW-1, knob))
	track := brand(strings.Repeat("━", knob), false) + sAccent.Bold(true).Render("●") + sSubtle.Render(strings.Repeat("─", trackW-1-knob))
	length := sMuted.Render("length ") + track + " " + sBold.Foreground(cText).Render(fmt.Sprintf("%2d", g.opts.Length))

	toggles := lipgloss.JoinHorizontal(lipgloss.Top,
		toggle(g.opts.Numbers, "n", "0-9"), "    ",
		toggle(g.opts.Symbols, "s", "!@#$"), "    ",
		toggle(g.opts.NoAmbiguous, "x", "no look-alikes"))

	content := lipgloss.JoinVertical(lipgloss.Center,
		brand("Password generator", true),
		sMuted.Render("cryptographically secure · crypto/rand"),
		"",
		box,
		"",
		strength,
		"",
		length,
		"",
		toggles,
	)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

func f2(v float64) string { return sBold.Foreground(cText).Render(fmt.Sprintf("%.0f", v)) }
