package kcon_config_page

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/diff"
)

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	head := m.notifier.View(ktx, renderer)
	if banner := m.banner(ktx.WindowWidth); banner != "" {
		ktx.AvailableHeight -= lipgloss.Height(banner)
		head = ui.JoinVertical(lipgloss.Top, head, banner)
	}

	// the box has its full size while the config is read, so the page does not jump when it arrives
	m.vp.SetWidth(ktx.WindowWidth - 3)
	m.vp.SetHeight(ktx.AvailableHeight - 2)
	m.vp.SetContent(m.content(ktx.WindowWidth - 4))
	return ui.JoinVertical(lipgloss.Top, head, renderer.RenderWithStyle(m.vp.View(), styles.TextViewPort))
}

func (m *Model) content(width int) string {
	switch m.phase {
	case checking, reviewing, applying, following:
		return strings.Join(m.diff(width), "\n")
	case finished:
		if m.outcome.details != "" {
			return strings.ReplaceAll(m.outcome.details, "\t", "    ")
		}
	}
	switch {
	case m.config != "":
		// highlighted on every render to follow the theme
		return ui.PrettyPrintJson(m.config)
	case m.failed:
		return ""
	default:
		return styles.FG(styles.Current.TextMuted).Render("Loading config…")
	}
}

// diff is what the edit changes. Once applied m.config is the edited one, so it is kept from before.
func (m *Model) diff(width int) []string {
	if m.phase != following {
		m.hunks = diff.Lines(m.config, m.edited)
	}
	return diff.Render(m.hunks, width)
}

// banner tells how far the edit is, or how it ended. It is empty when nothing is edited.
func (m *Model) banner(width int) string {
	text, c := "", styles.Current.TextMuted
	switch m.phase {
	case checking:
		text = "Checking the config…"
	case reviewing:
		text, c = "Not applied yet: "+keymap.Hint(actionApply)+" applies these changes and restarts the tasks", styles.Current.Highlight
		if m.changedMeanwhile {
			text = "Not applied, the config was changed in the meantime. This is the difference with the new one: " +
				keymap.Hint(actionApply) + " applies it"
		}
	case applying:
		text = "Applying the config…"
	case following:
		text = "Applied, waiting for the tasks to start…"
	case finished:
		text, c = m.outcome.title, m.outcome.level.color()
		text = map[level]string{success: "✔ ", warning: "! ", failure: "✘ "}[m.outcome.level] + text
	default:
		return ""
	}
	return styles.CmdBarWithWidth(width - cmdbar.BorderedPadding).
		BorderForeground(c).
		Render(styles.FG(c).Bold(true).Render(text))
}

func (l level) color() color.Color {
	switch l {
	case success:
		return styles.Current.Success
	case failure:
		return styles.Current.Error
	default:
		return styles.Current.Highlight
	}
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	edit := statusbar.Shortcut{Name: "Edit", Keybinding: keymap.Hint(actionEdit)}
	back := func(name string) statusbar.Shortcut {
		return statusbar.Shortcut{Name: name, Keybinding: keymap.Hint(actionBack)}
	}
	switch m.phase {
	case opening, checking:
		return []statusbar.Shortcut{back("Cancel")}
	case reviewing:
		edit.Name = "Edit Again"
		return []statusbar.Shortcut{
			{Name: "Apply", Keybinding: keymap.Hint(actionApply)}, edit, back("Discard"),
		}
	case editing, applying:
		return nil
	case following:
		return []statusbar.Shortcut{back("Back to Config")}
	case finished:
		if m.pending != "" {
			edit.Name = "Edit Again"
			return []statusbar.Shortcut{edit, back("Discard")}
		}
		return []statusbar.Shortcut{edit, back("Back to Config")}
	default:
		return []statusbar.Shortcut{
			edit,
			{Name: "Copy Config", Keybinding: keymap.Hint(actionCopy)},
			back("Go Back"),
		}
	}
}
