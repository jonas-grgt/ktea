package kcon_offsets_page

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/ui/components/banner"
	"github.com/jonas-grgt/ktea/ui/editor"
)

type phase int

const (
	// viewing the offsets
	viewing phase = iota
	// opening reads the offsets again, to edit what they are now
	opening
	// editing in the editor of the user, the connector still runs
	editing
	// reviewing the difference, before anything is done to the connector
	reviewing
	// stopping the connector, Connect only changes the offsets of a stopped one
	stopping
	// changing the offsets
	changing
	// starting the connector again, also when the offsets were not changed
	starting
	// finished, the outcome is shown until it is dismissed
	finished
)

const (
	// stateTimeout is how long the connector gets to stop, and to start again
	stateTimeout = 30 * time.Second
	// steadyPolls is how many listings in a row all tasks have to run, some fail right after they started
	steadyPolls = 4
)

var pollInterval = 500 * time.Millisecond

// result is the result of a step.
type result interface{ step() async.ReqID }

// background is a tabs.KConBackgroundMsg, id is the step it is the result of.
type background struct{ id async.ReqID }

func (background) KConBackground()     {}
func (b background) step() async.ReqID { return b.id }

type readMsg struct {
	background
	offsets string
	state   string
	err     error
}

type editedMsg struct {
	background
	text string
	err  error
	took time.Duration
}

// tickMsg draws the page again, for the seconds that are left.
type tickMsg struct{ background }

type stopRequestedMsg struct {
	background
	before string
	err    error
}

type polledMsg struct {
	background
	connectors *kcadmin.Connectors
	err        error
}

type changedMsg struct {
	background
	message string
	err     error
}

type startRequestedMsg struct {
	background
	err error
}

// changing tells whether the connector is being stopped, changed or started.
func (m *Model) changing() bool {
	return m.phase == stopping || m.phase == changing || m.phase == starting
}

func (m *Model) read(p phase) tea.Cmd {
	m.setPhase(p)
	m.notice = nil
	id, kca, name := m.step.Start(), m.kca, m.connector
	return func() tea.Msg {
		offsets, err := kca.ReadOffsets(name)
		if err != nil {
			return readMsg{background{id}, "", "", err}
		}
		connectors, err := kcadmin.ListConnectors(kca)
		if err != nil {
			return readMsg{background{id}, "", "", err}
		}
		return readMsg{background{id}, offsets, (*connectors)[name].Status.Connector.State, nil}
	}
}

func (m *Model) onRead(msg readMsg) tea.Cmd {
	if msg.err != nil {
		m.setPhase(viewing)
		m.notice = &outcome{level: banner.Failure, title: "Unable to read the offsets: " + msg.err.Error()}
		return nil
	}
	m.offsets, m.before = msg.offsets, msg.state
	if m.phase == opening {
		return m.openEditor(m.offsets)
	}
	return nil
}

// startEditing reads the offsets again and opens them, or continues with the text that was not applied.
func (m *Model) startEditing() tea.Cmd {
	if m.pending != "" {
		return m.openEditor(m.pending)
	}
	return m.read(opening)
}

func (m *Model) openEditor(text string) tea.Cmd {
	m.setPhase(editing)
	id, opened := m.step.Start(), time.Now()
	return m.editor(text, func(edited string, err error) tea.Msg {
		return editedMsg{background{id}, edited, err, time.Since(opened)}
	})
}

func (m *Model) onEdited(msg editedMsg) tea.Cmd {
	m.stillStopped = false
	if msg.err != nil {
		m.finish(outcome{banner.Failure, "Not changed, the editor failed", msg.err.Error()})
		return nil
	}
	m.pending = msg.text
	edited, changes, count, err := kcadmin.ParseOffsets(m.offsets, msg.text)
	switch {
	case err != nil:
		m.finish(outcome{banner.Failure, "Not changed, the offsets are invalid", err.Error()})
	case count == 0:
		m.pending = ""
		m.finish(outcome{banner.Warning, "No changes, nothing was done" + editor.WaitHint(msg.took), ""})
	default:
		m.edited, m.changes, m.count = edited, changes, count
		m.setPhase(reviewing)
	}
	return nil
}

