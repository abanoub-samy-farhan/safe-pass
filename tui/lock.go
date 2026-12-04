package tui

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/store"
)

// ---------------------------------------------------------------- splash

const (
	splashReveal = 700 * time.Millisecond
	splashTotal  = 1600 * time.Millisecond
	tagline      = "your secrets, sealed & local"
)

type splashScreen struct {
	start         time.Time
	sessionActive bool
}

func (s splashScreen) done() bool { return time.Since(s.start) > splashTotal }

func (s splashScreen) view(a *App) string {
	el := time.Since(s.start)
	reveal := easeOutCubic(float64(el) / float64(splashReveal))
	logo := accentBlock(logoLines, reveal, 0)

	// typewriter tagline
	tp := clamp01(float64(el-400*time.Millisecond) / float64(500*time.Millisecond))
	n := int(tp * float64(len(tagline)))
	typed := sMuted.Render(tagline[:n])
	if n < len(tagline) && tp > 0 {
		typed += sAccent.Render("▍")
	}
	typed += strings.Repeat(" ", len(tagline)-n)

	// loading dots that fill up
	dp := clamp01(float64(el) / float64(splashTotal))
	dots := ""
	for i := 0; i < 12; i++ {
		if float64(i)/12 < dp {
			dots += sAccent.Render("━")
		} else {
			dots += sSubtle.Render("━")
		}
	}
	content := lipgloss.JoinVertical(lipgloss.Center, logo, "", typed, "", dots)
	return lipgloss.Place(a.w, a.h, lipgloss.Center, lipgloss.Center, content)
}

// ---------------------------------------------------------------- lock

const maxAttempts = 3

var padClosed = []string{
	"         ",
	"  ╭───╮  ",
	"  │   │  ",
	"╭─┴───┴─╮",
	"│   ◉   │",
	"│   ┃   │",
	"╰───────╯",
}

var padOpen = []string{
	"  ╭───╮  ",
	"  │   │  ",
	"  │      ",
	"╭─┴─────╮",
	"│   ◉   │",
	"│   ┃   │",
	"╰───────╯",
}

type unlockMsg struct{ err error }
type unlockDoneMsg struct{}

type lockScreen struct {
	input      textinput.Model
	shake      spring
	attempts   int
	err        string
	errAt      time.Time
	verifying  bool
	verifyAt   time.Time
	unlockedAt time.Time
}

func newLockScreen() lockScreen {
	in := textinput.New()
	in.Placeholder = "master password"
	in.EchoMode = textinput.EchoPassword
	in.EchoCharacter = '•'
	in.Prompt = ""
	in.Width = 28
	in.CharLimit = 256
	in.TextStyle = sText
	in.PlaceholderStyle = sSubtle
	in.Cursor.Style = sAccent
	return lockScreen{input: in, shake: newSpring(30, 0.3)}
}

func (l *lockScreen) focus() tea.Cmd { return l.input.Focus() }

func (l *lockScreen) reset() {
	l.input.Reset()
	l.err, l.verifying, l.attempts = "", false, 0
	l.unlockedAt = time.Time{}
}

func (l lockScreen) animating() bool {
	return l.shake.moving() || l.verifying ||
		(!l.unlockedAt.IsZero() && time.Since(l.unlockedAt) < time.Second) ||
		(!l.errAt.IsZero() && time.Since(l.errAt) < 600*time.Millisecond)
}

func (l *lockScreen) step() { l.shake.step(); l.shake.settle() }

func (l *lockScreen) fail(msg string) {
	l.err, l.errAt = msg, time.Now()
	l.shake.vel = 220
}

