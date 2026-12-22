package table

import (
	"fmt"
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui/mouse"
)

const (
	// wheelRows is how many rows a turn of the mouse wheel moves the cursor.
	wheelRows = 3
	// doubleClickTime is the longest time between the two clicks of a double click.
	doubleClickTime = 400 * time.Millisecond
)

// RowActivatedMsg is sent when the selected row is double-clicked. Pages open the row as their enter key does.
type RowActivatedMsg struct{}

// lastClick is the last row clicked, to detect a double click.
var lastClick struct {
	table string
	row   int
	at    time.Time
}

// NewDefaultTable creates a focused table with the theme's styles.
func NewDefaultTable() table.Model {
	return NewTable(table.WithFocused(true), table.WithStyles(styles.Table.Styles))
}

// NewTable creates a table with the key bindings of the keymap package. Every table of ktea is created
// through here, so the keys of the table actions apply everywhere.
func NewTable(opts ...table.Option) table.Model {
	return table.New(append([]table.Option{table.WithKeyMap(tableKeyMap())}, opts...)...)
}

// tableKeyMap builds the bindings of the table from the active keys. Actions without keys are unbound.
func tableKeyMap() table.KeyMap {
	bind := func(a keymap.Action, help string) key.Binding {
		return key.NewBinding(key.WithKeys(keymap.Keys(a)...), key.WithHelp(keymap.Hint(a), help))
	}
	return table.KeyMap{
		LineUp:       bind(keymap.TableUp, "up"),
		LineDown:     bind(keymap.TableDown, "down"),
		PageUp:       bind(keymap.TablePageUp, "page up"),
		PageDown:     bind(keymap.TablePageDown, "page down"),
		HalfPageUp:   bind(keymap.TableHalfUp, "½ page up"),
		HalfPageDown: bind(keymap.TableHalfDown, "½ page down"),
		GotoTop:      bind(keymap.TableTop, "go to start"),
		GotoBottom:   bind(keymap.TableBottom, "go to end"),
	}
}

// View renders t with the current theme's table styles and keys.
// Tables copy their styles and keys when created, so re-apply them to follow theme and key changes.
// The table and its selected row are marked, so Update knows which row a click lands on.
func View(t *table.Model) string {
	t.SetStyles(styles.Table.Styles)
	t.KeyMap = tableKeyMap()
	rows := t.Rows()
	if marked, ok := markCursorRow(t, rows); ok {
		t.SetRows(marked)
		defer t.SetRows(rows)
	}
	return mouse.Mark(zoneID(t), t.View())
}

// markCursorRow returns rows with the first visible, non-empty cell of the selected row marked.
// The selected row is always visible, so the row of a click follows from its distance to that row.
func markCursorRow(t *table.Model, rows []table.Row) ([]table.Row, bool) {
	c := t.Cursor()
	if c < 0 || c >= len(rows) {
		return nil, false
	}
	cols := t.Columns()
	for i, v := range rows[c] {
		if v == "" || i >= len(cols) || cols[i].Width <= 0 {
			continue
		}
		row := slices.Clone(rows[c])
		row[i] = mouse.Mark(cursorZoneID(t), v)
		marked := slices.Clone(rows)
		marked[c] = row
		return marked, true
	}
	return nil, false
}

// Update handles msg for t: the mouse wheel moves the cursor, a click selects the row under it and a double click
// sends RowActivatedMsg. Other messages go to the table itself. Like the keys, the mouse only works on a focused table.
func Update(t *table.Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		if !t.Focused() || !mouse.In(zoneID(t), msg) {
			return nil
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			t.MoveUp(wheelRows)
		case tea.MouseWheelDown:
			t.MoveDown(wheelRows)
		}
		return nil
	case tea.MouseClickMsg:
		if !t.Focused() || msg.Button != tea.MouseLeft {
			return nil
		}
		row, ok := rowAt(t, msg)
		if !ok {
			return nil
		}
		id := zoneID(t)
		double := row == t.Cursor() && lastClick.table == id && lastClick.row == row &&
			time.Since(lastClick.at) <= doubleClickTime
		if double {
			lastClick.table = ""
			return func() tea.Msg { return RowActivatedMsg{} }
		}
		lastClick.table, lastClick.row, lastClick.at = id, row, time.Now()
		// moved as the keys move it, so the rows in view scroll the same way
		if d := row - t.Cursor(); d > 0 {
			t.MoveDown(d)
		} else if d < 0 {
			t.MoveUp(-d)
		}
		return nil
	}
	var cmd tea.Cmd
	*t, cmd = t.Update(msg)
	return cmd
}

// rowAt is the index of the row under the mouse on the last rendered screen.
func rowAt(t *table.Model, msg tea.MouseMsg) (int, bool) {
	tbl, cur := mouse.Get(zoneID(t)), mouse.Get(cursorZoneID(t))
	if !tbl.InBounds(msg) || cur.IsZero() {
		return 0, false
	}
	y := msg.Mouse().Y
	header := lipgloss.Height(t.View()) - t.Height()
	if y < tbl.StartY+header {
		return 0, false
	}
	row := t.Cursor() + y - cur.StartY
	if row < 0 || row >= len(t.Rows()) {
		return 0, false
	}
	return row, true
}

// zoneID identifies the marks of t. Pages keep their table at the same address, so it is stable between renders.
func zoneID(t *table.Model) string {
	return fmt.Sprintf("table-%p", t)
}

func cursorZoneID(t *table.Model) string {
	return zoneID(t) + "-cursor"
}

// RowWidth is the rendered width of a row with the given columns.
// bubbles v2 tables clip rows to their width, which defaults to 0.
func RowWidth(cols []table.Column) int {
	cellPadding := styles.Table.Styles.Cell.GetHorizontalFrameSize()
	w := 0
	for _, c := range cols {
		w += c.Width + cellPadding
	}
	return w
}
