package tui

import (
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

const (
	fCategory = iota
	fDomain
	fTag
	fSecret
	fieldCount
)

var fieldLabels = [fieldCount]string{"Category", "Domain", "Tag", "Secret"}
var fieldHelp = [fieldCount]string{
	"group it: passwords, tokens, keys…",
	"where it is used, e.g. github",
	"which account, e.g. work (empty = default)",
	"ctrl+g generates a strong one · ctrl+r shows it",
}

type formSavedMsg struct {
	entry store.Entry
	err   error
}

type formExistsMsg struct {
	exists bool
	err    error
}

type formScreen struct {
	inputs   [fieldCount]textinput.Model
	focus    int
	glow     spring // follows focus for a smooth highlight
	shake    spring
	errField int
	err      string
	errAt    time.Time

	editing  *store.Entry
	show     bool
	gen      scramble
	strength spring
	meter    progress.Model
	saving   bool
	appear   time.Time
}

func newFormScreen() formScreen {
	f := formScreen{
		glow:     newSpring(10, 0.8),
		shake:    newSpring(30, 0.3),
		strength: newSpring(6, 0.9),
		errField: -1,
		meter:    newMeter(24),
	}
	for i := range f.inputs {
		in := textinput.New()
		in.Prompt = ""
		in.CharLimit = 512
		in.Width = 40
		in.TextStyle = sText
		in.PlaceholderStyle = sSubtle
		in.Cursor.Style = sAccent
		f.inputs[i] = in
	}
	f.inputs[fCategory].Placeholder = "passwords"
	f.inputs[fCategory].ShowSuggestions = true
	f.inputs[fCategory].CompletionStyle = sSubtle
	f.inputs[fDomain].Placeholder = "github"
	f.inputs[fTag].Placeholder = "default"
	f.inputs[fSecret].Placeholder = "••••••••"
	f.inputs[fSecret].EchoMode = textinput.EchoPassword
	f.inputs[fSecret].EchoCharacter = '•'
	return f
}

// reset prepares the form for a new entry (editing == nil) or for editing.
func (f *formScreen) reset(editing *store.Entry, category, secret string) {
	for i := range f.inputs {
		f.inputs[i].Reset()
		f.inputs[i].Blur()
	}
	f.editing = editing
	f.err, f.errField, f.saving, f.show = "", -1, false, false
	f.gen = scramble{}
	f.focus = fDomain
	if editing != nil {
		f.inputs[fCategory].SetValue(editing.Category)
		f.inputs[fDomain].SetValue(editing.Domain)
		f.inputs[fTag].SetValue(editing.Tag)
		f.focus = fSecret
	} else {
		f.inputs[fCategory].SetValue(category)
	}
	f.inputs[fSecret].SetValue(secret)
	if secret != "" && editing == nil {
		f.focus = fDomain
	}
	f.glow.pos, f.glow.vel, f.glow.target = float64(f.focus), 0, float64(f.focus)
	f.strength.pos = 0
	f.appear = time.Now()
}

func (f *formScreen) clearSecret() { f.inputs[fSecret].Reset() }

func (f *formScreen) focusCmd() tea.Cmd { return f.inputs[f.focus].Focus() }

func (f formScreen) animating() bool {
	return f.glow.moving() || f.shake.moving() || f.strength.moving() || f.gen.animating() ||
		(!f.errAt.IsZero() && time.Since(f.errAt) < 600*time.Millisecond) ||
		time.Since(f.appear) < 400*time.Millisecond
}

func (f *formScreen) step() {
	f.glow.step()
	f.glow.settle()
	f.shake.step()
	f.shake.settle()
	score, _ := utils.Strength(utils.EstimateEntropy(f.inputs[fSecret].Value()))
	f.strength.target = score
	f.strength.step()
	f.strength.settle()
}

func (f *formScreen) setFocus(i int) tea.Cmd {
	f.inputs[f.focus].Blur()
	f.focus = (i + fieldCount) % fieldCount
	f.glow.target = float64(f.focus)
	return f.inputs[f.focus].Focus()
}

func (f *formScreen) fail(field int, msg string) tea.Cmd {
	f.err, f.errField, f.errAt = msg, field, time.Now()
	f.shake.vel = 200
	if field >= 0 {
		return f.setFocus(field)
	}
	return nil
}

func (f *formScreen) entry() store.Entry {
	or := func(v, def string) string {
		if v = strings.TrimSpace(v); v == "" {
			return def
		}
		return v
	}
	return store.Entry{
		Category: or(f.inputs[fCategory].Value(), "passwords"),
		Domain:   strings.TrimSpace(f.inputs[fDomain].Value()),
		Tag:      or(f.inputs[fTag].Value(), "default"),
	}
}

func (f *formScreen) submit(a *App) tea.Cmd {
	e := f.entry()
	if err := e.Validate(); err != nil {
		field := fCategory
		switch {
		case strings.HasPrefix(err.Error(), "domain"):
			field = fDomain
		case strings.HasPrefix(err.Error(), "tag"):
			field = fTag
		}
		return f.fail(field, err.Error())
	}
	if f.inputs[fSecret].Value() == "" {
		return f.fail(fSecret, "secret cannot be empty")
	}
	if f.editing != nil && *f.editing == e {
		return f.save(a)
	}
	return func() tea.Msg {
		ok, err := a.st.Exists(a.ctx, e)
		return formExistsMsg{exists: ok, err: err}
	}
}

func (f *formScreen) save(a *App) tea.Cmd {
	f.saving = true
	e, secret, orig := f.entry(), f.inputs[fSecret].Value(), f.editing
	return tea.Batch(a.startSpin(), func() tea.Msg {
		if err := a.st.Put(a.ctx, e, secret); err != nil {
			return formSavedMsg{entry: e, err: err}
		}
		if orig != nil && *orig != e {
			if _, err := a.st.Delete(a.ctx, *orig); err != nil {
				return formSavedMsg{entry: e, err: err}
			}
		}
		return formSavedMsg{entry: e}
	})
}

func (f *formScreen) update(a *App, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case formExistsMsg:
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		if !msg.exists {
			return f.save(a)
		}
		e := f.entry()
		return a.openModal(newModal("Replace existing secret?",
			sBold.Render(e.Domain+":"+e.Tag)+" already exists in "+e.Category+".\nSaving will overwrite its secret.",
			[]string{"Cancel", "Overwrite"}, 0, true,
			func(a *App, c int) tea.Cmd {
				if c != 1 {
					return nil
				}
				return f.save(a)
			}))

	case formSavedMsg:
		f.saving = false
		if msg.err != nil {
			return f.fail(-1, msg.err.Error())
		}
		f.clearSecret()
		verb := "Saved "
		if f.editing != nil {
			verb = "Updated "
		}
		return tea.Batch(
			a.goTo(ScreenVault, -1),
			a.vault.load(a, msg.entry.Key()),
			a.notify(toastSuccess, verb+msg.entry.Domain+":"+msg.entry.Tag),
		)

	case tea.KeyMsg:
		if f.saving {
			return nil
		}
		switch msg.String() {
		case "esc":
			f.clearSecret()
			return a.goTo(ScreenVault, -1)
		case "tab", "down":
			if msg.String() == "tab" && f.focus == fCategory && f.inputs[fCategory].CurrentSuggestion() != "" &&
				f.inputs[fCategory].CurrentSuggestion() != f.inputs[fCategory].Value() {
				break // let the input accept the suggestion
			}
			return f.setFocus(f.focus + 1)
		case "shift+tab", "up":
			return f.setFocus(f.focus - 1)
		case "enter":
			if f.focus < fSecret {
				return f.setFocus(f.focus + 1)
			}
			return f.submit(a)
		case "ctrl+s":
			return f.submit(a)
		case "ctrl+r":
			f.show = !f.show
			return nil
		case "ctrl+g":
			pw := utils.GeneratePassword(utils.GenOptions{Length: 24, Numbers: true, Symbols: true})
			f.inputs[fSecret].SetValue(pw)
			f.gen.set(pw, 700*time.Millisecond)
			f.show = true
			return f.setFocus(fSecret)
		}
	}
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	if f.errField == f.focus {
		if _, ok := msg.(tea.KeyMsg); ok {
			f.err, f.errField = "", -1
		}
	}
	return cmd
}

