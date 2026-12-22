package topics_page

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortcutsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	keymap.Reset()
	page, _ := New(kadmin.NewMockKadmin(), tabs.NewMockTopicsTabNavigator())

	assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Live Consume", Keybinding: "L"})

	// changed in the settings while the page is open
	require.NoError(t, keymap.Apply(map[string][]string{
		"topics.consume_live": {"ctrl+y"},
		"cmdbar.search":       {"s"},
		"cmdbar.delete":       {"f9"},
		"cmdbar.sort":         {"f8"},
	}))

	shortcuts := page.Shortcuts()
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Live Consume", Keybinding: "C-y"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Search", Keybinding: "s"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Delete", Keybinding: "F9"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Sort", Keybinding: "F8"})
}
