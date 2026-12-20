package cgroups_page

import (
	"ktea/keymap"
	"ktea/ui/components/statusbar"
	"ktea/ui/tabs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortcutsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{
		"cmdbar.search": {"s"},
		"cmdbar.delete": {"f9"},
		"cmdbar.sort":   {"f8"},
	}))
	page, _ := New(&MockCGroupLister{}, &MockCGroupDeleter{}, tabs.NewMockCGroupsTabNavigator())

	shortcuts := page.Shortcuts()
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Search", Keybinding: "s"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Delete", Keybinding: "F9"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Sort", Keybinding: "F8"})
}
