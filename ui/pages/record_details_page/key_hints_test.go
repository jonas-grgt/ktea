package record_details_page

import (
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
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
