package kcon_config_page

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/banner"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/connect"
	"github.com/jonas-grgt/ktea/ui/diff"
)

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	head := m.notifier.View(ktx, renderer)
	if b := m.banner(ktx.WindowWidth); b != "" {
		ktx.AvailableHeight -= lipgloss.Height(b)
		head = ui.JoinVertical(lipgloss.Top, head, b)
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
		if m.outcome.Details != "" {
			return strings.ReplaceAll(m.outcome.Details, "\t", "    ")
		}
	}
	switch {
	case m.config != "":
		// highlighted on every render to follow the theme
		return ui.PrettyPrintJson(m.visible(m.config))
	case m.failed:
		return ""
	default:
		return styles.FG(styles.Current.TextMuted).Render("Loading config…")
	}
}

// visible is config as it is shown.
func (m *Model) visible(config string) string {
	if m.showSecrets {
		return config
	}
	return m.types.Hide(config)
}

// visibleEdit is the edited config as it is shown, in which secrets that changed can be told apart.
func (m *Model) visibleEdit() string {
	if m.showSecrets {
		return m.edited
	}
	return m.types.HideSince(m.config, m.edited)
}

func (m *Model) hidesSecrets() bool { return m.visible(m.config) != m.config }

// diff is what the edit changes. Once applied m.config is the edited one, so it is kept from before.
func (m *Model) diff(width int) []string {
	if m.phase != following {
		m.hunks = diff.Lines(m.visible(m.config), m.visibleEdit())
	}
	return diff.Render(m.hunks, width)
}

// banner tells how far the edit is, or how it ended. When nothing is edited it tells
// why all values are hidden, if they are.
func (m *Model) banner(width int) string {
	text, level := "", banner.Progress
	switch m.phase {
	case checking:
		text = "Checking the config…"
	case reviewing:
		text, level = "Not applied yet: "+keymap.Hint(actionApply)+" applies these changes and restarts the tasks", banner.Warning
		if m.changedMeanwhile {
			text = "Not applied, the config was changed in the meantime. This is the difference with the new one: " +
				keymap.Hint(actionApply) + " applies it"
		}
	case applying:
		text = "Applying the config…"
	case following:
		text = "Applied, waiting for the tasks to start…"
	case finished:
		text, level = m.outcome.Level.Mark()+m.outcome.Title, m.outcome.Level
	case viewing:
		switch {
		case m.config == "" || m.showSecrets:
			return ""
		case m.typesPending:
			text = "Asking Connect which values are secret, they are all hidden until then…"
		case m.typesErr != nil:
			text, level = "All values are hidden, Connect did not tell which are secret: "+m.typesErr.Error(), banner.Warning
		default:
			return ""
		}
	default:
		return ""
	}
	return banner.Render(level, text, width)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	shortcuts := m.phaseShortcuts()
	reviewed := m.phase == reviewing && m.types.Hide(m.edited) != m.edited
	if reviewed || (m.phase == viewing && m.types.Hide(m.config) != m.config) {
		return append(shortcuts, connect.SecretsShortcut(m.showSecrets, keymap.Hint(actionSecrets)))
	}
	return shortcuts
}

func (m *Model) phaseShortcuts() []statusbar.Shortcut {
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
