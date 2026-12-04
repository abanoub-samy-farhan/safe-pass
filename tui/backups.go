package tui

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/abanoub-samy-farhan/safe-pass/store"
	"github.com/abanoub-samy-farhan/safe-pass/utils"
)

type backupsMsg struct {
	files []store.BackupFile
	err   error
}

type backupDoneMsg struct {
	path string
	n    int
	err  error
}

type restorePreviewMsg struct {
	file      store.BackupFile
	entries   []store.RawEntry
	conflicts int
	err       error
}

type restoreDoneMsg struct {
	written, skipped int
	err              error
}

type backupsScreen struct {
	files   []store.BackupFile
	cursor  int
	cursorY spring
	loaded  bool
	working bool
	appear  time.Time
	newest  string // highlight a freshly created backup
	newAt   time.Time
}

func newBackupsScreen() backupsScreen {
	return backupsScreen{cursorY: newSpring(14, 0.8)}
}

func (b *backupsScreen) enter(a *App) tea.Cmd {
	b.appear = time.Now()
	return b.load()
}

func (b *backupsScreen) load() tea.Cmd {
	return func() tea.Msg {
		files, err := store.ListBackups()
		return backupsMsg{files: files, err: err}
	}
}

func (b backupsScreen) animating() bool {
	return b.cursorY.moving() ||
		time.Since(b.appear) < staggerDur+time.Duration(min(len(b.files), 12))*staggerStep ||
		(!b.newAt.IsZero() && time.Since(b.newAt) < 1500*time.Millisecond)
}

func (b *backupsScreen) step() { b.cursorY.step(); b.cursorY.settle() }

func (b *backupsScreen) move(d int) {
	if len(b.files) == 0 {
		return
	}
	b.cursor = max(0, min(len(b.files)-1, b.cursor+d))
	b.cursorY.target = float64(b.cursor)
}

func (b *backupsScreen) update(a *App, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case backupsMsg:
		b.loaded = true
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		b.files = msg.files
		b.cursor = 0
		for i, f := range b.files {
			if f.Path == b.newest {
				b.cursor = i
			}
		}
		b.cursorY.pos, b.cursorY.target = float64(b.cursor), float64(b.cursor)
		return nil

	case backupDoneMsg:
		b.working = false
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		b.newest, b.newAt = msg.path, time.Now()
		return tea.Batch(b.load(), a.notify(toastSuccess, "Backed up "+plural(msg.n, "secret")))

	case restorePreviewMsg:
		b.working = false
		if msg.err != nil {
			return a.notify(toastError, "Cannot read backup: "+msg.err.Error())
		}
		entries := msg.entries
		body := fmt.Sprintf("%s contains %s.", msg.file.Time().Format("Jan 2 2006, 15:04"), plural(len(entries), "secret"))
		options := []string{"Cancel", "Restore"}
		if msg.conflicts > 0 {
			body += fmt.Sprintf("\n%s already exist in your vault.", plural(msg.conflicts, "entry"))
			options = []string{"Cancel", "Skip existing", "Overwrite all"}
		}
		return a.openModal(newModal("Restore backup?", body, options, 1, msg.conflicts > 0,
			func(a *App, c int) tea.Cmd {
				if c == 0 {
					return nil
				}
				overwrite := msg.conflicts == 0 || c == 2
				b.working = true
				return tea.Batch(a.startSpin(), func() tea.Msg {
					w, s, err := a.st.Restore(a.ctx, entries, overwrite)
					return restoreDoneMsg{written: w, skipped: s, err: err}
				})
			}))

	case restoreDoneMsg:
		b.working = false
		if msg.err != nil {
			return a.notify(toastError, msg.err.Error())
		}
		text := "Restored " + plural(msg.written, "secret")
		if msg.skipped > 0 {
			text += fmt.Sprintf(" · skipped %d", msg.skipped)
		}
		return tea.Batch(a.vault.load(a, ""), a.notify(toastSuccess, text))

	case tea.KeyMsg:
		if b.working {
			return nil
		}
		switch msg.String() {
		case "esc", "q":
			return a.goTo(ScreenVault, -1)
		case "up", "k":
			b.move(-1)
		case "down", "j":
			b.move(1)
		case "home", "g":
			b.move(-len(b.files))
		case "end", "G":
			b.move(len(b.files))
		case "n", "b":
			b.working = true
			return tea.Batch(a.startSpin(), func() tea.Msg {
				p, n, err := a.st.Backup(a.ctx)
				return backupDoneMsg{path: p, n: n, err: err}
			})
		case "enter", "r":
			if len(b.files) == 0 {
				return nil
			}
			f := b.files[b.cursor]
			b.working = true
			return tea.Batch(a.startSpin(), func() tea.Msg {
				entries, err := store.ReadBackup(f.Path)
				if err != nil {
					return restorePreviewMsg{err: err}
				}
				c, err := a.st.Conflicts(a.ctx, entries)
				return restorePreviewMsg{file: f, entries: entries, conflicts: len(c), err: err}
			})
		}
	}
	return nil
}