func (f *formScreen) setSuggestions(cats []string) {
	f.inputs[fCategory].SetSuggestions(append(cats, "passwords", "tokens", "keys"))
}

func (f *formScreen) hints() string {
	return keyHint("tab/↓", "next", "shift+tab/↑", "back", "ctrl+g", "generate", "ctrl+r", "show/hide", "ctrl+s", "save", "esc", "cancel")
}

// barColor makes the focus bar glow as the highlight glides between fields.
func (f *formScreen) barColor(i int) lipgloss.Color {
	if f.errField == i && !f.errAt.IsZero() {
		return lipgloss.Color(dangerHex())
	}
	return fade(math.Abs(f.glow.pos - float64(i)))
}

func (f *formScreen) view(a *App, w, h int) string {
	f.setSuggestions(a.vault.categories())
	title := "New secret"
	if f.editing != nil {
		title = "Edit " + f.editing.Domain + ":" + f.editing.Tag
	}
	fw := min(56, w-8)
	rows := []string{brand(title, true), sMuted.Render("everything is AES-256 encrypted before it touches the database"), ""}

	for i := range f.inputs {
		// staggered entrance per field
		t := animProgress(f.appear.Add(time.Duration(i)*60*time.Millisecond), 260*time.Millisecond)
		bar := lipgloss.NewStyle().Foreground(f.barColor(i)).Render("┃")
		labelSt := sMuted
		if i == f.focus {
			labelSt = sBold.Foreground(cText)
		}
		f.inputs[i].Width = fw - 4
		input := f.inputs[i].View()
		if i == fSecret {
			switch {
			case f.gen.animating():
				input = f.gen.view(sBold.Foreground(cAccent), sAccent)
			case f.show && f.inputs[i].Value() != "":
				in := f.inputs[i]
				in.EchoMode = textinput.EchoNormal
				input = in.View()
			}
		}
		help := sSubtle.Render(fieldHelp[i])
		if f.errField == i && f.err != "" {
			help = sDanger.Render("✗ " + f.err)
		}
		block := bar + " " + labelSt.Render(fieldLabels[i]) + "\n" +
			bar + " " + input + "\n" +
			bar + " " + help
		if i == f.errField {
			block = shift(block, int(math.Round(f.shake.pos)), fw+10)
		}
		block = shift(block, int((1-easeOutCubic(t))*10), fw+10)
		rows = append(rows, block, "")
	}

	_, label := utils.Strength(utils.EstimateEntropy(f.inputs[fSecret].Value()))
	strength := sMuted.Render("strength ") + f.meter.ViewAs(f.strength.pos) + " " + strengthStyle(label).Render(label)
	if f.inputs[fSecret].Value() == "" {
		strength = sMuted.Render("strength ") + f.meter.ViewAs(0)
	}
	rows = append(rows, strength)
	if f.err != "" && f.errField < 0 {
		rows = append(rows, "", sDanger.Render("✗ "+f.err))
	}
	if f.saving {
		rows = append(rows, "", a.spin.View()+sMuted.Render(" encrypting & saving…"))
	}

	content := lipgloss.JoinVertical(lipgloss.Left, rows...)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

func strengthStyle(label string) lipgloss.Style {
	if label == "weak" {
		return sDanger
	}
	return sAccent
}
