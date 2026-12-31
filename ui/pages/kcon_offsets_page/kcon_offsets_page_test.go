package kcon_offsets_page

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

const at7 = `{
  "offsets": [
    {
      "partition": {
        "kafka_partition": 0,
        "kafka_topic": "orders"
      },
      "offset": {
        "kafka_offset": 7
      }
    }
  ]
}`

var at3 = strings.Replace(at7, "7", "3", 1)

// fakeConnect is a connector that follows what it is asked, unless told otherwise.
type fakeConnect struct {
	state    string
	tasks    []string
	calls    []string
	setErr   map[kcadmin.State]error
	stuck    bool
	starting []string
	change   func() (string, error)
}

func (f *fakeConnect) ReadOffsets(string) (string, error) { return at7, nil }

func (f *fakeConnect) ChangeOffsets(_, changes string) (string, error) {
	f.calls = append(f.calls, "change "+changes)
	if f.change != nil {
		return f.change()
	}
	return "altered", nil
}

func (f *fakeConnect) SetState(_ string, state kcadmin.State) error {
	f.calls = append(f.calls, string(state))
	if err := f.setErr[state]; err != nil {
		return err
	}
	if state == kcadmin.Stopped && f.stuck {
		return nil
	}
	f.state, f.tasks = string(state), nil
	if state == kcadmin.Running {
		f.tasks = f.starting
	}
	return nil
}

func (f *fakeConnect) ListActiveConnectors() tea.Msg {
	status := kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{State: f.state}}
	for i, t := range f.tasks {
		status.Tasks = append(status.Tasks, kcadmin.TaskState{ID: i, State: t, Trace: "java.io.IOException: disk full"})
	}
	return kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{"my-sink": {Status: status}}}
}

func running() *fakeConnect {
	return &fakeConnect{state: "RUNNING", tasks: []string{"RUNNING", "RUNNING"}, starting: []string{"RUNNING", "RUNNING"}}
}

func newPage(f *fakeConnect, save string) *Model {
	pollInterval = time.Millisecond
	edit := func(_ string, done func(string, error) tea.Msg) tea.Cmd {
		return func() tea.Msg { return done(save, nil) }
	}
	m, read := New(tabs.NewMockKConTabNavigator(), f, clipper.NewMock(), edit, "my-connect", "my-sink")
	run(m, read, nil)
	return m
}

// run carries out cmd and all that follows from it, until stop. It returns the messages for other pages.
func run(m *Model, cmd tea.Cmd, stop func() bool) []tea.Msg {
	var others []tea.Msg
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 && (stop == nil || !stop()) {
		next := queue[0]
		queue = queue[1:]
		if next == nil {
			continue
		}
		switch msg := next().(type) {
		case nil:
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case kcadmin.ConnectorsListedMsg:
			others = append(others, msg)
		default:
			queue = append(queue, m.Update(msg))
		}
	}
	return others
}

func review(f *fakeConnect) *Model {
	m := newPage(f, at3)
	run(m, m.Update(tests.Key('e')), nil)
	return m
}

func screen(m *Model) string { return ansi.Strip(m.View(tests.NewKontext(), tests.Renderer)) }

func TestShowsAndCopiesTheOffsets(t *testing.T) {
	m := newPage(running(), "")
	assert.Contains(t, screen(m), `"kafka_offset": 7`)

	m.Update(tests.Key('c'))
	assert.Contains(t, screen(m), "Offsets copied")
	assert.Equal(t, tabs.ToConnectorsPageCalledMsg{}, m.Update(tests.Key(tea.KeyEsc))())
}

func TestNothingHappensToTheConnectorBeforeApplying(t *testing.T) {
	f := running()
	m := review(f)

	assert.Contains(t, screen(m), "enter stops my-sink, changes 1 partition and starts it again")
	assert.Contains(t, screen(m), "Going back repeats records")
	assert.Contains(t, screen(m), "-         \"kafka_offset\": 7")

	m.Update(tests.Key(tea.KeyEsc))
	assert.Empty(t, f.calls)
	assert.Equal(t, viewing, m.phase)
}

func TestApplyStopsChangesAndStartsAgain(t *testing.T) {
	f := running()
	m := review(f)

	others := run(m, m.Update(tests.Key(tea.KeyEnter)), nil)

	assert.Equal(t, []string{"STOPPED",
		`change {"offsets":[{"partition":{"kafka_partition":0,"kafka_topic":"orders"},"offset":{"kafka_offset":3}}]}`,
		"RUNNING"}, f.calls)
	assert.Contains(t, screen(m), "✔ Offsets changed, 2/2 tasks running")
	assert.Contains(t, screen(m), "altered", "what Connect says is shown")
	assert.Len(t, others, 1, "the connectors page is updated")
}

