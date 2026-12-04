// Package tui implements the interactive Bubble Tea interface of safe-pass.
package tui

import (
	"context"
	"math"
	"os"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

// Screen identifies a top level view.
type Screen int

const (
	ScreenSplash Screen = iota
	ScreenLock
	ScreenVault
	ScreenForm
	ScreenGen
	ScreenBackups
)

const (
	idleLockAfter  = 5 * time.Minute
	clipboardClear = 30 * time.Second
	minWidth       = 56
	minHeight      = 18
)

// Options controls how the app starts.
type Options struct {
	Start      Screen // screen shown after unlocking (default ScreenVault)
	NoSplash   bool
	LockOnly   bool   // quit as soon as the vault is unlocked (CLI auth)
	ExitOnCopy bool   // quit right after a secret was copied (`safe-pass show`)
	Unlocked   bool   // caller already verified the master password
	Prefill    string // secret to prefill when starting on the form
}

// Result reports what happened once the program exits.
type Result struct {
	Unlocked bool
	Message  string // printed to the terminal after leaving the TUI
}

// App is the root Bubble Tea model.
type App struct {
	st   *store.Store
	ctx  context.Context
	opts Options

	w, h    int
	screen  Screen
	ticking bool
	trans   spring // 1 → 0 while a new screen slides in

	splash  splashScreen
	lock    lockScreen
	vault   vaultScreen
	form    formScreen
	gen     genScreen
	backups backupsScreen

	modal *modal
	toast toast
	spin  spinner.Model

	unlocked  bool
	lastInput time.Time
	result    Result
	quitting  bool
}

// New creates the app model.
func New(st *store.Store, opts Options) *App {
	if opts.Start == ScreenSplash || opts.Start == ScreenLock {
		opts.Start = ScreenVault
	}
	a := &App{
		st:        st,
		ctx:       context.Background(),
		opts:      opts,
		trans:     newSpring(9, 0.85),
		lastInput: time.Now(),
		spin: spinner.New(
			spinner.WithSpinner(spinner.Points),
			spinner.WithStyle(lipgloss.NewStyle().Foreground(cAccent)),
		),
	}
	a.toast = newToast()
	a.lock = newLockScreen()
	a.vault = newVaultScreen()
	a.vault.initList() // after assignment: the list delegate keeps a pointer to a.vault
	a.form = newFormScreen()
	a.gen = newGenScreen()
	a.backups = newBackupsScreen()
	a.restyle()

	switch {
	case !opts.NoSplash && !opts.LockOnly:
		a.screen = ScreenSplash
		a.splash.start = time.Now()
	default:
		a.screen = ScreenLock
	}
	return a
}

// Run starts the full screen interface.
func Run(st *store.Store, opts Options) (Result, error) {
	a := New(st, opts)
	popts := []tea.ProgramOption{tea.WithAltScreen()}
	if opts.LockOnly {
		// render on stderr so `safe-pass show --print | …` keeps stdout clean
		popts = []tea.ProgramOption{tea.WithInputTTY(), tea.WithOutput(os.Stderr)}
	}
	m, err := tea.NewProgram(a, popts...).Run()
	if err != nil {
		return Result{}, err
	}
	return m.(*App).result, nil
}

// ---------------------------------------------------------------- messages

type (
	splashDoneMsg struct{}
	sessionMsg    struct{ active bool }
	idleMsg       struct{}
	clipClearMsg  struct{ secret string }
	quitMsg       struct{}
)

func idleTick() tea.Cmd {
	return tea.Tick(10*time.Second, func(time.Time) tea.Msg { return idleMsg{} })
}

func (a *App) Init() tea.Cmd {
	if a.opts.Unlocked && !a.opts.LockOnly {
		return a.afterUnlock()
	}
	cmds := []tea.Cmd{a.ensureTick(), a.checkSession()}
	if a.screen == ScreenLock {
		cmds = append(cmds, a.lock.focus())
	}
	return tea.Batch(cmds...)
}

func (a *App) checkSession() tea.Cmd {
	return func() tea.Msg { return sessionMsg{active: a.st.SessionActive(a.ctx)} }
}

// ensureTick starts the frame clock if something is animating.
func (a *App) ensureTick() tea.Cmd {
	if a.ticking || !a.animating() {
		return nil
	}
	a.ticking = true
	return frameTick()
}

func (a *App) animating() bool {
	if a.trans.moving() || a.toast.animating() || (a.modal != nil && a.modal.animating()) {
		return true
	}
	switch a.screen {
	case ScreenSplash:
		return true
	case ScreenLock:
		return a.lock.animating()
	case ScreenVault:
		return a.vault.animating()
	case ScreenForm:
		return a.form.animating()
	case ScreenGen:
		return a.gen.animating()
	case ScreenBackups:
		return a.backups.animating()
	}
	return false
}

func (a *App) step() {
	a.trans.step()
	a.trans.settle()
	a.toast.step()
	if a.modal != nil {
		a.modal.step()
	}
	switch a.screen {
	case ScreenLock:
		a.lock.step()
	case ScreenVault:
		a.vault.step()
	case ScreenForm:
		a.form.step()
	case ScreenGen:
		a.gen.step()
	case ScreenBackups:
		a.backups.step()
	}
}

// goTo switches screens with a spring slide. dir is +1 (forward) or -1 (back).
func (a *App) goTo(s Screen, dir float64) tea.Cmd {
	a.screen = s
	a.modal = nil
	a.trans.pos, a.trans.vel, a.trans.target = dir, 0, 0
	var cmd tea.Cmd
	switch s {
	case ScreenLock:
		cmd = a.lock.focus()
	case ScreenVault:
		a.vault.enter()
	case ScreenGen:
		a.gen.enter()
	case ScreenBackups:
		cmd = a.backups.enter(a)
	case ScreenForm:
		cmd = a.form.focusCmd()
	}
	return tea.Batch(cmd, a.ensureTick())
}

// restyle re-applies the current theme to components that cache styles.
func (a *App) restyle() {
	a.spin.Style = sAccent
	styleInput(&a.lock.input)
	for i := range a.form.inputs {
		styleInput(&a.form.inputs[i])
	}
	styleMeter(&a.form.meter)
	styleMeter(&a.gen.meter)
	styleInput(&a.vault.list.FilterInput)
	a.vault.list.Paginator.ActiveDot = sAccent.Render("●")
	a.vault.list.Paginator.InactiveDot = sSubtle.Render("●")
	a.vault.list.Styles.NoItems = sMuted.Padding(0, 2)
}

// cycleTheme switches to the next preset and remembers the choice.
func (a *App) cycleTheme() tea.Cmd {
	name := nextTheme()
	a.restyle()
	if err := utils.SaveTheme(name); err != nil {
		return a.notify(toastError, "Theme "+name+" (could not save: "+err.Error()+")")
	}
	return a.notify(toastInfo, "Theme: "+name)
}

func (a *App) notify(kind toastKind, text string) tea.Cmd {
	a.toast.show(kind, text)
	return a.ensureTick()
}

func (a *App) openModal(m *modal) tea.Cmd {
	a.modal = m
	return a.ensureTick()
}

func (a *App) quit(msg string) tea.Cmd {
	a.quitting = true
	if msg != "" {
		a.result.Message = msg
	}
	return tea.Quit
}

// afterUnlock is called once the master password was accepted.
func (a *App) afterUnlock() tea.Cmd {
	a.unlocked = true
	a.result.Unlocked = true
	if a.opts.LockOnly {
		return a.quit("")
	}
	cmds := []tea.Cmd{a.goTo(a.opts.Start, 1), idleTick(), a.vault.load(a, "")}
	if a.opts.Start == ScreenForm {
		a.form.reset(nil, a.vault.categoryHint(), a.opts.Prefill)
	}
	return tea.Batch(cmds...)
}

// lockNow ends the session and returns to the lock screen.
func (a *App) lockNow(reason string) tea.Cmd {
	a.unlocked = false
	_ = a.st.EndSession(a.ctx)
	a.vault.hideSecret()
	a.form.clearSecret()
	a.lock.reset()
	cmd := a.goTo(ScreenLock, -1)
	if reason != "" {
		return tea.Batch(cmd, a.notify(toastInfo, reason))
	}
	return cmd
}

// copySecret puts a secret on the clipboard and schedules its removal.
func (a *App) copySecret(label, secret string) tea.Cmd {
	if err := clipboard.WriteAll(secret); err != nil {
		return a.notify(toastError, "Clipboard unavailable — install wl-clipboard (Wayland) or xclip (X11)")
	}
	clear := tea.Tick(clipboardClear, func(time.Time) tea.Msg { return clipClearMsg{secret} })
	if a.opts.ExitOnCopy {
		a.result.Message = sAccent.Render("✓ ") + "Copied " + sBold.Render(label) + " to your clipboard"
		return tea.Batch(a.notify(toastSuccess, "Copied "+label),
			tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg { return quitMsg{} }))
	}
	return tea.Batch(clear, a.notify(toastSuccess, "Copied "+label+" · clears in 30s"))
}

