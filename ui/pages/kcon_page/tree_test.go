package kcon_page

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/tests"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const taskTrace = "org.apache.kafka.connect.errors.ConnectException: Tolerance exceeded\n" +
	"\tat org.apache.kafka.connect.runtime.WorkerSinkTask.run(WorkerSinkTask.java:1)\n" +
	"Caused by: java.io.IOException: disk full\n"

// newTreePage lists a-sink with a failed task, b-source with one running task and c-idle without tasks.
func newTreePage() *Model {
	page := newKeysPage()
	page.Update(treeListing())
	renderTree(page)
	return page
}

func treeListing() kcadmin.ConnectorsListedMsg {
	running := kcadmin.ConnectorState{State: "RUNNING", WorkerID: "w1:8083"}
	return kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{
		"a-sink": {Status: kcadmin.ConnectorStatus{Name: "a-sink", Connector: running, Tasks: []kcadmin.TaskState{
			{ID: 0, State: "RUNNING", WorkerID: "w1:8083"},
			{ID: 1, State: "FAILED", WorkerID: "w2:8083", Trace: taskTrace},
		}}},
		"b-source": {Status: kcadmin.ConnectorStatus{Name: "b-source", Connector: running, Tasks: []kcadmin.TaskState{
			{ID: 0, State: "RUNNING", WorkerID: "w3:8083"},
		}}},
		"c-idle": {Status: kcadmin.ConnectorStatus{Name: "c-idle", Connector: running}},
	}}
}

func renderTree(page *Model) string {
	return ansi.Strip(page.View(tests.NewKontext(), tests.Renderer))
}

func press(page *Model, code rune) string {
	page.Update(tests.Key(code))
	return renderTree(page)
}

// lineOf returns the rendered line containing s.
func lineOf(t *testing.T, render, s string) string {
	t.Helper()
	for _, l := range strings.Split(render, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	require.Fail(t, "not rendered", "%q in\n%s", s, render)
	return ""
}

func TestConnectorsAreFoldedWithATaskSummary(t *testing.T) {
	render := renderTree(newTreePage())

	assert.Contains(t, lineOf(t, render, "▸ a-sink"), "1/2, 1 failed")
	assert.Contains(t, lineOf(t, render, "▸ b-source"), "1/1")
	assert.NotContains(t, render, "task 0")
	assert.NotContains(t, render, "▸ c-idle", "there is nothing to unfold")
}

func TestEnterUnfoldsAndFoldsTheTasks(t *testing.T) {
	page := newTreePage()

	render := press(page, tea.KeyEnter)
	assert.Contains(t, render, "▾ a-sink")
	assert.Contains(t, lineOf(t, render, "├─ task 0 · w1:8083"), "RUNNING")
	assert.Contains(t, lineOf(t, render, "└─ ▸ task 1 · w2:8083"), "FAILED")
	assert.NotContains(t, render, "w3:8083", "the other connector stays folded")
	assert.Contains(t, render, "3/3", "tasks do not count as connectors")

	assert.NotContains(t, press(page, tea.KeyEnter), "task 0")
}

func TestDoubleClickUnfoldsTheTasks(t *testing.T) {
	page := newTreePage()

	page.Update(ktable.RowActivatedMsg{})

	assert.Contains(t, renderTree(page), "task 0")
}

func TestEnterOnAFailedTaskShowsItsTrace(t *testing.T) {
	page := newTreePage()
	press(page, tea.KeyEnter)
	press(page, tea.KeyDown)
	press(page, tea.KeyDown)

	render := press(page, tea.KeyEnter)

	assert.Contains(t, render, "Tolerance exceeded")
	assert.Contains(t, render, "Caused by: java.io.IOException: disk full")

	press(page, tea.KeyDown)
	press(page, tea.KeyDown)
	assert.NotContains(t, press(page, tea.KeyEnter), "disk full", "enter on the trace folds it")
	assert.Equal(t, 2, page.table.Cursor(), "the task is selected again")
}

func TestLongTraceLinesAreWrapped(t *testing.T) {
	page := newKeysPage()
	page.Update(kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{
		"broken": {Status: kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{
			State: "FAILED", Trace: strings.Repeat("word ", 60) + "end-of-trace",
		}}},
	}})
	renderTree(page)

	assert.Contains(t, press(page, tea.KeyEnter), "end-of-trace", "the trace of the connector itself is shown in full")
}

func TestEnterOnARunningTaskFoldsItsConnector(t *testing.T) {
	page := newTreePage()
	press(page, tea.KeyEnter)
	press(page, tea.KeyDown)

	assert.NotContains(t, press(page, tea.KeyEnter), "task 0")
	assert.Equal(t, 0, page.table.Cursor())
}

