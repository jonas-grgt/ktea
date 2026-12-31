package kcon_page

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
)

const (
	// restartTimeout is how long to follow a restart. What did not start by then is shown as it is.
	restartTimeout = 10 * time.Second
	// restartSteadyPolls is how many listings in a row have to show the restarted node up,
	// a task often fails again right after it started.
	restartSteadyPolls = 4
)

// restartSelected restarts the selected task, or what failed of the selected connector.
func (m *Model) restartSelected() tea.Cmd {
	n, ok := m.selectedNode()
	if !ok {
		return nil
	}
	if m.changing != nil {
		return func() tea.Msg { return ConnectorStateAlreadyChanging{} }
	}
	m.connectorChangeState = "RESTARTING"
	kca := m.kca
	return func() tea.Msg {
		if n.task == noTask {
			return kca.RestartFailed(n.connector)
		}
		return kca.RestartTask(n.connector, n.task)
	}
}

// awaitRestart returns a command following the restart of n, a Cmd runs on its own goroutine.
func (m *Model) awaitRestart(n node) tea.Cmd {
	ctx := m.ctx
	id := m.stateReq.Start()
	lister := m.kca
	deadline := time.Now().Add(restartTimeout)
	return func() tea.Msg {
		return waitForRestart(ctx, lister, n, deadline, id)
	}
}

// waitForRestart follows the restart of n and returns the connectors as they are then, tagged with id.
func waitForRestart(
	ctx context.Context,
	lister kcadmin.ConnectorLister,
	n node,
	deadline time.Time,
	id async.ReqID,
) tea.Msg {
	connectors, err := kcadmin.Follow(
		ctx, lister, n.connector, n.task, restartSteadyPolls, connectorStatePollInterval, deadline)
	switch {
	case ctx.Err() != nil:
		return nil
	case err != nil:
		return kcadmin.ConnectorListingErrMsg{Err: err, ReqID: id}
	default:
		return ConnectorStateChanged{Connectors: connectors, ReqID: id}
	}
}
