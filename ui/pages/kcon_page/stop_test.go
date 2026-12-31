package kcon_page

import (
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

func TestStop(t *testing.T) {
	page := newTreePage()

	assert.Equal(t, kcadmin.ConnectorStopCalledMsg{Name: "a-sink"}, page.Update(tests.Key('S'))())
	page.Update(kcadmin.StoppingStartedMsg{Name: "a-sink"})

	assert.Contains(t, lineOf(t, renderTree(page), "a-sink"), "STOPPING")
	assert.Equal(t, ConnectorStateAlreadyChanging{}, page.Update(tests.Key('S'))())
}

func TestResumingAStoppedConnectorWaitsForItsTasks(t *testing.T) {
	connectorStatePollInterval = time.Millisecond
	var calls atomic.Int32
	kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(func() tea.Msg {
		status := kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{State: "RUNNING"}}
		if calls.Add(1) > 3 {
			status.Tasks = []kcadmin.TaskState{{ID: 0, State: "RUNNING"}}
		}
		// waiting for the state takes a listing that was started
		c := make(chan kcadmin.Connectors, 1)
		c <- kcadmin.Connectors{"c": {Status: status}}
		return kcadmin.ConnectorListingStartedMsg{Connectors: c, Err: make(chan error, 1)}
	}))
	page, _ := New(tabs.NewMockKConTabNavigator(), kca, "connect")
	page.Update(kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{
		"c": {Status: kcadmin.ConnectorStatus{Connector: kcadmin.ConnectorState{State: "STOPPED"}}},
	}})
	renderTree(page)
	page.Update(kcadmin.ResumingStartedMsg{Name: "c"})

	msg := page.Update(kcadmin.ResumeRequestedMsg{})()

	require.IsType(t, ConnectorStateChanged{}, msg)
	assert.Len(t, (*msg.(ConnectorStateChanged).Connectors)["c"].Status.Tasks, 1)
}