func TestActionsOnATaskApplyToItsConnector(t *testing.T) {
	page := newTreePage()
	press(page, tea.KeyEnter)
	press(page, tea.KeyDown)

	assert.Equal(t, kcadmin.ConnectorPauseCalledMsg{Name: "a-sink"}, page.Update(tests.Key('P'))())
	assert.Equal(t, tabs.ToConnectorConfigPageCalledMsg{Connector: "a-sink"}, page.Update(tests.Ctrl('o'))())
	assert.Equal(t, tabs.ToConnectorConfigPageCalledMsg{Connector: "a-sink", Edit: true}, page.Update(tests.Key('e'))())
	assert.Equal(t, tabs.ToConnectorOffsetsPageCalledMsg{Connector: "a-sink"}, page.Update(tests.Key('o'))())
	assert.Equal(t, tabs.ToCreateConnectorPageCalledMsg{}, page.Update(tests.Ctrl('n'))())
	assert.Equal(t, tabs.ToCreateConnectorPageCalledMsg{Cloned: "a-sink"}, page.Update(tests.Key('C'))())
	page.Update(tests.Key(tea.KeyF2))
	assert.Contains(t, renderTree(page), "a-sink will be deleted permanently")
}

func TestUnfoldedConnectorsStayUnfoldedAfterARefresh(t *testing.T) {
	page := newTreePage()
	press(page, tea.KeyEnter)

	page.Update(tests.Key(tea.KeyF5))
	msg := treeListing()
	msg.ReqID = page.req.Current()
	page.Update(msg)

	assert.Contains(t, renderTree(page), "task 0")
}

func TestWaitForConnectorStateWaitsForTheTasks(t *testing.T) {
	connectorStatePollInterval = time.Millisecond
	var calls atomic.Int32
	taskStates := []string{"RUNNING", "PAUSED"}
	kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(func() tea.Msg {
		i := min(int(calls.Add(1))-1, len(taskStates)-1)
		c := make(chan kcadmin.Connectors, 1)
		c <- kcadmin.Connectors{"my-connector": {Status: kcadmin.ConnectorStatus{
			Connector: kcadmin.ConnectorState{State: "PAUSED"},
			// a failed task stays failed, it must not hold up the wait
			Tasks: []kcadmin.TaskState{{ID: 0, State: taskStates[i]}, {ID: 1, State: "FAILED"}},
		}}}
		return kcadmin.ConnectorListingStartedMsg{Connectors: c, Err: make(chan error, 1)}
	}))

	msg := waitForConnectorState(context.Background(), kca, "my-connector", "PAUSED", time.Now().Add(time.Minute), async.NextReqID())

	require.IsType(t, ConnectorStateChanged{}, msg)
	assert.EqualValues(t, 2, calls.Load())
}

func TestStatesAreColored(t *testing.T) {
	green, yellow, red := styles.Current.Success, styles.Current.Highlight, styles.Current.Error
	connector := func(state string, tasks ...string) kcadmin.ConnectorStatus {
		s := kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{State: state}}
		for i, task := range tasks {
			s.Tasks = append(s.Tasks, kcadmin.TaskState{ID: i, State: task})
		}
		return s
	}
	page := newKeysPage()
	page.Update(kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{
		"a-selected": {Status: connector("RUNNING", "RUNNING")},
		"b-healthy":  {Status: connector("RUNNING", "RUNNING")},
		"c-degraded": {Status: connector("RUNNING", "RUNNING", "FAILED")},
		"d-paused":   {Status: connector("PAUSED", "PAUSED")},
		"e-failed":   {Status: connector("FAILED")},
	}})
	page.unfolded[node{"c-degraded", noTask}] = true
	renderTree(page)

	rows := page.table.Rows()
	assert.Equal(t, []string{"1/1", "RUNNING"}, []string(rows[0][1:]), "the selected row keeps its own colors")
	assert.Equal(t, []string{colored("1/1", green), coloredState("RUNNING", green)}, []string(rows[1][1:]))
	assert.Equal(t, []string{colored("1/2, 1 failed", red), coloredState("RUNNING", green)}, []string(rows[2][1:]))
	assert.Equal(t, coloredState("RUNNING", green), rows[3][2])
	assert.Equal(t, coloredState("FAILED", red), rows[4][2])
	assert.Equal(t, []string{colored("0/1", yellow), coloredState("PAUSED", yellow)}, []string(rows[5][1:]))
	assert.Equal(t, []string{"0", coloredState("FAILED", red)}, []string(rows[6][1:]))

	assert.NotEqual(t, "RUNNING", coloredState("RUNNING", green), "the colors are rendered")
	assert.Contains(t, coloredState("RUNNING", green), "\x1b[1;", "states are bold")
	page.Update(tests.Key(tea.KeyDown))
	renderTree(page)
	assert.Equal(t, coloredState("RUNNING", green), page.table.Rows()[0][2], "a row is colored again once it is left")
	assert.Equal(t, "RUNNING", page.table.Rows()[1][2])
}
