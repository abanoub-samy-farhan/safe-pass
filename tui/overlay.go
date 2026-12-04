package tui

import (
	"math"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func itoa(n int) string { return strconv.Itoa(n) }

func ansiTruncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	return ansi.Truncate(s, w, "…")
}

// ---------------------------------------------------------------- toast

type toastKind int

const (
	toastInfo toastKind = iota
	toastSuccess
	toastError
)

const toastLife = 3 * time.Second

// toast is a notification that springs in from the right edge and leaves
// after a short while, with a tiny countdown bar.
type toast struct {
	kind    toastKind
	text    string
	born    time.Time
	x       spring // 0 = on screen, 1 = off screen
	visible bool
}

func newToast() toast {
	t := toast{x: newSpring(9, 0.6)}
	t.x.pos, t.x.target = 1, 1
	return t
}

func (t *toast) show(kind toastKind, text string) {
	t.kind, t.text, t.born, t.visible = kind, text, time.Now(), true
	t.x.target = 0
	if t.x.pos < 0.2 { // already visible: bump it for feedback
		t.x.vel = 4
	}
}

func (t *toast) life() time.Duration {
	if t.kind == toastError {
		return toastLife + 2*time.Second
	}
	return toastLife
}

func (t toast) animating() bool { return t.visible }

func (t *toast) step() {
	if !t.visible {
		return
	}
	if time.Since(t.born) > t.life() {
		t.x.target = 1
	}
	t.x.step()
	if t.x.target == 1 && t.x.pos > 0.99 {
		t.visible = false
		t.x.pos, t.x.vel = 1, 0
	}
}

func (t toast) view(w int) string {
	if !t.visible {
		return ""
	}
	var icon string
	var st lipgloss.Style
	switch t.kind {
	case toastSuccess:
		icon, st = "✓", sAccent
	case toastError:
		icon, st = "✗", sDanger
	default:
		icon, st = "●", sAccent
	}
	remaining := 1 - clamp01(float64(time.Since(t.born))/float64(t.life()))
	bar := int(math.Ceil(remaining * 6))
	countdown := st.Render(strings.Repeat("▪", bar)) + sSubtle.Render(strings.Repeat("▪", 6-bar))
	content := st.Bold(true).Render(icon) + " " + sText.Render(t.text) + "  " + countdown + " "
	cw := lipgloss.Width(content)
	if cw > w-2 {
		content = ansiTruncate(content, w-2)
		cw = lipgloss.Width(content)
	}
	x := w - cw - 1 + int(math.Round(t.x.pos*float64(cw+2)))
	if x >= w {
		return ""
	}
	line := strings.Repeat(" ", max(x, 0)) + content
	return ansi.Truncate(line, w, "")
}

// ---------------------------------------------------------------- modal

// modal is a centered dialog that drops in with a bounce.
type modal struct {
	title   string
	body    string
	options []string
	sel     int
	danger  bool // last option is destructive
	choose  func(a *App, choice int) tea.Cmd
	drop    spring
	opened  time.Time
}

func newModal(title, body string, options []string, def int, danger bool, choose func(*App, int) tea.Cmd) *modal {
	m := &modal{title: title, body: body, options: options, sel: def, danger: danger, choose: choose,
		drop: newSpring(10, 0.55), opened: time.Now()}
	m.drop.pos = -1
	return m
}

func (m *modal) animating() bool { return m.drop.moving() }
func (m *modal) step()           { m.drop.step(); m.drop.settle() }

func (m *modal) update(a *App, msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "left", "h", "shift+tab":
		m.sel = (m.sel - 1 + len(m.options)) % len(m.options)
	case "right", "l", "tab":
		m.sel = (m.sel + 1) % len(m.options)
	case "esc", "q", "n":
		a.modal = nil
		return m.choose(a, 0)
	case "y":
		a.modal = nil
		return m.choose(a, len(m.options)-1)
	case "enter", " ":
		a.modal = nil
		return m.choose(a, m.sel)
	}
	return nil
}

func (m *modal) view(w, h int) string {
	var border lipgloss.TerminalColor = cAccent
	if m.danger {
		border = cDanger
	}
	btns := make([]string, len(m.options))
	for i, o := range m.options {
		st := sButton
		if i == m.sel {
			st = sButtonActive
			if m.danger && i == len(m.options)-1 {
				st = sButtonDanger
			}
		}
		btns[i] = st.Render(o)
	}
	buttons := strings.Join(btns, "  ")
	title := sBold.Foreground(border).Render(m.title)
	inner := lipgloss.JoinVertical(lipgloss.Center, title, "", sText.Render(m.body), "", buttons)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Padding(1, 4).
		Render(inner)
	placed := lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, box)
	// drop-in: shift the box up by drop.pos * a few rows
	dy := int(math.Round(m.drop.pos * 4))
	lines := strings.Split(placed, "\n")
	if dy < 0 {
		lines = append(lines[-dy:], make([]string, -dy)...)
	} else if dy > 0 {
		lines = append(make([]string, dy), lines[:len(lines)-dy]...)
	}
	return strings.Join(lines, "\n")
}