// ---------------------------------------------------------------- update

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		return a, nil

	case frameMsg:
		a.ticking = false
		a.step()
		if a.screen == ScreenSplash && a.splash.done() {
			return a, a.splashFinished()
		}
		return a, a.ensureTick()

	case spinner.TickMsg:
		if !a.busy() {
			return a, nil
		}
		var cmd tea.Cmd
		a.spin, cmd = a.spin.Update(msg)
		return a, cmd

	case sessionMsg:
		if msg.active && a.screen == ScreenLock && !a.opts.LockOnly {
			return a, a.afterUnlock()
		}
		if msg.active && a.screen == ScreenSplash {
			a.splash.sessionActive = true
		}
		if msg.active && a.opts.LockOnly {
			a.result.Unlocked = true
			return a, a.quit("")
		}
		return a, nil

	case splashDoneMsg:
		return a, a.splashFinished()

	case idleMsg:
		if !a.unlocked {
			return a, nil
		}
		if time.Since(a.lastInput) > idleLockAfter {
			return a, a.lockNow("Locked after 5 minutes of inactivity")
		}
		return a, idleTick()

	case clipClearMsg:
		if cur, err := clipboard.ReadAll(); err == nil && cur == msg.secret {
			_ = clipboard.WriteAll("")
			return a, a.notify(toastInfo, "Clipboard cleared")
		}
		return a, nil

	case quitMsg:
		return a, a.quit("")

	case entriesMsg:
		// the vault list must refresh no matter which screen asked for it
		return a, tea.Batch(a.vault.update(a, msg), a.ensureTick())

	case tea.KeyMsg:
		a.lastInput = time.Now()
		if msg.String() == "ctrl+c" {
			return a, a.quit("")
		}
		if a.screen == ScreenSplash {
			return a, a.splashFinished()
		}
		if a.modal != nil {
			return a, a.modal.update(a, msg)
		}
	}

	var cmd tea.Cmd
	switch a.screen {
	case ScreenLock:
		cmd = a.lock.update(a, msg)
	case ScreenVault:
		cmd = a.vault.update(a, msg)
	case ScreenForm:
		cmd = a.form.update(a, msg)
	case ScreenGen:
		cmd = a.gen.update(a, msg)
	case ScreenBackups:
		cmd = a.backups.update(a, msg)
	}
	return a, tea.Batch(cmd, a.ensureTick())
}

