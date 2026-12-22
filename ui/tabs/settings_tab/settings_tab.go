package settings_tab

import (
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages"
	"github.com/jonas-grgt/ktea/ui/pages/settings_page"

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
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" && m.active != m.menu && !capturesEsc(m.active) {
		m.active = m.menu
		m.statusbar.SetProvider(m.active)
		return nil
	}
	m.statusbar.SetProvider(m.active)
	return m.active.Update(msg)
}

// capturesEsc reports whether the page uses esc itself, e.g. to close a popup, instead of going back to the menu.
func capturesEsc(page pages.Page) bool {
	p, ok := page.(interface{ CapturesEsc() bool })
	return ok && p.CapturesEsc()
}

func (m *Model) ToKeysPage() tea.Cmd {
	m.active = settings_page.NewKeys(config.KeymapPath())
	m.statusbar.SetProvider(m.active)
	return nil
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
