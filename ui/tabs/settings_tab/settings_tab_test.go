package settings_tab

import (
	"testing"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestSettingsTab(t *testing.T) {
	cfg := config.New(config.NewInMemoryConfigIO(&config.Config{}))
	ktx := tests.NewKontext(tests.WithConfig(cfg))
	tab := New(ktx, t.TempDir(), true, statusbar.New())
	render := func() string {
		return ansi.Strip(tab.View(ktx, tests.Renderer))
	}

	assert.Contains(t, render(), "Themes")
	assert.Contains(t, render(), "Display")

	tab.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, render(), "default", "the themes are listed")

	tab.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Contains(t, render(), "Description", "back in the menu")

	tab.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tab.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, render(), "Record preview position")

	tab.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Contains(t, render(), "Description", "back in the menu")

	tab.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tab.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	tab.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Contains(t, render(), "Key Bindings")

	tab.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	tab.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Contains(t, render(), "Default", "esc closes the filter, the key bindings stay")

	tab.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	assert.Contains(t, render(), "Description", "back in the menu")
}
