package record_details_page

import (
	"errors"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProduceFromTheRecordDetails(t *testing.T) {
	t.Cleanup(keymap.Reset)
	keymap.Reset()
	topic := &kadmin.ListedTopic{Name: "orders", PartitionCount: 3}
	record := &kadmin.ConsumerRecord{Key: "k", Payload: serdes.DesData{Value: "{}"}}

	t.Run("C-p opens the publish page of the topic", func(t *testing.T) {
		m := newKeysPage(record, []kadmin.ConsumerRecord{*record})
		m.topic = topic

		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Produce", Keybinding: "C-p"})
		assert.Equal(t, tabs.ToPublishPageCalledMsg{Topic: topic}, m.Update(tests.Ctrl('p'))())
	})

	t.Run("C-p also works for a record that could not be read", func(t *testing.T) {
		failed := &kadmin.ConsumerRecord{Key: "k", Err: errors.New("deserialization failed")}
		m := newKeysPage(failed, []kadmin.ConsumerRecord{*failed})
		m.topic = topic

		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Produce", Keybinding: "C-p"})
		assert.Equal(t, tabs.ToPublishPageCalledMsg{Topic: topic}, m.Update(tests.Ctrl('p'))())
	})

	t.Run("nothing to produce to without a topic", func(t *testing.T) {
		m := New(record, nil, []kadmin.ConsumerRecord{*record}, 0, clipper.NewMock(), keysKontext(),
			tabs.NewMockTopicsTabNavigator())
		m.View(keysKontext(), tests.Renderer)

		for _, s := range m.Shortcuts() {
			assert.NotEqual(t, "Produce", s.Name)
		}
		assert.Empty(t, tests.ExecuteBatchCmd(m.Update(tests.Ctrl('p'))), "C-p does nothing")
		assert.Equal(t, 0, m.recordIndex, "and does not go to the previous record")
	})
}

func TestNextAndPreviousRecordInTheErrorState(t *testing.T) {
	t.Cleanup(keymap.Reset)
	keymap.Reset()
	failed := kadmin.ConsumerRecord{Key: "failed", Offset: 0, Err: errors.New("deserialization failed")}
	ok := kadmin.ConsumerRecord{Key: "ok", Offset: 1, Payload: serdes.DesData{Value: "{}"}}
	m := newKeysPage(&failed, []kadmin.ConsumerRecord{failed, ok})

	assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Next Record", Keybinding: "n"})
	for _, msg := range tests.ExecuteBatchCmd(m.Update(tests.Key('n'))) {
		m.Update(msg)
	}
	assert.Equal(t, "ok", m.record.Key)
	assert.Nil(t, m.err)
	m.View(keysKontext(), tests.Renderer)

	for _, msg := range tests.ExecuteBatchCmd(m.Update(tests.Key('p'))) {
		m.Update(msg)
	}
	assert.Equal(t, "failed", m.record.Key)
}

// The default keys of the previous version, as printed by `ktea key-map`, bound ctrl+p to the previous record.
func TestKeyMapOfThePreviousVersionClashesWithProduce(t *testing.T) {
	t.Cleanup(keymap.Reset)
	path := filepath.Join(t.TempDir(), "key-map.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
# details
details.back: [esc]
details.copy: [c]
details.next_record: [ctrl+n]
details.prev_record: [ctrl+p]
details.toggle_focus: [h, left, right]
details.toggle_schema: [tab]
`), 0o600))

	err := keymap.LoadFile(path)

	require.Error(t, err)
	assert.Contains(t, err.Error(), `key "ctrl+p" is bound to both details.prev_record and details.produce`)
	assert.Equal(t, []string{"p"}, keymap.Keys(detailsPrevRecord), "the default keys are used")
	assert.Equal(t, []string{"ctrl+p"}, keymap.Keys(detailsProduce))

	require.NoError(t, os.WriteFile(path, []byte("details.next_record: [ctrl+n]\n"), 0o600))
	require.NoError(t, keymap.LoadFile(path), "without the prev_record line the file loads")
}
