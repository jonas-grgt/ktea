package statusbar_test

import (
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSwitchTabsHintFollowsTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{"tabs.previous": {}, "tabs.next": {"f12"}}))

	assert.Equal(t, statusbar.Shortcut{Name: "Switch Tabs", Keybinding: "F12"}, statusbar.New().Shortcuts()[0])
}
