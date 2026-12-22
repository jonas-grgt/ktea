package consume_page

import (
	"fmt"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/serdes"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShortcutsFollowTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{
		"records.open":            {"o"},
		"records.end_consumption": {"f9"},
		"records.search":          {"s"},
		"records.search_extended": {"ctrl+s"},
		"records.sort":            {"f8"},
		"cmdbar.sort_previous":    {"["},
		"cmdbar.sort_next":        {"]"},
		"cmdbar.confirm":          {"ctrl+y"},
	}))

	newPage := func() *Model {
		m, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.ReadDetails{}, &kadmin.ListedTopic{}, false,
			tabs.NewMockTopicsTabNavigator())
		return m.(*Model)
	}

	t.Run("while consuming", func(t *testing.T) {
		m := newPage()
		m.Update(&kadmin.ReadingStartedMsg{})

		assert.Equal(t, []statusbar.Shortcut{
			{"View Record", "o"},
			{"Stop consuming", "F9"},
			{"New Search", "s"},
			{"Produce", "C-p"},
			{"Go Back", "esc"},
		}, m.Shortcuts())
	})

	t.Run("without records", func(t *testing.T) {
		m := newPage()
		m.Update(kadmin.EmptyTopicMsg{})

		assert.Equal(t, []statusbar.Shortcut{
			{"Search", "s"},
			{"Advanced Search", "C-s"},
			{"Produce", "C-p"},
			{"Go Back", "esc"},
		}, m.Shortcuts())
	})

	t.Run("with records and while sorting", func(t *testing.T) {
		m := newPage()
		var records []kadmin.ConsumerRecord
		for i := 0; i < 3; i++ {
			records = append(records, kadmin.ConsumerRecord{
				Key:       fmt.Sprintf("key-%d", i),
				Payload:   serdes.DesData{},
				Partition: int64(i),
				Offset:    int64(i),
				Timestamp: time.Now(),
			})
		}
		m.Update(kadmin.ConsumerRecordReceived{Records: records})

		shortcuts := m.Shortcuts()
		assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "View Record", Keybinding: "o"})
		assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Search", Keybinding: "s"})
		assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Advanced Search", Keybinding: "C-s"})
		assert.Contains(t, shortcuts, statusbar.Shortcut{Name: "Sort", Keybinding: "F8"})

		m.Update(tea.KeyPressMsg{Code: tea.KeyF8})

		assert.Equal(t, []statusbar.Shortcut{
			{"Cancel Sorting", "F8"},
			{"Select Sorting Column", "[/]"},
			{"Apply Sorting Column", "C-y"},
		}, m.Shortcuts())
	})
}

func TestBackKeyFollowsTheKeyBindings(t *testing.T) {
	t.Cleanup(keymap.Reset)
	newPage := func() *Model {
		m, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.ReadDetails{}, &kadmin.ListedTopic{}, false,
			tabs.NewMockTopicsTabNavigator())
		page := m.(*Model)
		page.Update(kadmin.EmptyTopicMsg{})
		return page
	}

	t.Run("esc by default", func(t *testing.T) {
		keymap.Reset()
		m := newPage()

		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Go Back", Keybinding: "esc"})
		assert.Equal(t, tabs.ToTopicsPageCalledMsg{}, m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})())
	})

	t.Run("the configured key", func(t *testing.T) {
		require.NoError(t, keymap.Apply(map[string][]string{"records.back": {"q"}}))
		m := newPage()

		assert.Contains(t, m.Shortcuts(), statusbar.Shortcut{Name: "Go Back", Keybinding: "q"})
		assert.Nil(t, m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}), "esc no longer goes back")
		assert.Equal(t, tabs.ToTopicsPageCalledMsg{}, m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})())
	})
}
