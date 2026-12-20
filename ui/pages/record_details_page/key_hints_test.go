package record_details_page

import (
	"ktea/config"
	"ktea/kadmin"
	"ktea/keymap"
	"ktea/kontext"
	"ktea/serdes"
	"ktea/tests"
	"ktea/ui/clipper"
	"ktea/ui/components/statusbar"
	"ktea/ui/tabs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func keysKontext() *kontext.ProgramKtx {
	return tests.NewKontext(tests.WithConfig(&config.Config{
		Clusters: []config.Cluster{{Name: "prd", Active: true}},
	}))
}

// newKeysPage opens the details of a record on a cluster without schema registry.
func newKeysPage(record *kadmin.ConsumerRecord, records []kadmin.ConsumerRecord) *Model {
	ktx := keysKontext()
	m := New(record, &kadmin.ListedTopic{Name: "topic"}, records, 0, clipper.NewMock(), ktx, tabs.NewMockTopicsTabNavigator())
	m.View(ktx, tests.Renderer)
	return m
}

func TestToggleFocusHintFollowsTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{"details.toggle_focus": {"ctrl+t"}}))
	record := &kadmin.ConsumerRecord{Payload: serdes.DesData{Value: "{}"}}
	m := newKeysPage(record, []kadmin.ConsumerRecord{*record})

	assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Toggle Headers/Content", Keybinding: "C-t"})
}
