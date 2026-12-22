package settings_page

import (
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
)

type Navigator interface {
	ToThemesPage() tea.Cmd
	ToDisplayPage() tea.Cmd
	ToKeysPage() tea.Cmd
}

type menuItem struct {
	name, description string
	open              func(Navigator) tea.Cmd
}

var menuItems = []menuItem{
	{"Themes", "Colors of ktea", Navigator.ToThemesPage},
	{"Display", "How the selected record is previewed", Navigator.ToDisplayPage},
	{"Key Bindings", "The keys of every action, saved in key-map.yaml", Navigator.ToKeysPage},
}

// Menu lists the groups of settings, enter opens the selected one.
type Menu struct {
	navigator Navigator
	table     table.Model
	border    *border.Model
}

func (m *Menu) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	rows := make([]table.Row, len(menuItems))
	for i, item := range menuItems {
		rows[i] = table.Row{item.name, item.description}
	}
	m.table.SetColumns([]table.Column{
		{Title: "Settings", Width: 20},
		{Title: "Description", Width: max(ktx.WindowWidth-28, 10)},
	})
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableHeight - 2)
	m.table.SetRows(rows)
	return renderer.Render(m.border.View(ktable.View(&m.table)))
}

func (m *Menu) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.Code == tea.KeyEnter {
			return menuItems[m.table.Cursor()].open(m.navigator)
		}
	case ktable.RowActivatedMsg:
		return menuItems[m.table.Cursor()].open(m.navigator)
	}
	return ktable.Update(&m.table, msg)
}

func (m *Menu) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{{Name: "Open", Keybinding: "enter"}}
}

func (m *Menu) Title() string {
	return "Settings"
}

func NewMenu(navigator Navigator) *Menu {
	return &Menu{
		navigator: navigator,
		table:     ktable.NewDefaultTable(),
		border:    border.New(border.WithTitle("Settings")),
	}
}
