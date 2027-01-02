package kcon_create_page

import (
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"

	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/banner"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/connect"
)

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	if m.phase == picking {
		return m.pluginsView(ktx, renderer)
	}
	head := ""
	if level, text := m.message(); text != "" {
		head = banner.Render(level, text, ktx.WindowWidth)
		ktx.AvailableHeight -= lipgloss.Height(head)
	}
	m.vp.SetWidth(ktx.WindowWidth - 3)
	m.vp.SetHeight(ktx.AvailableHeight - 2)
	m.vp.SetContent(m.content())
	return ui.JoinVertical(lipgloss.Top, head, renderer.RenderWithStyle(m.vp.View(), styles.TextViewPort))
}

func (m *Model) pluginsView(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	bar := m.cmdBar.View(ktx, renderer)
	available := ktx.WindowWidth - 8
	typeCol, versionCol := available/8, available/5
	m.table.SetColumns([]table.Column{
		{Title: "Plugin", Width: available - typeCol - versionCol},
		{Title: "Type", Width: typeCol},
		{Title: "Version", Width: versionCol},
	})
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableHeight - 2)
	return ui.JoinVertical(lipgloss.Top, bar, m.border.View(ktable.View(&m.table)))
}

func (m *Model) content() string {
	switch {
	case m.phase == loading:
		text := "Loading the installed plugins…"
		switch {
		case m.cloned != "":
			text = "Loading the config of " + m.cloned + "…"
		case m.plugins != nil:
			text = "Loading the settings of the plugin…"
		}
		return styles.FG(styles.Current.TextMuted).Render(text)
	case m.phase == finished && m.outcome.Details != "":
		return strings.ReplaceAll(m.outcome.Details, "\t", "    ")
	case m.config != "":
		if m.showSecrets {
			return ui.PrettyPrintJson(m.config)
		}
		return ui.PrettyPrintJson(connect.HideSecrets(m.config))
	default:
		return ""
	}
}

// message tells how far creating the connector is, or how it ended.
func (m *Model) message() (banner.Level, string) {
	switch m.phase {
	case checking:
		return banner.Progress, "Checking the config…"
	case reviewing:
		return banner.Warning, "Not created yet: " + keymap.Hint(actionCreate) + " creates " + m.name + " and starts it"
	case creating:
		return banner.Progress, "Creating " + m.name + "…"
	case following:
		return banner.Progress, "Created, waiting for the tasks to start…"
	case finished:
		return m.outcome.Level, m.outcome.Level.Mark() + m.outcome.Title
	default:
		return banner.Progress, ""
	}
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	edit := func(name string) statusbar.Shortcut {
		return statusbar.Shortcut{Name: name, Keybinding: keymap.Hint(actionEdit)}
	}
	back := func(name string) statusbar.Shortcut {
		return statusbar.Shortcut{Name: name, Keybinding: keymap.Hint(actionBack)}
	}
	switch {
	case m.phase == picking:
		if m.cmdBar.IsFocussed() {
			return m.cmdBar.Shortcuts()
		}
		return []statusbar.Shortcut{
			{Name: "Use Plugin", Keybinding: keymap.Hint(actionPick)},
			{Name: "Search", Keybinding: cmdbar.SearchHint()},
			back("Go Back"),
		}
	case m.phase == editing || m.phase == creating:
		return nil
	case m.phase == reviewing:
		shortcuts := []statusbar.Shortcut{
			{Name: "Create", Keybinding: keymap.Hint(actionCreate)}, edit("Edit Again"), back("Discard"),
		}
		if connect.HideSecrets(m.config) != m.config {
			shortcuts = append(shortcuts, connect.SecretsShortcut(m.showSecrets, keymap.Hint(actionSecrets)))
		}
		return shortcuts
	case m.phase == finished && m.created:
		return []statusbar.Shortcut{edit("Edit Config"), back("Back to Connectors")}
	case m.phase == finished && m.unclear && m.pending != "":
		return []statusbar.Shortcut{edit("Edit Again"), back("Back to Connectors")}
	case m.phase == finished && m.pending != "":
		return []statusbar.Shortcut{edit("Edit Again"), back("Discard")}
	case m.phase == loading || m.phase == checking:
		return []statusbar.Shortcut{back("Cancel")}
	default:
		return []statusbar.Shortcut{back("Go Back")}
	}
}
