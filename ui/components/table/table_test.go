package table

import (
	"testing"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/keymap"
)

func newTestTable(t *testing.T) table.Model {
	t.Helper()
	t.Cleanup(keymap.Reset)
	rows := make([]table.Row, 30)
	for i := range rows {
		rows[i] = table.Row{"row"}
	}
	return NewTable(
		table.WithColumns([]table.Column{{Title: "c", Width: 10}}),
		table.WithRows(rows),
		table.WithHeight(5),
		table.WithFocused(true),
	)
}

func send(t *testing.T, m table.Model, msg tea.KeyPressMsg) table.Model {
	t.Helper()
	m, _ = m.Update(msg)
	return m
}

func TestDefaultNavigationKeys(t *testing.T) {
	m := newTestTable(t)

	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyDown})
	assert.Equal(t, 1, m.Cursor())

	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	assert.Greater(t, m.Cursor(), 1, "page down moves by a page")
}

func TestViLikeKeys(t *testing.T) {
	m := newTestTable(t)

	m = send(t, m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	assert.Equal(t, 1, m.Cursor(), "j moves down")
	m = send(t, m, tea.KeyPressMsg{Code: 'k', Text: "k"})
	assert.Equal(t, 0, m.Cursor(), "k moves up")
	m = send(t, m, tea.KeyPressMsg{Code: 'G', Text: "G"})
	assert.Equal(t, 29, m.Cursor(), "G goes to the end")
	m = send(t, m, tea.KeyPressMsg{Code: 'g', Text: "g"})
	assert.Equal(t, 0, m.Cursor(), "g goes to the start")
	m = send(t, m, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	assert.Greater(t, m.Cursor(), 0, "ctrl+d moves half a page down")
}

func TestConfiguredKeyMovesTheTable(t *testing.T) {
	// the table reads the keys when it is created, like the tables of a started ktea
	require.NoError(t, keymap.Apply(map[string][]string{"table.page_down": {"ctrl+v"}}))
	m := newTestTable(t)

	m = send(t, m, tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})
	assert.Greater(t, m.Cursor(), 0)

	before := m.Cursor()
	m = send(t, m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	assert.Equal(t, before, m.Cursor(), "the replaced key no longer pages")
}

func TestChangedKeysApplyToExistingTablesWhenRendered(t *testing.T) {
	m := newTestTable(t)
	require.NoError(t, keymap.Apply(map[string][]string{"table.down": {"ctrl+n"}}))

	View(&m)
	m = send(t, m, tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl})

	assert.Equal(t, 1, m.Cursor(), "the table follows the new key without being created again")
}
