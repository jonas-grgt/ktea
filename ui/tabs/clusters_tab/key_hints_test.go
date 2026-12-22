package clusters_tab

import (
	"github.com/charmbracelet/x/ansi"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortcutsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{
		"clusters.back":        {"ctrl+b"},
		"upsert_cluster.reset": {"ctrl+y"},
	}))
	withConfluentCLI(t, true)
	ktx := tests.NewKontext(tests.WithConfig(&config.Config{Clusters: []config.Cluster{{
		Name:             "prd",
		Active:           true,
		BootstrapServers: []string{"localhost:9092"},
	}}}))
	stsBar := statusbar.New()
	tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, stsBar)

	tab.toAddClusterPage()
	assert.Contains(t, stsBar.Shortcuts(), statusbar.Shortcut{Name: "Go Back", Keybinding: "C-b"})

	tab.ToCreateClusterPage()
	assert.Contains(t, stsBar.Shortcuts(), statusbar.Shortcut{Name: "Go Back", Keybinding: "C-b"})
	assert.Contains(t, stsBar.Shortcuts(), statusbar.Shortcut{Name: "Reset Form", Keybinding: "C-y"})
}

func TestEditAndCreateKeysFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{"clusters.create": {"ctrl+a"}}))
	withConfluentCLI(t, true)
	ktx := tests.NewKontext(tests.WithConfig(&config.Config{Clusters: []config.Cluster{{
		Name:             "prd",
		Active:           true,
		BootstrapServers: []string{"localhost:9092"},
	}}}))
	tab, _ := New(ktx, kadmin.MockConnChecker, sradmin.MockConnChecker, statusbar.New())
	tab.View(ktx, tests.Renderer)

	tab.Update(tests.Ctrl('a'))

	assert.Contains(t, ansi.Strip(tab.View(ktx, tests.Renderer)), "How do you want to add the cluster?")
}
