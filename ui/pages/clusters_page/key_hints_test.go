package clusters_page

import (
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortcutsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{
		"clusters.edit":   {"ctrl+y"},
		"clusters.create": {"ctrl+a"},
		"cmdbar.delete":   {"f9"},
	}))
	ktx := tests.NewKontext(tests.WithConfig(&config.Config{
		ConfigIO: &config.InMemoryConfigIO{},
		Clusters: []config.Cluster{{Name: "prd", Active: true}},
	}))
	page, _ := New(ktx, kadmin.MockConnChecker)

	shortcuts := page.Shortcuts()
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Edit", Keybinding: "C-y"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Create", Keybinding: "C-a"})
	assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Delete", Keybinding: "F9"})
}
