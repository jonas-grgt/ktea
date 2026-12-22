package kcon_page

import (
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newKeysPage() *Model {
	page, _ := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(), "connector-name")
	return page
}

func TestShortcutsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{
		"cmdbar.search": {"s"},
		"cmdbar.delete": {"f9"},
		"cmdbar.sort":   {"f8"},
	}))

	shortcuts := newKeysPage().Shortcuts()
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Search", Keybinding: "s"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Delete", Keybinding: "F9"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Sort", Keybinding: "F8"})
}

func TestPauseAndResumeFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	newListedPage := func() *Model {
		page := newKeysPage()
		page.Update(kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{
			"my-connector": {Status: kcadmin.ConnectorStatus{
				Name:      "my-connector",
				Connector: kcadmin.ConnectorState{State: "RUNNING"},
			}},
		}})
		page.View(tests.Kontext, tests.Renderer)
		return page
	}

	t.Run("P and R by default", func(t *testing.T) {
		keymap.Reset()
		page := newListedPage()

		assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Pause", Keybinding: "P"})
		assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Resume", Keybinding: "R"})
		assert.Equal(t, kcadmin.ConnectorPauseCalledMsg{Name: "my-connector"}, page.Update(tests.Key('P'))())
	})

	t.Run("the configured keys", func(t *testing.T) {
		require.NoError(t, keymap.Apply(map[string][]string{"kcon.pause": {"ctrl+y"}, "kcon.resume": {"ctrl+o"}}))

		page := newListedPage()
		assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Pause", Keybinding: "C-y"})
		assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Resume", Keybinding: "C-o"})
		assert.Nil(t, page.Update(tests.Key('P')), "P no longer pauses")
		assert.Equal(t, kcadmin.ConnectorPauseCalledMsg{Name: "my-connector"}, page.Update(tests.Ctrl('y'))())

		page = newListedPage()
		assert.Equal(t, kcadmin.ConnectorResumeCalledMsg{Name: "my-connector"}, page.Update(tests.Ctrl('o'))())
	})
}
