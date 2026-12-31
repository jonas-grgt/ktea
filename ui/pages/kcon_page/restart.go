package kcon_page

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"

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

// waitForRestart lists the connectors until n is up and stays up, until it failed again, or until the deadline.
// Connect accepts a restart before it carries it out, so n can still be listed as failed at first.
func waitForRestart(
	ctx context.Context,
	lister kcadmin.ConnectorLister,
	n node,
	deadline time.Time,
	id async.ReqID,
) tea.Msg {
	var (
		latest  *kcadmin.Connectors
		lastErr error
		up      int
	)
	for {
		if ctx.Err() != nil {
			return nil
		}
		connectors, err := listOnce(lister)
		if err != nil {
			log.Error("Error listing connectors while restarting", "connector", n.connector, "error", err)
			lastErr = err
		} else {
			latest = connectors
			if isUp((*connectors)[n.connector].Status, n.task) {
				up++
			} else if up > 0 {
				return ConnectorStateChanged{Connectors: latest, ReqID: id}
			}
			if up >= restartSteadyPolls {
				return ConnectorStateChanged{Connectors: latest, ReqID: id}
			}
		}
		if time.Now().After(deadline) {
			if latest == nil {
				return kcadmin.ConnectorListingErrMsg{Err: lastErr, ReqID: id}
			}
			return ConnectorStateChanged{Connectors: latest, ReqID: id}
		}
		select {
		case <-ctx.Done():
		case <-time.After(connectorStatePollInterval):
		}
	}
}

func listOnce(lister kcadmin.ConnectorLister) (*kcadmin.Connectors, error) {
	msg := lister.ListActiveConnectors()
	if started, ok := msg.(kcadmin.ConnectorListingStartedMsg); ok {
		msg = started.AwaitCompletion()
	}
	switch msg := msg.(type) {
	case kcadmin.ConnectorsListedMsg:
		return &msg.Connectors, nil
	case kcadmin.ConnectorListingErrMsg:
		return nil, msg.Err
	default:
		return nil, fmt.Errorf("unexpected listing result %T", msg)
	}
}

// isUp tells whether the task, or the connector with all its tasks, neither failed nor still has to start.
func isUp(status kcadmin.ConnectorStatus, task int) bool {
	down := func(state string) bool {
		return state == "FAILED" || state == "UNASSIGNED" || state == "RESTARTING"
	}
	if task == noTask && down(status.Connector.State) {
		return false
	}
	for _, t := range status.Tasks {
		if (task == noTask || task == t.ID) && down(t.State) {
			return false
		}
	}
	return true
}