func (l *lockScreen) update(a *App, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case unlockMsg:
		l.verifying = false
		if msg.err == nil {
			l.unlockedAt = time.Now()
			_ = a.st.StartSession(a.ctx)
			return tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg { return unlockDoneMsg{} })
		}
		l.input.Reset()
		if errors.Is(msg.err, store.ErrWrongPassword) {
			l.attempts++
			if l.attempts >= maxAttempts {
				a.result.Message = sDanger.Render("✗ ") + "Too many wrong attempts."
				return a.quit("")
			}
			l.fail("Wrong password · " + plural(maxAttempts-l.attempts, "attempt") + " left")
		} else {
			l.fail(msg.err.Error())
		}
		return nil

	case unlockDoneMsg:
		return a.afterUnlock()

	case tea.KeyMsg:
		if l.verifying || !l.unlockedAt.IsZero() {
			return nil
		}
		switch msg.String() {
		case "esc":
			return a.quit("")
		case "enter":
			pw := l.input.Value()
			if pw == "" {
				l.fail("Type your master password first")
				return nil
			}
			l.verifying, l.verifyAt, l.err = true, time.Now(), ""
			return tea.Batch(a.startSpin(), func() tea.Msg {
				return unlockMsg{err: a.st.VerifyMaster(a.ctx, pw)}
			})
		}
	}
	var cmd tea.Cmd
	l.input, cmd = l.input.Update(msg)
	return cmd
}

// card builds the lock card (shared by the full screen and inline views).
func (l lockScreen) card(a *App) string {
	unlocked := !l.unlockedAt.IsZero()
	errFlash := !l.errAt.IsZero() && time.Since(l.errAt) < 600*time.Millisecond

	// padlock: glows while verifying, opens on success
	pad := padClosed
	var padStr string
	switch {
	case unlocked:
		pad = padOpen
		padStr = sAccent.Bold(true).Render(strings.Join(pad, "\n"))
	case l.verifying:
		padStr = accentBlock(pad, 1, 0.3-0.3*math.Cos(time.Since(l.verifyAt).Seconds()*6))
	case errFlash:
		padStr = sDanger.Bold(true).Render(strings.Join(pad, "\n"))
	default:
		padStr = accentBlock(pad, 1, 0)
	}

	title := sBold.Foreground(cText).Render("Unlock your vault")
	sub := sMuted.Render("enter your master password")
	if unlocked {
		title = sBold.Foreground(cAccent).Render("Vault unlocked")
		sub = sMuted.Render("welcome back")
	}

	var fieldBorder lipgloss.TerminalColor = cSubtle
	if l.input.Focused() {
		fieldBorder = cAccent
	}
	if errFlash {
		fieldBorder = cDanger
	}
	if unlocked {
		fieldBorder = cAccent
	}
	field := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(fieldBorder).
		Padding(0, 1).
		Width(32).
		Render(sAccent.Render("› ") + l.input.View())

	var status string
	switch {
	case l.verifying:
		status = a.spin.View() + sMuted.Render(" verifying…")
	case unlocked:
		status = sAccent.Render("✓ access granted")
	case l.err != "":
		status = sDanger.Render(l.err)
	default:
		dots := ""
		for i := 0; i < maxAttempts; i++ {
			if i < maxAttempts-l.attempts {
				dots += sAccent.Render("●")
			} else {
				dots += sSubtle.Render("●")
			}
			if i < maxAttempts-1 {
				dots += " "
			}
		}
		status = dots
	}

	inner := lipgloss.JoinVertical(lipgloss.Center, padStr, "", title, sub, "", field, status)
	var border lipgloss.TerminalColor = cSubtle
	if unlocked {
		border = cAccent
	} else if errFlash {
		border = cDanger
	}
	return sCard.BorderForeground(border).Render(inner)
}

func (l lockScreen) shakeOffset() int { return int(math.Round(l.shake.pos)) }

func (l lockScreen) view(a *App, w, h int) string {
	card := l.card(a)
	hint := keyHint("enter", "unlock", "esc", "quit")
	content := lipgloss.JoinVertical(lipgloss.Center, card, "", hint)
	placed := lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
	return shift(placed, l.shakeOffset(), w)
}

func (l lockScreen) inlineView(a *App) string {
	if !l.unlockedAt.IsZero() && a.quitting {
		return ""
	}
	return shift(l.card(a), 2+l.shakeOffset(), a.w) + "\n" + "  " + keyHint("enter", "unlock", "esc", "cancel") + "\n"
}
