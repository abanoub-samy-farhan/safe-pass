package tui

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/store"
)

const (
	staggerStep = 35 * time.Millisecond
	staggerDur  = 320 * time.Millisecond
	allTab      = "all"
)

// ---------------------------------------------------------------- messages

type secretPurpose int

const (
	forCopy secretPurpose = iota
	forReveal
	forEdit
)

type entriesMsg struct {
	entries   []store.Entry
	err       error
	selectKey string
}

type secretMsg struct {
	entry   store.Entry
	secret  string
	err     error
	purpose secretPurpose
}

type deletedMsg struct {
	entry store.Entry
	err   error
}

// ---------------------------------------------------------------- items

type entryItem struct{ store.Entry }

func (i entryItem) FilterValue() string { return i.Domain + ":" + i.Tag }

type entryDelegate struct{ v *vaultScreen }

func (d entryDelegate) Height() int                         { return 2 }
func (d entryDelegate) Spacing() int                        { return 1 }
func (d entryDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d entryDelegate) Render(w io.Writer, m list.Model, index int, li list.Item) {
	it, ok := li.(entryItem)
	if !ok {
		return
	}
	// staggered slide-in
	pos := index - m.Paginator.Page*m.Paginator.PerPage
	t := animProgress(d.v.appear.Add(time.Duration(pos)*staggerStep), staggerDur)
	if time.Now().Before(d.v.appear.Add(time.Duration(pos) * staggerStep)) {
		fmt.Fprint(w, " \n ")
		return
	}
	offset := int((1 - easeOutCubic(t)) * 14)

	selected := index == m.Index()
	matches := m.MatchesForItem(index)

	domBase, tagBase := sText, sMuted
	if selected {
		domBase = sBold.Foreground(cAccent)
		tagBase = sAccent
	}
	hl := lipgloss.NewStyle().Underline(true).Foreground(cAccent).Bold(true)

	// split filter matches between the domain and tag parts
	dl := len([]rune(it.Domain))
	var dm, tm []int
	for _, i := range matches {
		if i < dl {
			dm = append(dm, i)
		} else if i > dl {
			tm = append(tm, i-dl-1)
		}
	}
	dom := lipgloss.StyleRunes(it.Domain, dm, hl.Inherit(domBase), domBase)
	tag := lipgloss.StyleRunes(it.Tag, tm, hl.Inherit(tagBase), tagBase)

	bar := "  "
	if selected {
		bar = brand("▌", true) + " "
	}
	title := bar + dom + sSubtle.Render(":") + tag
	if d.v.flashKey == it.Key() && time.Since(d.v.flashAt) < 1500*time.Millisecond {
		title += "  " + sAccent.Render("✓ copied")
	}
	desc := "  " + sMuted.Render("  "+categoryIcon(it.Category)+" "+it.Category)
	if selected {
		desc = brand("▌", true) + " " + sMuted.Render(" "+categoryIcon(it.Category)+" "+it.Category)
	}
	pad := strings.Repeat(" ", offset)
	width := m.Width()
	fmt.Fprint(w, ansiTruncate(pad+title, width)+"\n"+ansiTruncate(pad+desc, width))
}

func categoryIcon(cat string) string {
	c := strings.ToLower(cat)
	switch {
	case strings.Contains(c, "pass"):
		return "⚿"
	case strings.Contains(c, "token"):
		return "◈"
	case strings.Contains(c, "key"):
		return "⚷"
	case strings.Contains(c, "card") || strings.Contains(c, "bank"):
		return "▭"
	default:
		return "◆"
	}
}

// ---------------------------------------------------------------- screen

type vaultScreen struct {
	entries []store.Entry
	tabs    []string
	tab     int
	tabX    spring
	tabW    spring
	list    list.Model
	loading bool
	loaded  bool
	appear  time.Time

	revealKey string
	reveal    scramble
	flashKey  string
	flashAt   time.Time
	pending   map[string]bool
}

func newVaultScreen() vaultScreen {
	return vaultScreen{tabs: []string{allTab}, tabX: newSpring(12, 0.7), tabW: newSpring(12, 0.7)}
}

