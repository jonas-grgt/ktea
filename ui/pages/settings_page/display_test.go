package settings_page

import (
	"testing"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/tests"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestDisplay(t *testing.T) {
	newPage := func() (*Display, *config.Config) {
		cfg := config.New(config.NewInMemoryConfigIO(&config.Config{}))
		ktx := tests.NewKontext(tests.WithConfig(cfg))
		page := NewDisplay(ktx)
		page.View(ktx, tests.Renderer) // lays out the table
		return page, cfg
	}
	render := func(page *Display) string {
		return ansi.Strip(page.View(page.ktx, tests.Renderer))
	}

	t.Run("shows the preview on the right by default", func(t *testing.T) {
		page, _ := newPage()

		r := render(page)

		assert.Regexp(t, `Record preview\s+Shown`, r)
		assert.Regexp(t, `Record preview position\s+Right`, r)
	})

	t.Run("enter hides and shows the preview, saving it", func(t *testing.T) {
		page, cfg := newPage()

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.True(t, cfg.RecordsPreview.Hidden)
		assert.Regexp(t, `Record preview\s+Hidden`, render(page))

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.False(t, cfg.RecordsPreview.Hidden)
	})

	t.Run("enter moves the preview to the bottom and back, saving it", func(t *testing.T) {
		page, cfg := newPage()
		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Equal(t, config.PreviewBottom, cfg.RecordsPreview.Position)
		assert.Regexp(t, `Record preview position\s+Bottom`, render(page))

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Equal(t, config.PreviewRight, cfg.RecordsPreview.Position)
	})

	t.Run("shows the shortcuts footer by default", func(t *testing.T) {
		page, _ := newPage()

		assert.Regexp(t, `Shortcuts footer\s+Shown`, render(page))
	})

	t.Run("enter hides and shows the shortcuts footer, saving it", func(t *testing.T) {
		page, cfg := newPage()
		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.True(t, cfg.HideShortcuts)
		assert.Regexp(t, `Shortcuts footer\s+Hidden`, render(page))
		assert.False(t, cfg.RecordsPreview.Hidden, "the preview is not changed")

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.False(t, cfg.HideShortcuts)
	})

	t.Run("enables the mouse by default", func(t *testing.T) {
		page, _ := newPage()

		assert.Regexp(t, `Mouse\s+Enabled`, render(page))
	})

	t.Run("enter disables and enables the mouse, saving it", func(t *testing.T) {
		page, cfg := newPage()
		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		page.Update(tea.KeyPressMsg{Code: tea.KeyDown})

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.True(t, cfg.DisableMouse)
		assert.Regexp(t, `Mouse\s+Disabled`, render(page))
		assert.False(t, cfg.HideShortcuts, "the shortcuts footer is not changed")

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.False(t, cfg.DisableMouse)
	})

	t.Run("shows the logo by default", func(t *testing.T) {
		page, _ := newPage()

		assert.Regexp(t, `Logo\s+Shown`, render(page))
	})

	t.Run("enter hides and shows the logo, saving it", func(t *testing.T) {
		page, cfg := newPage()
		page.Update(tea.KeyPressMsg{Code: tea.KeyEnd})

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.True(t, cfg.HideLogo)
		assert.Regexp(t, `Logo\s+Hidden`, render(page))
		assert.False(t, cfg.DisableMouse, "the mouse setting is not changed")

		page.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.False(t, cfg.HideLogo)
	})

	t.Run("double click changes the selected setting", func(t *testing.T) {
		page, cfg := newPage()

		page.Update(ktable.RowActivatedMsg{})

		assert.True(t, cfg.RecordsPreview.Hidden)
	})
}

type navigatorMock struct {
	opened string
}

func (n *navigatorMock) ToThemesPage() tea.Cmd {
	n.opened = "themes"
	return nil
}

func (n *navigatorMock) ToDisplayPage() tea.Cmd {
	n.opened = "display"
	return nil
}

func (n *navigatorMock) ToKeysPage() tea.Cmd {
	n.opened = "keys"
	return nil
}

func TestMenu(t *testing.T) {
	newMenu := func() (*Menu, *navigatorMock) {
		nav := &navigatorMock{}
		menu := NewMenu(nav)
		menu.View(tests.NewKontext(), tests.Renderer) // lays out the table
		return menu, nav
	}

	t.Run("lists themes and display settings", func(t *testing.T) {
		menu, _ := newMenu()

		r := ansi.Strip(menu.View(tests.NewKontext(), tests.Renderer))

		assert.Contains(t, r, "Themes")
		assert.Contains(t, r, "Display")
	})

	t.Run("enter opens the selected settings", func(t *testing.T) {
		menu, nav := newMenu()

		menu.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Equal(t, "themes", nav.opened)

		menu.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		menu.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		assert.Equal(t, "display", nav.opened)
	})
}