func (b *backupsScreen) hints() string {
	return keyHint("↑/↓", "move", "n", "new backup", "enter", "restore", "esc", "back")
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/1024/1024)
	}
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d.Minutes()), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour") + " ago"
	case d < 60*24*time.Hour:
		return plural(int(d.Hours()/24), "day") + " ago"
	default:
		return plural(int(d.Hours()/24/30), "month") + " ago"
	}
}

func (b *backupsScreen) view(a *App, w, h int) string {
	title := brand("Backups", true)
	sub := sMuted.Render("encrypted snapshots in ") + sText.Render(shortPath(utils.BackupDir()))
	cw := min(72, w-4)

	if b.loaded && len(b.files) == 0 {
		empty := lipgloss.JoinVertical(lipgloss.Center, title, sub, "", "",
			sMuted.Render("No backups yet — press ")+sKey.Render("n")+sMuted.Render(" to create one"))
		if b.working {
			empty += "\n\n" + a.spin.View() + sMuted.Render(" creating backup…")
		}
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, empty)
	}

	maxRows := max((h-8)/2, 1)
	start := 0
	if b.cursor >= maxRows {
		start = b.cursor - maxRows + 1
	}
	var rows []string
	for i := start; i < len(b.files) && i < start+maxRows; i++ {
		f := b.files[i]
		pos := i - start
		at := b.appear.Add(time.Duration(pos) * staggerStep)
		if time.Now().Before(at) {
			rows = append(rows, "", "")
			continue
		}
		off := int((1 - easeOutCubic(animProgress(at, staggerDur))) * 12)

		// cursor glows on the row closest to the spring position
		dist := b.cursorY.pos - float64(i)
		if dist < 0 {
			dist = -dist
		}
		bar := "  "
		nameSt, metaSt := sText, sMuted
		if dist < 0.5 {
			bar = brand("▌", true) + " "
			nameSt = sBold.Foreground(cAccent)
		}
		badge := ""
		if f.Path == b.newest && time.Since(b.newAt) < 1500*time.Millisecond {
			badge = "  " + sAccent.Render("● new")
		}
		line1 := bar + nameSt.Render(f.Time().Format("Mon, Jan 2 2006 · 15:04:05")) + badge
		line2 := bar + metaSt.Render(ago(f.Time())+" · "+humanSize(f.Size)+" · "+f.Name)
		pad := strings.Repeat(" ", off)
		rows = append(rows, ansiTruncate(pad+line1, cw), ansiTruncate(pad+line2, cw))
	}

	status := sMuted.Render(plural(len(b.files), "snapshot"))
	if b.working {
		status = a.spin.View() + sMuted.Render(" working…")
	}
	list := lipgloss.NewStyle().Width(cw).Render(strings.Join(rows, "\n"))
	content := lipgloss.JoinVertical(lipgloss.Left, title, sub, "", list, "", status)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

func shortPath(p string) string {
	if home, err := utils.UserHome(); err == nil && strings.HasPrefix(p, home) {
		return filepath.Join("~", strings.TrimPrefix(p, home))
	}
	return p
}
