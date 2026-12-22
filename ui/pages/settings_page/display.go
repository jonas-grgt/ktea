package settings_page

import (
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
)

// Display lists the display settings, enter changes the selected one and saves it.
type Display struct {
	ktx    *kontext.ProgramKtx
	table  table.Model
	border *border.Model
}

const (
	settingPreview = iota
	settingPreviewPosition
	settingShortcuts
	settingMouse
	settingLogo
)

func (m *Display) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	preview := m.ktx.Config().RecordsPreview
	shown, position := "Shown", "Right"
	if preview.Hidden {
		shown = "Hidden"
	}
	if preview.AtBottom() {
		position = "Bottom"
	}
	m.table.SetColumns([]table.Column{
		{Title: "Setting", Width: 24},
		{Title: "Value", Width: max(ktx.WindowWidth-32, 10)},
	})
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableHeight - 2)
	shortcuts := "Shown"
	if m.ktx.Config().HideShortcuts {
		shortcuts = "Hidden"
	}
	mouse := "Enabled"
	if m.ktx.Config().DisableMouse {
		mouse = "Disabled"
	}
	logo := "Shown"
	if m.ktx.Config().HideLogo {
		logo = "Hidden"
	}
	m.table.SetRows([]table.Row{
		settingPreview:         {"Record preview", shown},
		settingPreviewPosition: {"Record preview position", position},
		settingShortcuts:       {"Shortcuts footer", shortcuts},
		settingMouse:           {"Mouse", mouse},
		settingLogo:            {"Logo", logo},
	})
	return renderer.Render(m.border.View(ktable.View(&m.table)))
}

func (m *Display) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.Code == tea.KeyEnter {
			m.change()
			return nil
		}
	case ktable.RowActivatedMsg:
		m.change()
		return nil
	}
	return ktable.Update(&m.table, msg)
}

// change switches the selected setting to its other value.
func (m *Display) change() {
	cfg := m.ktx.Config()
	preview := cfg.RecordsPreview
	switch m.table.Cursor() {
	case settingPreview:
		preview.Hidden = !preview.Hidden
	case settingPreviewPosition:
		if preview.AtBottom() {
			preview.Position = config.PreviewRight
		} else {
			preview.Position = config.PreviewBottom
		}
	case settingShortcuts:
		cfg.SetHideShortcuts(!cfg.HideShortcuts)
		return
	case settingMouse:
		cfg.SetDisableMouse(!cfg.DisableMouse)
		return
	case settingLogo:
		cfg.SetHideLogo(!cfg.HideLogo)
		return
	}
	cfg.SetRecordsPreview(preview)
}

func (m *Display) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{Name: "Change", Keybinding: "enter"},
		{Name: "Go Back", Keybinding: "esc"},
	}
}

func (m *Display) Title() string {
	return "Settings / Display"
}

func NewDisplay(ktx *kontext.ProgramKtx) *Display {
	return &Display{
		ktx:    ktx,
		table:  ktable.NewDefaultTable(),
		border: border.New(border.WithTitle("Display")),
	}
}
