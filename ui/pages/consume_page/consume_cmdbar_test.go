package consume_page

import (
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReboundSortKeyTogglesTheSortBar(t *testing.T) {
	t.Cleanup(keymap.Reset)
	require.NoError(t, keymap.Apply(map[string][]string{"records.sort": {"f8"}}))
	page, _ := New(testConfig(), kadmin.NewMockKadmin(), nil, kadmin.ReadDetails{}, &kadmin.ListedTopic{}, false,
		tabs.NewMockTopicsTabNavigator())
	m := page.(*Model)

	m.Update(tea.KeyPressMsg{Code: tea.KeyF8})
	assert.True(t, m.cmdBar.IsSorting(), "the configured key opens the sort bar")

	m.Update(tea.KeyPressMsg{Code: tea.KeyF8})
	assert.False(t, m.cmdBar.IsSorting(), "and closes it again")
}
