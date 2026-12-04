package tui

import (
	"errors"
	"math"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

// ErrCancelled is returned when the user backs out of a prompt.
var ErrCancelled = errors.New("cancelled")

// Unlock shows the animated lock card inline and reports whether the master
// password was accepted. Used to authenticate CLI sub-commands.
func Unlock(st *store.Store) (bool, error) {
	res, err := Run(st, Options{LockOnly: true, NoSplash: true})
	return res.Unlocked, err
}

// ---------------------------------------------------------------- confirm

type confirmModel struct {
	title, body string
	danger      bool
	yes         bool
	done        bool
	drop        spring
}

func (m *confirmModel) Init() tea.Cmd { return frameTick() }

func (m *confirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case frameMsg:
		m.drop.step()
		m.drop.settle()
		if m.drop.moving() {
			return m, frameTick()
		}
	case tea.KeyMsg:
		switch msg.String() {
		case "left", "right", "h", "l", "tab", "shift+tab":
			m.yes = !m.yes
		case "y", "Y":
			m.yes, m.done = true, true
			return m, tea.Quit
		case "n", "N", "esc", "q", "ctrl+c":
			m.yes, m.done = false, true
			return m, tea.Quit
		case "enter", " ":
			m.done = true
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *confirmModel) View() string {
	if m.done {
		return ""
	}
	no, yes := sButtonActive, sButton
	if m.yes {
		no, yes = sButton, sButtonActive
		if m.danger {
			yes = sButtonDanger
		}
	}
	var border lipgloss.TerminalColor = cAccent
	if m.danger {
		border = cDanger
	}
	inner := lipgloss.JoinVertical(lipgloss.Left,
		sBold.Foreground(border).Render(m.title),
		sText.Render(m.body), "",
		no.Render("No")+"  "+yes.Render("Yes"))
	card := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 2).Render(inner)
	return shift(card, 2+int(math.Round(m.drop.pos*6)), 200) + "\n  " + keyHint("←/→", "choose", "y/n", "answer", "enter", "confirm") + "\n"
}

// Confirm asks a yes/no question inline. It defaults to "No".
func Confirm(title, body string, danger bool) (bool, error) {
	m := &confirmModel{title: title, body: body, danger: danger, drop: newSpring(10, 0.5)}
	m.drop.pos = 1
	out, err := tea.NewProgram(m, tea.WithInputTTY(), tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return false, err
	}
	return out.(*confirmModel).yes, nil
}

// ---------------------------------------------------------------- new master password

type masterModel struct {
	inputs   [2]textinput.Model
	focus    int
	err      string
	shake    spring
	strength spring
	meter    progress.Model
	done     bool
	cancel   bool
	width    int
	ticking  bool
}

func (m *masterModel) Init() tea.Cmd { return m.inputs[0].Focus() }

func (m *masterModel) tick() tea.Cmd {
	if m.ticking {
		return nil
	}
	m.ticking = true
	return frameTick()
}

func (m *masterModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case frameMsg:
		score, _ := utils.Strength(utils.EstimateEntropy(m.inputs[0].Value()))
		m.strength.target = score
		m.strength.step()
		m.strength.settle()
		m.shake.step()
		m.shake.settle()
		m.ticking = false
		if m.strength.moving() || m.shake.moving() {
			return m, m.tick()
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.cancel = true
			return m, tea.Quit
		case "tab", "down", "shift+tab", "up":
			m.inputs[m.focus].Blur()
			m.focus = 1 - m.focus
			return m, m.inputs[m.focus].Focus()
		case "enter":
			pw := m.inputs[0].Value()
			switch {
			case len([]rune(pw)) < 8:
				m.err = "use at least 8 characters"
				m.shake.vel = 200
				m.inputs[1].Blur()
				m.focus = 0
				return m, tea.Batch(m.inputs[0].Focus(), m.tick())
			case m.focus == 0:
				m.inputs[0].Blur()
				m.focus = 1
				return m, m.inputs[1].Focus()
			case m.inputs[1].Value() != pw:
				m.err = "passwords do not match"
				m.shake.vel = 200
				m.inputs[1].Reset()
				return m, m.tick()
			}
			m.done = true
			return m, tea.Quit
		}
		m.err = ""
	}
	var cmd tea.Cmd
	m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
	return m, tea.Batch(cmd, m.tick())
}

func (m *masterModel) View() string {
	if m.done || m.cancel {
		return ""
	}
	labels := []string{"New master password", "Confirm password"}
	var rows []string
	rows = append(rows, brand("◆ Set your master password", true),
		sMuted.Render("it unlocks the vault — it cannot be recovered if forgotten"), "")
	for i, in := range m.inputs {
		bar := sSubtle.Render("┃")
		if i == m.focus {
			bar = sAccent.Render("┃")
		}
		rows = append(rows, bar+" "+sMuted.Render(labels[i]), bar+" "+in.View(), "")
	}
	_, label := utils.Strength(utils.EstimateEntropy(m.inputs[0].Value()))
	st := sMuted.Render("strength ") + m.meter.ViewAs(m.strength.pos)
	if m.inputs[0].Value() != "" {
		st += " " + strengthStyle(label).Render(label)
	}
	rows = append(rows, st)
	if m.err != "" {
		rows = append(rows, sDanger.Render("✗ "+m.err))
	} else {
		rows = append(rows, "")
	}
	rows = append(rows, keyHint("enter", "next/confirm", "tab", "switch", "esc", "cancel"))
	card := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cSubtle).Padding(1, 2).
		Render(strings.Join(rows, "\n"))
	return shift(card, 2+int(math.Round(m.shake.pos)), max(m.width, 80)) + "\n"
}

// NewMasterPassword asks for a new master password twice with a strength meter.
func NewMasterPassword() (string, error) {
	m := &masterModel{shake: newSpring(30, 0.3), strength: newSpring(6, 0.9),
		meter: newMeter(24)}
	for i := range m.inputs {
		in := textinput.New()
		in.Prompt = ""
		in.EchoMode = textinput.EchoPassword
		in.EchoCharacter = '•'
		in.Width = 36
		in.CharLimit = 256
		in.Cursor.Style = sAccent
		m.inputs[i] = in
	}
	out, err := tea.NewProgram(m, tea.WithInputTTY(), tea.WithOutput(os.Stderr)).Run()
	if err != nil {
		return "", err
	}
	res := out.(*masterModel)
	if res.cancel || !res.done {
		return "", ErrCancelled
	}
	return res.inputs[0].Value(), nil
}
