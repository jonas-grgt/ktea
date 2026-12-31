package kcon_page

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/table"
	"github.com/charmbracelet/x/ansi"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/styles"
)

// noTask is the task of a node that is the connector itself.
const noTask = kcadmin.WholeConnector

// node identifies a connector or one of its tasks in the tree.
type node struct {
	connector string
	task      int
}

// treeRow is a line of the tree: a connector, a task or a line of a stack trace.
type treeRow struct {
	cells table.Row
	// of is the connector or task the row belongs to
	of node
	// toggles is the node that is folded or unfolded on this row, for a row without anything below it, its parent
	toggles node
	// tasksColor and stateColor color the tasks and status cells, nil leaves them as they are
	tasksColor, stateColor color.Color
}

// connectorRows returns the row of a connector, followed by its trace and tasks when it is unfolded.
func (m *Model) connectorRows(name string, status kcadmin.ConnectorStatus) []treeRow {
	self := node{name, noTask}
	state, stateColor := m.stateCell(self, status.Connector.State)
	marker := "  "
	if len(status.Tasks) > 0 || status.Connector.Trace != "" {
		marker = m.foldMarker(self)
	}
	summary, tasksColor := taskSummary(status.Tasks)
	rows := []treeRow{{
		cells:      table.Row{marker + name, summary, state},
		of:         self,
		toggles:    self,
		tasksColor: tasksColor,
		stateColor: stateColor,
	}}
	if !m.unfolded[self] {
		return rows
	}

	guide := "│  "
	if len(status.Tasks) == 0 {
		guide = "   "
	}
	rows = append(rows, m.traceRows(self, guide, status.Connector.Trace)...)

	for i, task := range status.Tasks {
		branch, guide := "├─ ", "│  "
		if i == len(status.Tasks)-1 {
			branch, guide = "└─ ", "   "
		}
		of := node{name, task.ID}
		label := fmt.Sprintf("task %d · %s", task.ID, task.WorkerID)
		toggles := self
		if task.Trace != "" {
			toggles = of
			label = m.foldMarker(toggles) + label
		}
		state, stateColor := m.stateCell(of, task.State)
		rows = append(rows, treeRow{
			cells:      table.Row{branch + label, "", state},
			of:         of,
			toggles:    toggles,
			stateColor: stateColor,
		})
		if task.Trace != "" && m.unfolded[toggles] {
			rows = append(rows, m.traceRows(toggles, guide+"   ", task.Trace)...)
		}
	}
	return rows
}

// traceRows returns the lines of the stack trace of owner, wrapped to the width of the name column.
func (m *Model) traceRows(owner node, guide string, trace string) []treeRow {
	trace = strings.TrimSpace(strings.NewReplacer("\r", "", "\t", "  ").Replace(trace))
	if trace == "" {
		return nil
	}
	var rows []treeRow
	for _, line := range strings.Split(ansi.Wrap(trace, m.nameWidth-ansi.StringWidth(guide), ""), "\n") {
		rows = append(rows, treeRow{
			cells:   table.Row{guide + line, "", ""},
			of:      owner,
			toggles: owner,
		})
	}
	return rows
}

// stateCell is the state of n and its color, or the change that is in progress.
func (m *Model) stateCell(n node, state string) (string, color.Color) {
	if m.changing != nil && *m.changing == n && m.stsSpinner != nil {
		return m.stsSpinner.View() + " " + m.connectorChangeState + " " + m.stsSpinner.View(), styles.Current.Highlight
	}
	return state, colorOf(state)
}

func (m *Model) foldMarker(n node) string {
	if m.unfolded[n] {
		return "▾ "
	}
	return "▸ "
}

// toggleSelected folds or unfolds the selected row. Folding from a row below selects the row that stays.
func (m *Model) toggleSelected() {
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(m.shown) {
		return
	}
	n := m.shown[cursor].toggles
	m.unfolded[n] = !m.unfolded[n]
	m.rows = m.createRows()
	m.showRows()
	for i, r := range m.rows {
		// the row of a node comes before the rows below it
		if r.toggles == n {
			m.table.SetCursor(i)
			return
		}
	}
}

// showRows puts the rows in the table. Selections are looked up in the rows shown, not in newer ones.
func (m *Model) showRows() {
	cells := make([]table.Row, len(m.rows))
	cursor := min(m.table.Cursor(), len(m.rows)-1)
	for i, r := range m.rows {
		cells[i] = r.cells
		// the colors would break the background of the selected row
		if i != cursor {
			cells[i] = table.Row{r.cells[0], colored(r.cells[1], r.tasksColor), coloredState(r.cells[2], r.stateColor)}
		}
	}
	m.table.SetRows(cells)
	m.shown = m.rows
}

// taskSummary is the number of running tasks out of all tasks, and how many failed. It is red when a task failed,
// green when all of them run and yellow otherwise.
func taskSummary(tasks []kcadmin.TaskState) (string, color.Color) {
	if len(tasks) == 0 {
		return "0", nil
	}
	running, failed := 0, 0
	for _, t := range tasks {
		switch t.State {
		case "RUNNING":
			running++
		case "FAILED":
			failed++
		}
	}
	summary := strconv.Itoa(running) + "/" + strconv.Itoa(len(tasks))
	switch {
	case failed > 0:
		return summary + fmt.Sprintf(", %d failed", failed), styles.Current.Error
	case running == len(tasks):
		return summary, styles.Current.Success
	default:
		return summary, styles.Current.Highlight
	}
}

// colorOf is the color of a connector or task state: green when running, red when failed and yellow for
// the states in between, such as PAUSED, STOPPED and UNASSIGNED.
func colorOf(state string) color.Color {
	switch state {
	case "RUNNING":
		return styles.Current.Success
	case "FAILED":
		return styles.Current.Error
	default:
		return styles.Current.Highlight
	}
}

func colored(s string, c color.Color) string {
	if s == "" || c == nil {
		return s
	}
	return styles.FG(c).Render(s)
}

// coloredState is a state in bold, to stand out from the other columns.
func coloredState(s string, c color.Color) string {
	if s == "" || c == nil {
		return s
	}
	return styles.FG(c).Bold(true).Render(s)
}
