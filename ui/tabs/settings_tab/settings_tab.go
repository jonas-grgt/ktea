package settings_tab

import (
	"ktea/kontext"
	"ktea/ui"
	"ktea/ui/components/statusbar"
	"ktea/ui/pages"
	"ktea/ui/pages/settings_page"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Model shows the settings menu, enter opens a group of settings and esc goes back to the menu.
type Model struct {
	ktx       *kontext.ProgramKtx
	themesDir string
	isDark    bool
	menu      *settings_page.Menu
	active    pages.Page
	statusbar *statusbar.Model
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	return ui.JoinVertical(lipgloss.Top,
		m.statusbar.View(ktx, renderer),
		m.active.View(ktx, renderer),
	)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" && m.active != m.menu {
		m.active = m.menu
		m.statusbar.SetProvider(m.active)
		return nil
	}
	m.statusbar.SetProvider(m.active)
	return m.active.Update(msg)
}

func (m *Model) ToThemesPage() tea.Cmd {
	m.active = settings_page.New(m.ktx, m.themesDir, m.isDark)
	m.statusbar.SetProvider(m.active)
	return nil
}

func (m *Model) ToDisplayPage() tea.Cmd {
	m.active = settings_page.NewDisplay(m.ktx)
	m.statusbar.SetProvider(m.active)
	return nil
}

func New(ktx *kontext.ProgramKtx, themesDir string, isDark bool, stsBar *statusbar.Model) *Model {
	m := &Model{
		ktx:       ktx,
		themesDir: themesDir,
		isDark:    isDark,
		statusbar: stsBar,
	}
	m.menu = settings_page.NewMenu(m)
	m.active = m.menu
	stsBar.SetProvider(m.active)
	return m
}
