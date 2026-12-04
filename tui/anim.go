package tui

import (
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

const fps = 60

// frameMsg drives every animation in the app from a single clock.
type frameMsg time.Time

func frameTick() tea.Cmd {
	return tea.Tick(time.Second/fps, func(t time.Time) tea.Msg { return frameMsg(t) })
}

// ---------------------------------------------------------------- springs

type spring struct {
	s                harmonica.Spring
	pos, vel, target float64
}

func newSpring(freq, damping float64) spring {
	return spring{s: harmonica.NewSpring(harmonica.FPS(fps), freq, damping)}
}

func (s *spring) step() { s.pos, s.vel = s.s.Update(s.pos, s.vel, s.target) }

func (s spring) moving() bool {
	return math.Abs(s.pos-s.target) > 0.005 || math.Abs(s.vel) > 0.005
}

// settle snaps to the target once motion is imperceptible.
func (s *spring) settle() {
	if !s.moving() {
		s.pos, s.vel = s.target, 0
	}
}

// ---------------------------------------------------------------- easing

func clamp01(t float64) float64 { return math.Max(0, math.Min(1, t)) }

func easeOutCubic(t float64) float64 {
	t = clamp01(t)
	return 1 - math.Pow(1-t, 3)
}

func easeOutBack(t float64) float64 {
	t = clamp01(t)
	const c1 = 1.70158
	const c3 = c1 + 1
	return 1 + c3*math.Pow(t-1, 3) + c1*math.Pow(t-1, 2)
}

func animProgress(start time.Time, d time.Duration) float64 {
	if start.IsZero() {
		return 1
	}
	return clamp01(float64(time.Since(start)) / float64(d))
}

// ---------------------------------------------------------------- scramble

const noiseCharset = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789#$%&*+=?@"

// scramble reveals text left to right out of random noise ("decoding").
type scramble struct {
	target string
	start  time.Time
	dur    time.Duration
}

func (s *scramble) set(target string, dur time.Duration) {
	s.target, s.start, s.dur = target, time.Now(), dur
}

func (s scramble) animating() bool { return !s.start.IsZero() && time.Since(s.start) < s.dur }

// view renders the settled part with done and the noise with noise.
func (s scramble) view(done, noise lipgloss.Style) string {
	runes := []rune(s.target)
	if !s.animating() {
		return done.Render(s.target)
	}
	p := easeOutCubic(animProgress(s.start, s.dur))
	n := int(p * float64(len(runes)))
	var b strings.Builder
	b.WriteString(done.Render(string(runes[:n])))
	var r strings.Builder
	for range runes[n:] {
		r.WriteByte(utils.RandomChar(noiseCharset))
	}
	b.WriteString(noise.Render(r.String()))
	return b.String()
}

// ---------------------------------------------------------------- layout

// shift moves a rendered block horizontally by dx columns inside width w,
// clipping whatever falls outside. Used for slide transitions and shakes.
func shift(block string, dx, w int) string {
	if dx == 0 {
		return block
	}
	lines := strings.Split(block, "\n")
	for i, l := range lines {
		if dx > 0 {
			l = strings.Repeat(" ", dx) + l
			if lipgloss.Width(l) > w {
				l = ansi.Truncate(l, w, "")
			}
		} else {
			l = ansi.TruncateLeft(l, -dx, "")
		}
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}
