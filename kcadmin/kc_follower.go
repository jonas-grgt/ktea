package kcadmin

import (
	"context"
	"fmt"
	"time"

	"charm.land/log/v2"
)

// Follow lists the connectors every interval until the task of connector name, or with WholeConnector the
// connector and all its tasks, is up for steady listings in a row. It ends earlier when it was up and failed, and
// at the deadline, and returns the last listing. Connect accepts a change before it carries it out, so at first
// the listing can still show what was there before.
func Follow(
	ctx context.Context,
	lister ConnectorLister,
	name string,
	task int,
	steady int,
	interval time.Duration,
	deadline time.Time,
) (*Connectors, error) {
	var (
		latest  *Connectors
		lastErr error
		up      int
		wasUp   bool
	)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		connectors, err := ListConnectors(lister)
		if err != nil {
			log.Error("Error listing connectors while following", "connector", name, "error", err)
			lastErr = err
		} else {
			latest = connectors
			isUp, failed := stateOf((*connectors)[name].Status, task)
			if isUp {
				up++
				wasUp = true
			} else {
				up = 0
			}
			if up >= steady || (failed && wasUp) {
				return latest, nil
			}
		}
		if time.Now().After(deadline) {
			if latest == nil {
				return nil, lastErr
			}
			return latest, nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(interval):
		}
	}
}

// ListConnectors lists the connectors and waits for the result, it is called from a tea.Cmd.
func ListConnectors(lister ConnectorLister) (*Connectors, error) {
	msg := lister.ListActiveConnectors()
	if started, ok := msg.(ConnectorListingStartedMsg); ok {
		msg = started.AwaitCompletion()
	}
	switch msg := msg.(type) {
	case ConnectorsListedMsg:
		return &msg.Connectors, nil
	case ConnectorListingErrMsg:
		return nil, msg.Err
	default:
		return nil, fmt.Errorf("unexpected listing result %T", msg)
	}
}

// stateOf tells whether the task, or the connector with all its tasks, neither failed nor still has to start,
// and whether any of them failed.
func stateOf(status ConnectorStatus, task int) (up, failed bool) {
	up = true
	see := func(state string) {
		switch state {
		case "FAILED":
			up, failed = false, true
		case "UNASSIGNED", "RESTARTING":
			up = false
		}
	}
	if task == WholeConnector {
		see(status.Connector.State)
		switch {
		case status.Connector.State == "":
			// Connect does not list it yet, as when it was just created
			up = false
		case status.Connector.State == "RUNNING" && len(status.Tasks) == 0:
			// its tasks still have to be created
			up = false
		}
	}
	for _, t := range status.Tasks {
		if task == WholeConnector || task == t.ID {
			see(t.State)
		}
	}
	return up, failed
}