func TestTheStateFromBeforeIsBroughtBack(t *testing.T) {
	f := &fakeConnect{state: "PAUSED", tasks: []string{"PAUSED"}}
	m := review(f)
	assert.Contains(t, screen(m), "and pauses it again")
	run(m, m.Update(tests.Key(tea.KeyEnter)), nil)
	assert.Equal(t, "PAUSED", f.state)
	assert.Contains(t, screen(m), "✔ Offsets changed, my-sink is paused again")

	f = &fakeConnect{state: "STOPPED"}
	m = review(f)
	assert.Contains(t, screen(m), "my-sink stays stopped")
	run(m, m.Update(tests.Key(tea.KeyEnter)), nil)
	require.Len(t, f.calls, 1, "it is not stopped or started")
	assert.Contains(t, screen(m), "✔ Offsets changed, my-sink stays stopped")
}

func TestCountsDownWhileStoppingAndStartsAgainWhenItDoesNot(t *testing.T) {
	f := running()
	f.stuck = true
	m := review(f)
	polls := 0
	run(m, m.Update(tests.Key(tea.KeyEnter)), func() bool { polls++; return polls > 20 })

	require.Equal(t, stopping, m.phase)
	m.deadline = time.Now().Add(23 * time.Second)
	assert.Contains(t, screen(m), "… Stopping my-sink, 2 tasks still stopping (23s left, then nothing is changed)")
	assert.Contains(t, screen(m), "· Change the offsets of 1 partition")
	assert.Contains(t, screen(m), "· Start my-sink again")
	m.deadline = time.Now().Add(12 * time.Second)
	assert.Contains(t, screen(m), "(12s left")
	assert.Nil(t, m.Update(tests.Key(tea.KeyEsc)), "it cannot be left half way")
	assert.Equal(t, stopping, m.phase)

	m.deadline = time.Now().Add(-time.Second)
	again := m.Update(tickMsg{background{m.step.Current()}})
	assert.Contains(t, screen(m), "✘ my-sink was not stopped")
	assert.Contains(t, screen(m), "… Starting my-sink again")
	run(m, again, nil)

	assert.Equal(t, []string{"STOPPED", "RUNNING"}, f.calls, "nothing is changed")
	assert.Contains(t, screen(m), "✘ Not changed, my-sink did not stop within 30s, 2/2 tasks running")
}

func TestRefusedOffsetsStartTheConnectorAgainAndCanBeEdited(t *testing.T) {
	f := running()
	f.change = func() (string, error) { return "", &kcadmin.ResponseError{Status: 400, Message: "not an integer"} }
	m := review(f)

	run(m, m.Update(tests.Key(tea.KeyEnter)), nil)

	assert.Equal(t, "RUNNING", f.state)
	assert.Contains(t, screen(m), "✘ Not changed, Connect refused the offsets, 2/2 tasks running")
	assert.Contains(t, screen(m), "not an integer")
	assert.Equal(t, at3, m.pending)
}

func TestConflictsAreTriedAgain(t *testing.T) {
	f := running()
	tries := 0
	f.change = func() (string, error) {
		if tries++; tries < 3 {
			return "", &kcadmin.ResponseError{Status: 409, Message: "rebalance"}
		}
		return "altered", nil
	}
	m := review(f)

	run(m, m.Update(tests.Key(tea.KeyEnter)), nil)

	assert.Equal(t, 3, tries)
	assert.Contains(t, screen(m), "✔ Offsets changed")
}

func TestAConnectorThatDoesNotStartCanBeStartedAgain(t *testing.T) {
	f := running()
	f.setErr = map[kcadmin.State]error{kcadmin.Running: errors.New("unreachable")}
	m := review(f)

	run(m, m.Update(tests.Key(tea.KeyEnter)), nil)
	assert.Contains(t, screen(m), "✘ Offsets changed, my-sink is still stopped. R tries to start it again")
	assert.Contains(t, screen(m), "unreachable")

	f.setErr = nil
	run(m, m.Update(tests.Key('R')), nil)
	assert.Contains(t, screen(m), "✔ Offsets changed, 2/2 tasks running")
	assert.NotContains(t, screen(m), "tries to start")
	assert.Equal(t, 1, len(slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return !strings.HasPrefix(c, "change") })),
		"the offsets are not changed twice")
}

func TestFailedTasksShowTheirTrace(t *testing.T) {
	f := running()
	f.starting = []string{"RUNNING", "FAILED"}
	m := review(f)

	run(m, m.Update(tests.Key(tea.KeyEnter)), nil)

	assert.Contains(t, screen(m), "✘ Offsets changed, but 1 task failed")
	assert.Contains(t, screen(m), "disk full")
}

func TestInvalidAndUnchangedOffsets(t *testing.T) {
	f := running()
	m := newPage(f, `{"offsets": []}`)
	run(m, m.Update(tests.Key('e')), nil)
	assert.Contains(t, screen(m), "✘ Not changed, the offsets are invalid")
	assert.Contains(t, screen(m), "set its offset to null")

	m = newPage(f, at7)
	run(m, m.Update(tests.Key('e')), nil)
	assert.Contains(t, screen(m), "! No changes")
	assert.Empty(t, f.calls)
}
