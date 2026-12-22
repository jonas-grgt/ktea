package table

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/tests"
)

// screenTop is the number of lines drawn above the table, as the logo and tabs are in ktea.
const screenTop = 3

func newMouseTable(t *testing.T) table.Model {
	t.Helper()
	m := newTestTable(t)
	rows := make([]table.Row, 30)
	for i := range rows {
		rows[i] = table.Row{fmt.Sprintf("row %d", i)}
	}
	m.SetRows(rows)
	m.SetWidth(RowWidth(m.Columns()))
	return m
}

// render draws m below screenTop lines and returns the screen line of each row in view.
func render(t *testing.T, m *table.Model) map[string]int {
	t.Helper()
	lines := map[string]int{}
	for y, l := range tests.Screen(t, strings.Repeat("top\n", screenTop)+View(m)) {
		lines[strings.TrimSpace(l)] = y
	}
	return lines
}

func click(m *table.Model, y int) tea.Cmd {
	return Update(m, tea.MouseClickMsg{X: 2, Y: y, Button: tea.MouseLeft})
}

func TestClickSelectsTheRow(t *testing.T) {
	m := newMouseTable(t)
	lines := render(t, &m)

	assert.Nil(t, click(&m, lines["row 3"]))

	assert.Equal(t, 3, m.Cursor())
}

func TestClickSelectsTheRowWhenScrolled(t *testing.T) {
	m := newMouseTable(t)
	m.MoveDown(20)
	lines := render(t, &m)
	require.Contains(t, lines, "row 18")

	click(&m, lines["row 18"])

	assert.Equal(t, 18, m.Cursor())
}

func TestClickOnTheHeaderOrOutsideTheTableDoesNothing(t *testing.T) {
	m := newMouseTable(t)
	m.MoveDown(2)
	lines := render(t, &m)

	click(&m, lines["row 0"]-1)
	click(&m, 0)

	assert.Equal(t, 2, m.Cursor())
}

func TestDoubleClickActivatesTheRow(t *testing.T) {
	m := newMouseTable(t)
	lines := render(t, &m)

	assert.Nil(t, click(&m, lines["row 2"]), "the first click selects")
	lines = render(t, &m)
	cmd := click(&m, lines["row 2"])

	require.NotNil(t, cmd)
	assert.Equal(t, RowActivatedMsg{}, cmd())
	assert.Nil(t, click(&m, lines["row 2"]), "a third click starts over")
}

func TestSlowSecondClickDoesNotActivate(t *testing.T) {
	m := newMouseTable(t)
	lines := render(t, &m)
	click(&m, lines["row 2"])
	lastClick.at = lastClick.at.Add(-doubleClickTime - time.Millisecond)

	assert.Nil(t, click(&m, lines["row 2"]))
}

func TestWheelMovesTheCursor(t *testing.T) {
	m := newMouseTable(t)
	lines := render(t, &m)

	Update(&m, tea.MouseWheelMsg{X: 2, Y: lines["row 1"], Button: tea.MouseWheelDown})
	assert.Equal(t, wheelRows, m.Cursor())

	Update(&m, tea.MouseWheelMsg{X: 2, Y: lines["row 1"], Button: tea.MouseWheelUp})
	assert.Equal(t, 0, m.Cursor())
}

func TestWheelOutsideTheTableDoesNothing(t *testing.T) {
	m := newMouseTable(t)
	render(t, &m)

	Update(&m, tea.MouseWheelMsg{X: 2, Y: 0, Button: tea.MouseWheelDown})

	assert.Equal(t, 0, m.Cursor())
}

func TestUnfocusedTableIgnoresTheMouse(t *testing.T) {
	m := newMouseTable(t)
	m.Blur()
	lines := render(t, &m)

	click(&m, lines["row 3"])
	Update(&m, tea.MouseWheelMsg{X: 2, Y: lines["row 3"], Button: tea.MouseWheelDown})

	assert.Equal(t, 0, m.Cursor())
}

func TestViewKeepsTheRows(t *testing.T) {
	m := newMouseTable(t)
	View(&m)

	assert.Equal(t, "row 0", m.Rows()[0][0], "the mark of the selected row is only drawn, not kept")
}