// apply stops the connector, changes the offsets and brings the connector back in the state it had.
func (m *Model) apply() tea.Cmd {
	m.change, m.stopFailed, m.stillStopped = outcome{}, false, false
	m.status, m.connectors = kcadmin.ConnectorStatus{}, nil
	id := m.enter(stopping)
	kca, name, deadline := m.kca, m.connector, m.deadline
	return tea.Batch(tick(id), func() tea.Msg {
		connectors, err := kcadmin.ListConnectors(kca)
		if err != nil {
			return stopRequestedMsg{background{id}, "", err}
		}
		// it can have changed since the offsets were read
		before := (*connectors)[name].Status.Connector.State
		if before == "" {
			return stopRequestedMsg{background{id}, "", fmt.Errorf("connector %s does not exist anymore", name)}
		}
		if before != string(kcadmin.Stopped) {
			err = whileRebalancing(deadline, func() error { return kca.SetState(name, kcadmin.Stopped) })
		}
		return stopRequestedMsg{background{id}, before, err}
	})
}

// enter starts a step in which the connector changes, and returns its id.
func (m *Model) enter(p phase) async.ReqID {
	m.setPhase(p)
	m.since = time.Now()
	m.deadline = m.since.Add(stateTimeout)
	m.upPolls = 0
	return m.step.Start()
}

func (m *Model) onStopRequested(msg stopRequestedMsg) tea.Cmd {
	if msg.before == "" {
		m.finish(outcome{banner.Failure, "Not changed, the connector could not be read", msg.err.Error()})
		return nil
	}
	m.before = msg.before
	if msg.err != nil {
		m.stopFailed = true
		m.change = outcome{banner.Failure, "Not changed, " + m.connector + " could not be stopped", msg.err.Error()}
		return m.start()
	}
	return m.poll()
}

// poll lists the connectors, the step it is for goes on until onPolled ends it.
func (m *Model) poll() tea.Cmd {
	id, kca := m.step.Current(), m.kca
	return tea.Tick(pollInterval, func(time.Time) tea.Msg {
		connectors, err := kcadmin.ListConnectors(kca)
		return polledMsg{background{id}, connectors, err}
	})
}

func tick(id async.ReqID) tea.Cmd {
	return tea.Tick(pollInterval, func(time.Time) tea.Msg { return tickMsg{background{id}} })
}

func (m *Model) onTick() tea.Cmd {
	if m.phase != changing && time.Now().After(m.deadline) {
		if m.phase == stopping {
			m.stopFailed = true
			m.change = outcome{banner.Failure,
				fmt.Sprintf("Not changed, %s did not stop within %s", m.connector, stateTimeout), ""}
			return m.start()
		}
		return m.finishStart(nil)
	}
	return tick(m.step.Current())
}

func (m *Model) onPolled(msg polledMsg) tea.Cmd {
	if msg.err != nil {
		// tried again until the deadline
		return m.poll()
	}
	m.connectors = msg.connectors
	m.status = (*msg.connectors)[m.connector].Status
	if m.phase == stopping {
		// the tasks are gone a moment later than the connector is stopped
		if m.status.Connector.State == string(kcadmin.Stopped) && len(m.status.Tasks) == 0 {
			return m.changeOffsets()
		}
		return m.poll()
	}
	if m.startEnded() {
		return m.finishStart(nil)
	}
	return m.poll()
}

func (m *Model) changeOffsets() tea.Cmd {
	id := m.enter(changing)
	kca, name, changes, deadline := m.kca, m.connector, m.changes, m.deadline
	return tea.Batch(tick(id), func() tea.Msg {
		var message string
		err := whileRebalancing(deadline, func() (err error) {
			message, err = kca.ChangeOffsets(name, changes)
			return err
		})
		return changedMsg{background{id}, message, err}
	})
}

func (m *Model) onChanged(msg changedMsg) tea.Cmd {
	var refused *kcadmin.ResponseError
	switch {
	case msg.err == nil:
		m.pending = ""
		m.change = outcome{banner.Success, "Offsets changed", msg.message}
	case errors.As(msg.err, &refused):
		m.change = outcome{banner.Failure, "Not changed, Connect refused the offsets", msg.err.Error()}
	default:
		m.pending = ""
		m.change = outcome{banner.Warning, "Unclear whether the offsets were changed", msg.err.Error()}
	}
	return m.start()
}

// target is the state the connector is brought back in.
func (m *Model) target() kcadmin.State {
	switch m.before {
	case string(kcadmin.Stopped):
		return kcadmin.Stopped
	case string(kcadmin.Paused):
		return kcadmin.Paused
	default:
		return kcadmin.Running
	}
}