func (a *App) splashFinished() tea.Cmd {
	if a.screen != ScreenSplash {
		return nil
	}
	if a.splash.sessionActive {
		return a.afterUnlock()
	}
	return a.goTo(ScreenLock, 1)
}

func (a *App) busy() bool {
	return a.lock.verifying || a.form.saving || a.backups.working || a.vault.loading
}

func (a *App) startSpin() tea.Cmd { return a.spin.Tick }

// ---------------------------------------------------------------- view

func (a *App) View() string {
	if a.quitting {
		return ""
	}
	if a.w == 0 {
		return ""
	}
	if a.opts.LockOnly {
		return a.lock.inlineView(a)
	}
	if a.w < minWidth || a.h < minHeight {
		msg := sAccent.Render("Terminal too small") + "\n" +
			sMuted.Render("resize to at least "+itoa(minWidth)+"×"+itoa(minHeight))
		return lipgloss.Place(a.w, a.h, lipgloss.Center, lipgloss.Center, msg)
	}

	switch a.screen {
	case ScreenSplash:
		return a.splash.view(a)
	case ScreenLock:
		body := a.lock.view(a, a.w, a.h-1)
		body = a.slide(body, a.w)
		return lipgloss.JoinVertical(lipgloss.Left, fit(body, a.w, a.h-1), a.toastLine())
	}

	header := a.header()
	footer := a.footer()
	bodyH := a.h - lipgloss.Height(header) - lipgloss.Height(footer) - 1

	var body string
	if a.modal != nil {
		body = a.modal.view(a.w, bodyH)
	} else {
		switch a.screen {
		case ScreenVault:
			body = a.vault.view(a, a.w, bodyH)
		case ScreenForm:
			body = a.form.view(a, a.w, bodyH)
		case ScreenGen:
			body = a.gen.view(a, a.w, bodyH)
		case ScreenBackups:
			body = a.backups.view(a, a.w, bodyH)
		}
		body = a.slide(body, a.w)
	}
	return lipgloss.JoinVertical(lipgloss.Left, header, fit(body, a.w, bodyH), a.toastLine(), footer)
}