// init wires the list; it needs a stable pointer to the screen for the delegate.
func (v *vaultScreen) initList() {
	l := list.New(nil, entryDelegate{v: v}, 40, 10)
	l.SetShowTitle(false)
	l.SetShowHelp(false)
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(true)
	l.SetShowFilter(false) // the vault renders its own search line
	l.SetStatusBarItemName("secret", "secrets")
	l.DisableQuitKeybindings()
	l.FilterInput.Prompt = "⌕ "
	l.FilterInput.PromptStyle = sAccent
	l.FilterInput.Cursor.Style = sAccent
	l.Styles.NoItems = sMuted.Padding(0, 2)
	l.Styles.PaginationStyle = lipgloss.NewStyle().PaddingLeft(2)
	l.Paginator.ActiveDot = sAccent.Render("●")
	l.Paginator.InactiveDot = sSubtle.Render("●")
	v.list = l
}

func (v *vaultScreen) animating() bool {
	if v.tabX.moving() || v.tabW.moving() || v.reveal.animating() {
		return true
	}
	if !v.appear.IsZero() && time.Since(v.appear) < staggerDur+time.Duration(v.list.Paginator.PerPage)*staggerStep {
		return true
	}
	return v.flashKey != "" && time.Since(v.flashAt) < 1600*time.Millisecond
}

func (v *vaultScreen) step() {
	v.tabX.step()
	v.tabX.settle()
	v.tabW.step()
	v.tabW.settle()
}

func (v *vaultScreen) enter() { v.appear = time.Now() }

func (v *vaultScreen) hideSecret() {
	v.revealKey = ""
	v.reveal = scramble{}
}

func (v *vaultScreen) load(a *App, selectKey string) tea.Cmd {
	v.loading = true
	return tea.Batch(a.startSpin(), func() tea.Msg {
		entries, err := a.st.List(a.ctx)
		return entriesMsg{entries: entries, err: err, selectKey: selectKey}
	})
}

func (v *vaultScreen) categoryHint() string {
	if v.tab > 0 && v.tab < len(v.tabs) {
		return v.tabs[v.tab]
	}
	return "passwords"
}

func (v *vaultScreen) categories() []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range v.entries {
		if !seen[e.Category] {
			seen[e.Category] = true
			out = append(out, e.Category)
		}
	}
	return out
}

func (v *vaultScreen) applyTab(selectKey string) tea.Cmd {
	cat := v.tabs[v.tab]
	var items []list.Item
	sel := 0
	for _, e := range v.entries {
		if cat == allTab || e.Category == cat {
			if e.Key() == selectKey {
				sel = len(items)
			}
			items = append(items, entryItem{e})
		}
	}
	cmd := v.list.SetItems(items)
	v.list.Select(sel)
	v.hideSecret()
	v.appear = time.Now()
	return cmd
}

func (v *vaultScreen) listSize(w, bodyH int) (int, int) {
	lw := w
	if w >= 90 {
		lw = w * 45 / 100
	}
	return lw, max(bodyH-3, 3)
}

func (v *vaultScreen) selected() (store.Entry, bool) {
	it, ok := v.list.SelectedItem().(entryItem)
	return it.Entry, ok
}

func (v *vaultScreen) fetch(a *App, e store.Entry, p secretPurpose) tea.Cmd {
	return func() tea.Msg {
		s, err := a.st.Get(a.ctx, e)
		return secretMsg{entry: e, secret: s, err: err, purpose: p}
	}
}

func (v *vaultScreen) setTab(i int) tea.Cmd {
	if len(v.tabs) == 0 {
		return nil
	}
	v.tab = (i + len(v.tabs)) % len(v.tabs)
	return v.applyTab("")
}