func (m *Model) start() tea.Cmd {
	target := m.target()
	if target == kcadmin.Stopped {
		return m.finishStart(nil)
	}
	m.stillStopped = false
	id := m.enter(starting)
	m.status = kcadmin.ConnectorStatus{}
	kca, name, deadline := m.kca, m.connector, m.deadline
	return tea.Batch(tick(id), func() tea.Msg {
		err := whileRebalancing(deadline, func() error { return kca.SetState(name, target) })
		return startRequestedMsg{background{id}, err}
	})
}

func (m *Model) onStartRequested(msg startRequestedMsg) tea.Cmd {
	if msg.err != nil {
		return m.finishStart(msg.err)
	}
	return m.poll()
}

// startEnded tells whether the connector is back, or failed.
func (m *Model) startEnded() bool {
	state := m.status.Connector.State
	if _, failed := failures(m.status); failed != "" {
		return true
	}
	if m.target() == kcadmin.Paused {
		return state == string(kcadmin.Paused)
	}
	if state == string(kcadmin.Running) && len(m.status.Tasks) > 0 && runningTasks(m.status) == len(m.status.Tasks) {
		m.upPolls++
	} else {
		m.upPolls = 0
	}
	return m.upPolls >= steadyPolls
}

// finishStart tells how the change and starting the connector again ended.
func (m *Model) finishStart(err error) tea.Cmd {
	end := outcome{level: banner.Success}
	state := m.status.Connector.State
	trace, failed := failures(m.status)
	switch target := m.target(); {
	case target == kcadmin.Stopped:
		end.title = m.connector + " stays stopped"
	case err != nil:
		m.stillStopped = true
		end = outcome{banner.Failure, m.connector + " is still stopped", err.Error()}
		if m.stopFailed {
			// it was asked to stop, it is not known whether it did
			end.title = m.connector + " may be stopped"
		}
	case failed != "":
		end = outcome{banner.Failure, "but " + failed, trace}
	case state == string(kcadmin.Stopped) || state == "":
		m.stillStopped = true
		end = outcome{banner.Failure, fmt.Sprintf("%s did not start within %s", m.connector, stateTimeout), ""}
	case target == kcadmin.Paused:
		end.title = m.connector + " is paused again"
	default:
		end.title = fmt.Sprintf("%d/%d tasks running", runningTasks(m.status), len(m.status.Tasks))
		if m.upPolls < steadyPolls {
			end.level = banner.Warning
			end.title += fmt.Sprintf(" after %s", stateTimeout)
		}
	}

	details := m.change.details
	if end.details != "" {
		if details != "" {
			details += "\n\n"
		}
		details += end.details
	}
	m.finish(outcome{max(m.change.level, end.level), m.change.title + ", " + end.title, details})
	if m.connectors == nil {
		return nil
	}
	// the connectors page shows them as well
	connectors := *m.connectors
	return func() tea.Msg { return kcadmin.ConnectorsListedMsg{Connectors: connectors} }
}

func (m *Model) finish(o outcome) {
	m.outcome = o
	m.step.Start()
	m.setPhase(finished)
}

// discard returns to the offsets and drops the edit and the step the page waits for.
func (m *Model) discard() {
	m.step.Start()
	m.pending = ""
	m.stillStopped = false
	m.setPhase(viewing)
}

func (m *Model) setPhase(p phase) {
	m.phase = p
	m.vp.GotoTop()
}

// whileRebalancing tries again until the deadline while Connect answers with a conflict, which it does as long as it
// divides the connectors over its workers.
func whileRebalancing(deadline time.Time, request func() error) error {
	for {
		err := request()
		var refused *kcadmin.ResponseError
		if !errors.As(err, &refused) || refused.Status != http.StatusConflict || time.Now().After(deadline) {
			return err
		}
		time.Sleep(pollInterval)
	}
}

func runningTasks(status kcadmin.ConnectorStatus) int {
	running := 0
	for _, t := range status.Tasks {
		if t.State == string(kcadmin.Running) {
			running++
		}
	}
	return running
}

// failures returns the first stack trace and what failed, empty when nothing did.
func failures(status kcadmin.ConnectorStatus) (trace, failed string) {
	if status.Connector.State == "FAILED" {
		return status.Connector.Trace, "the connector failed"
	}
	n := 0
	for _, t := range status.Tasks {
		if t.State != "FAILED" {
			continue
		}
		if n++; n == 1 {
			trace = fmt.Sprintf("Task %d:\n%s", t.ID, t.Trace)
		}
	}
	if n == 0 {
		return "", ""
	}
	return trace, count(n, "task") + " failed"
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
