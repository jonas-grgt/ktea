package kcon_page

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
)

func TestRestartKey(t *testing.T) {
	page := newTreePage()
	assert.Contains(t, page.Shortcuts(), statusbar.Shortcut{Name: "Restart", Keybinding: "C-r"})

	assert.Equal(t, kcadmin.ConnectorRestartCalledMsg{Name: "a-sink"}, page.Update(tests.Ctrl('r'))(),
		"on a connector")

	press(page, tea.KeyEnter)
	press(page, tea.KeyDown)
	assert.Equal(t, kcadmin.TaskRestartCalledMsg{Name: "a-sink", Task: 0}, page.Update(tests.Ctrl('r'))(),
		"on a running task")

	press(page, tea.KeyDown)
	press(page, tea.KeyEnter)
	press(page, tea.KeyDown)
	assert.Equal(t, kcadmin.TaskRestartCalledMsg{Name: "a-sink", Task: 1}, page.Update(tests.Ctrl('r'))(),
		"on the trace of a task")
}

func TestRestartWithoutConnectorsDoesNothing(t *testing.T) {
	assert.Nil(t, newKeysPage().Update(tests.Ctrl('r')))
}

func TestRestartingTaskIsShownUntilItIsUp(t *testing.T) {
	page := newTreePage()
	press(page, tea.KeyEnter)
	page.Update(tests.Ctrl('r'))

	page.Update(kcadmin.RestartStartedMsg{Name: "a-sink", Task: 1})
	render := renderTree(page)
	assert.Contains(t, lineOf(t, render, "task 1"), "RESTARTING")
	assert.NotContains(t, lineOf(t, render, "a-sink"), "RESTARTING", "only the task restarts")
	assert.Equal(t, ConnectorStateAlreadyChanging{}, page.Update(tests.Ctrl('r'))())

	listed := treeListing().Connectors
	listed["a-sink"].Status.Tasks[1] = kcadmin.TaskState{ID: 1, State: "RUNNING", WorkerID: "w2:8083"}
	page.Update(ConnectorStateChanged{Connectors: &listed})
	render = renderTree(page)
	assert.Contains(t, lineOf(t, render, "task 1"), "RUNNING")
	assert.Contains(t, lineOf(t, render, "a-sink"), "2/2")
}

func TestRefusedChangeIsShownAndCanBeRetried(t *testing.T) {
	refused := errors.New("rebalance in progress (409)")
	for name, msg := range map[string]tea.Msg{
		"restart": kcadmin.RestartErrMsg{Err: refused},
		"pause":   kcadmin.PausingErrMsg{Err: refused},
		"resume":  kcadmin.ResumingErrMsg{Err: refused},
		"stop":    kcadmin.StoppingErrMsg{Err: refused},
	} {
		t.Run(name, func(t *testing.T) {
			page := newTreePage()
			page.Update(tests.Ctrl('r'))
			page.Update(kcadmin.RestartStartedMsg{Name: "a-sink", Task: kcadmin.WholeConnector})

			page.Update(msg)

			render := renderTree(page)
			assert.Contains(t, render, "rebalance in progress (409)")
			assert.NotContains(t, render, "RESTARTING")
			assert.Equal(t, kcadmin.ConnectorPauseCalledMsg{Name: "a-sink"}, page.Update(tests.Key('P'))())
		})
	}
}

func TestWaitForRestart(t *testing.T) {
	connectorStatePollInterval = time.Millisecond
	wait := func(timeout time.Duration, task int, states ...string) (string, int32) {
		var calls atomic.Int32
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(func() tea.Msg {
			state := states[min(int(calls.Add(1))-1, len(states)-1)]
			return kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{"c": {Status: kcadmin.ConnectorStatus{
				Connector: kcadmin.ConnectorState{State: "RUNNING"},
				Tasks:     []kcadmin.TaskState{{ID: 0, State: "FAILED"}, {ID: 1, State: state}},
			}}}}
		}))
		msg := waitForRestart(context.Background(), kca, node{"c", task}, time.Now().Add(timeout), async.NextReqID())
		require.IsType(t, ConnectorStateChanged{}, msg)
		return (*msg.(ConnectorStateChanged).Connectors)["c"].Status.Tasks[1].State, calls.Load()
	}

	t.Run("until the task stays up", func(t *testing.T) {
		state, calls := wait(time.Minute, 1, "FAILED", "UNASSIGNED", "RUNNING")
		assert.Equal(t, "RUNNING", state)
		assert.EqualValues(t, 2+restartSteadyPolls, calls)
	})

	t.Run("until the task fails again", func(t *testing.T) {
		state, calls := wait(time.Minute, 1, "FAILED", "RUNNING", "FAILED")
		assert.Equal(t, "FAILED", state)
		assert.EqualValues(t, 3, calls)
	})

	t.Run("a running task goes down first", func(t *testing.T) {
		state, calls := wait(time.Minute, 1, "RUNNING", "RESTARTING", "RUNNING")
		assert.Equal(t, "RUNNING", state)
		assert.EqualValues(t, 2+restartSteadyPolls, calls)
	})

	t.Run("shows what is there at the deadline", func(t *testing.T) {
		state, _ := wait(20*time.Millisecond, noTask, "RUNNING")
		assert.Equal(t, "RUNNING", state, "the other task of the connector stays failed")
	})

	t.Run("stops when the page is left", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		assert.Nil(t, waitForRestart(ctx, kcadmin.NewMock(), node{"c", 1}, time.Now().Add(time.Minute), async.NextReqID()))
	})
}

func TestAcceptedPauseAfterARefusedOneIsIgnored(t *testing.T) {
	page := newTreePage()
	page.Update(kcadmin.PausingStartedMsg{Name: "a-sink"})
	page.Update(kcadmin.PausingErrMsg{Err: errors.New("refused")})

	assert.Nil(t, page.Update(kcadmin.PauseRequestedMsg{Name: "a-sink"}))
}