func (v *vaultScreen) update(a *App, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case entriesMsg:
		v.loading = false
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		v.entries = msg.entries
		cur := ""
		if v.tab < len(v.tabs) {
			cur = v.tabs[v.tab]
		}
		v.tabs = append([]string{allTab}, v.categories()...)
		v.tab = 0
		for i, t := range v.tabs {
			if t == cur {
				v.tab = i
			}
		}
		if sel, ok := store.ParseKey(msg.selectKey); ok && v.tabs[v.tab] != allTab && v.tabs[v.tab] != sel.Category {
			v.tab = 0
		}
		v.loaded = true
		return v.applyTab(msg.selectKey)

	case secretMsg:
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		switch msg.purpose {
		case forCopy:
			v.flashKey, v.flashAt = msg.entry.Key(), time.Now()
			return a.copySecret(msg.entry.Domain+":"+msg.entry.Tag, msg.secret)
		case forReveal:
			if cur, ok := v.selected(); ok && cur == msg.entry {
				v.revealKey = msg.entry.Key()
				v.reveal.set(msg.secret, 550*time.Millisecond)
			}
		case forEdit:
			a.form.reset(&msg.entry, msg.entry.Category, msg.secret)
			return a.goTo(ScreenForm, 1)
		}
		return nil

	case deletedMsg:
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		return tea.Batch(v.load(a, ""), a.notify(toastSuccess, "Deleted "+msg.entry.Domain+":"+msg.entry.Tag))

	case tea.KeyMsg:
		if v.list.SettingFilter() {
			break
		}
		e, hasSel := v.selected()
		switch msg.String() {
		case "q":
			return a.quit("")
		case "esc":
			if v.list.IsFiltered() {
				v.list.ResetFilter()
				v.appear = time.Now()
			}
			return nil
		case "tab", "right", "l":
			return v.setTab(v.tab + 1)
		case "shift+tab", "left", "h":
			return v.setTab(v.tab - 1)
		case "enter", "c", "y":
			if hasSel {
				return v.fetch(a, e, forCopy)
			}
			return nil
		case " ", "v":
			if !hasSel {
				return nil
			}
			if v.revealKey == e.Key() {
				v.hideSecret()
				return nil
			}
			return v.fetch(a, e, forReveal)
		case "a", "n":
			a.form.reset(nil, v.categoryHint(), "")
			return a.goTo(ScreenForm, 1)
		case "e":
			if hasSel {
				return v.fetch(a, e, forEdit)
			}
			return nil
		case "d", "delete", "x":
			if !hasSel {
				return nil
			}
			return a.openModal(newModal("Delete secret?",
				"This permanently removes "+sBold.Render(e.Domain+":"+e.Tag)+"\nfrom "+e.Category+". There is no undo.",
				[]string{"Cancel", "Delete"}, 0, true,
				func(a *App, choice int) tea.Cmd {
					if choice != 1 {
						return nil
					}
					return func() tea.Msg {
						_, err := a.st.Delete(a.ctx, e)
						return deletedMsg{entry: e, err: err}
					}
				}))
		case "t":
			return a.cycleTheme()
		case "g":
			return a.goTo(ScreenGen, 1)
		case "b":
			return a.goTo(ScreenBackups, 1)
		case "r":
			return v.load(a, "")
		case "L", "ctrl+l":
			return a.lockNow("Vault locked")
		}
	}

	prev, _ := v.selected()
	prevPage := v.list.Paginator.Page
	var cmd tea.Cmd
	v.list, cmd = v.list.Update(msg)
	if cur, _ := v.selected(); cur != prev {
		v.hideSecret()
	}
	if v.list.Paginator.Page != prevPage {
		v.appear = time.Now()
	}
	return cmd
}

func (v *vaultScreen) hints() string {
	if v.list.SettingFilter() {
		return keyHint("enter", "apply filter", "esc", "clear")
	}
	return keyHint("↑/↓", "move", "←/→", "category", "enter", "copy", "space", "reveal",
		"a", "add", "e", "edit", "d", "delete", "/", "search", "g", "generate", "b", "backups", "t", "theme", "L", "lock", "q", "quit")
}

// ---------------------------------------------------------------- view