// slide applies the screen transition offset.
func (a *App) slide(body string, w int) string {
	if !a.trans.moving() {
		return body
	}
	return shift(body, int(math.Round(a.trans.pos*float64(w)*0.35)), w)
}

var screenTitles = map[Screen]string{
	ScreenVault:   "vault",
	ScreenForm:    "editor",
	ScreenGen:     "generator",
	ScreenBackups: "backups",
}

func (a *App) header() string {
	left := " " + brand("◆ safe-pass", true) + sSubtle.Render("  /  ") + sText.Render(screenTitles[a.screen])
	status := sAccent.Render("●") + sMuted.Render(" unlocked")
	if n := len(a.vault.entries); n > 0 {
		status += sSubtle.Render("  ·  ") + sMuted.Render(plural(n, "secret"))
	}
	if a.busy() {
		status = a.spin.View() + " " + status
	}
	gap := a.w - lipgloss.Width(left) - lipgloss.Width(status) - 1
	line := left + strings.Repeat(" ", max(gap, 1)) + status
	return line + "\n" + a.divider()
}

func (a *App) divider() string {
	return sSubtle.Render(strings.Repeat("─", a.w))
}

func (a *App) footer() string {
	var hint string
	if a.modal != nil {
		hint = keyHint("←/→", "choose", "enter", "confirm", "esc", "cancel")
	} else {
		switch a.screen {
		case ScreenVault:
			hint = a.vault.hints()
		case ScreenForm:
			hint = a.form.hints()
		case ScreenGen:
			hint = a.gen.hints()
		case ScreenBackups:
			hint = a.backups.hints()
		}
	}
	return " " + ansiTruncate(hint, a.w-2)
}

func (a *App) toastLine() string {
	return a.toast.view(a.w)
}

// ---------------------------------------------------------------- helpers

// fit pads or clips a block to exactly w×h.
func fit(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	for i, l := range lines {
		if lipgloss.Width(l) > w {
			lines[i] = ansiTruncate(l, w)
		}
	}
	return strings.Join(lines, "\n")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	if strings.HasSuffix(word, "ch") || strings.HasSuffix(word, "sh") {
		return itoa(n) + " " + word + "es"
	}
	if strings.HasSuffix(word, "y") {
		return itoa(n) + " " + strings.TrimSuffix(word, "y") + "ies"
	}
	return itoa(n) + " " + word + "s"
}
