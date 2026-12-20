package kcon_page

import (
	"ktea/kcadmin"
	"ktea/keymap"
	"ktea/ui/components/statusbar"
	"ktea/ui/tabs"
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