func (v *vaultScreen) tabsView(w int) (string, string) {
	var parts []string
	x := 1
	var tx, tw int
	for i, t := range v.tabs {
		label := t
		if t == allTab {
			label = "All"
		}
		count := 0
		for _, e := range v.entries {
			if t == allTab || e.Category == t {
				count++
			}
		}
		var r string
		if i == v.tab {
			r = sBold.Foreground(cText).Render(" "+label+" ") + sAccent.Render(itoa(count)) + " "
			tx, tw = x, lipgloss.Width(r)
		} else {
			r = sMuted.Render(" "+label+" ") + sSubtle.Render(itoa(count)) + " "
		}
		parts = append(parts, r)
		x += lipgloss.Width(r) + 1
	}
	// animate underline toward the active tab
	if v.tabX.target != float64(tx) || v.tabW.target != float64(tw) {
		if v.tabW.target == 0 {
			v.tabX.pos, v.tabW.pos = float64(tx), float64(tw)
		}
		v.tabX.target, v.tabW.target = float64(tx), float64(tw)
	}
	line := " " + strings.Join(parts, " ")
	ux := int(v.tabX.pos + 0.5)
	uw := max(int(v.tabW.pos+0.5), 1)
	under := strings.Repeat(" ", max(ux, 0)) + brand(strings.Repeat("━", uw), false)
	return ansiTruncate(line, w), ansiTruncate(under, w)
}

func (v *vaultScreen) view(a *App, w, h int) string {
	lw, lh := v.listSize(w, h)
	lh = v.listHeight(lh)
	if v.list.Width() != lw || v.list.Height() != lh {
		v.list.SetSize(lw, lh)
	}
	tabs, under := v.tabsView(w)

	if v.loaded && len(v.entries) == 0 {
		empty := lipgloss.JoinVertical(lipgloss.Center,
			accentBlock(padClosed, 1, 0.5), "",
			sBold.Foreground(cText).Render("Your vault is empty"),
			sMuted.Render("press ")+sKey.Render("a")+sMuted.Render(" to add your first secret, or ")+sKey.Render("g")+sMuted.Render(" to generate one"),
		)
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, empty)
	}

	var filter string
	if v.list.SettingFilter() || v.list.IsFiltered() {
		filter = " " + v.list.FilterInput.View()
		if !v.list.SettingFilter() {
			filter = " " + sAccent.Render("⌕ ") + sText.Render(v.list.FilterValue()) + sMuted.Render("  ("+plural(len(v.list.VisibleItems()), "match")+", esc to clear)")
		}
	}

	left := v.list.View()
	if filter != "" {
		left = lipgloss.JoinVertical(lipgloss.Left, filter, "", left)
	}
	left = lipgloss.NewStyle().Width(lw).Render(fit(left, lw, h-3))
	body := left
	if w >= 90 {
		body = lipgloss.JoinHorizontal(lipgloss.Top, left, v.detail(a, w-lw-2, h-3))
	}
	return lipgloss.JoinVertical(lipgloss.Left, tabs, under, "", body)
}

// listHeight accounts for the filter line shown above the list.
func (v *vaultScreen) listHeight(h int) int {
	if v.list.SettingFilter() || v.list.IsFiltered() {
		return h - 2
	}
	return h
}

func (v *vaultScreen) detail(a *App, w, h int) string {
	e, ok := v.selected()
	if !ok {
		return ""
	}
	var secret string
	if v.revealKey == e.Key() {
		secret = v.reveal.view(sBold.Foreground(cAccent), sSubtle)
	} else {
		secret = sMuted.Render(strings.Repeat("•", 14))
	}
	label := func(s string) string { return sSubtle.Render(strings.ToUpper(s)) }
	row := func(k, val string) string {
		return label(k) + "\n" + sText.Render(val)
	}
	content := lipgloss.JoinVertical(lipgloss.Left,
		brand(e.Domain, true),
		sMuted.Render(categoryIcon(e.Category)+" "+e.Category+" · "+e.Tag),
		"",
		row("category", e.Category),
		"",
		row("domain", e.Domain),
		"",
		row("tag", e.Tag),
		"",
		label("secret")+"\n"+secret,
		"",
		keyHint("enter", "copy", "space", "reveal")+"\n"+keyHint("e", "edit", "d", "delete"),
	)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cSubtle).
		Padding(1, 2).
		MarginLeft(1).
		Width(max(w-3, 20)).
		Render(content)
}
