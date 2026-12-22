package kcon_clusters_page

import (
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_page"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestViewKeyFollowsTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{"kcon_clusters.view": {"o"}}))
	cluster := config.Cluster{
		Name:                 "dev",
		Active:               true,
		KafkaConnectClusters: []config.KafkaConnectConfig{{Name: "s3-sink", Url: "http://localhost:8083"}},
	}
	page, _ := New(&cluster, kcon_page.LoadKConPageMock)
	page.View(tests.NewKontext(tests.WithConfig(&config.Config{Clusters: []config.Cluster{cluster}})), tests.Renderer)

	assert.Equal(t, []statusbar.Shortcut{{Name: "View", Keybinding: "o"}}, page.Shortcuts())
	assert.Nil(t, page.Update(tests.Key(tea.KeyEnter)), "enter no longer opens the cluster")
	assert.IsType(t, kcon_page.LoadKConPageMockCalled{}, page.Update(tests.Key('o'))())
}
