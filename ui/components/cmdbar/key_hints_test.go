package cmdbar

import (
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHintsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	keymap.Reset()

	assert.Equal(t, "F3", SortHint())
	assert.Equal(t, "enter", ConfirmHint())
	assert.Equal(t, "h/←/l/→", SortMoveHint())

	require.NoError(t, keymap.Apply(map[string][]string{
		"cmdbar.sort":          {"f8"},
		"cmdbar.confirm":       {"ctrl+y"},
		"cmdbar.sort_previous": {"["},
		"cmdbar.sort_next":     {},
		"cmdbar.cancel":        {"ctrl+q"},
	}))

	assert.Equal(t, "F8", SortHint())
	assert.Equal(t, "C-y", ConfirmHint())
	assert.Equal(t, "[", SortMoveHint(), "an unbound action is left out")
	assert.Equal(t, []statusbar.Shortcut{
		{"Move", "["},
		{"Select sorting", "C-y"},
		{"Toggle direction", "C-y"},
		{"Cancel", "C-q/F8"},
	}, newTestBar(nil).Shortcuts())
}
