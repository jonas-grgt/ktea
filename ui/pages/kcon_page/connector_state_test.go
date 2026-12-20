package kcon_page

import (
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ktea/kcadmin"
	"ktea/tests"
	"ktea/ui/tabs"
)

func connectorsIn(state string) kcadmin.Connectors {
	return kcadmin.Connectors{
		"my-connector": {Status: kcadmin.ConnectorStatus{
			Name:      "my-connector",
			Connector: kcadmin.ConnectorState{State: state},
		}},
	}
}

// listing returns a lister answering with the connector in the given states, the last one repeated.
func listing(calls *atomic.Int32, states ...string) func() tea.Msg {
	return func() tea.Msg {
		i := int(calls.Add(1)) - 1
		state := states[min(i, len(states)-1)]
		c := make(chan kcadmin.Connectors, 1)
		c <- connectorsIn(state)
		return kcadmin.ConnectorListingStartedMsg{Connectors: c, Err: make(chan error, 1)}
	}
}

func TestWaitForConnectorState(t *testing.T) {
	connectorStatePollInterval = time.Millisecond

	t.Run("polls until the connector is in the state", func(t *testing.T) {
		var calls atomic.Int32
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "PAUSED", "PAUSED", "RUNNING")))

		msg := waitForConnectorState(kca, "my-connector", "RUNNING", time.Now().Add(time.Minute))

		require.IsType(t, ConnectorStateChanged{}, msg)
		assert.Equal(t, "RUNNING", (*msg.(ConnectorStateChanged).Connectors)["my-connector"].Status.Connector.State)
		assert.EqualValues(t, 3, calls.Load())
	})

	t.Run("does not list once the deadline has passed", func(t *testing.T) {
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(func() tea.Msg {
			t.Fatal("listed the connectors after the deadline")
			return nil
		}))

		msg := waitForConnectorState(kca, "my-connector", "RUNNING", time.Now().Add(-time.Second))

		require.IsType(t, kcadmin.ConnectorListingErrMsg{}, msg)
		assert.Contains(t, msg.(kcadmin.ConnectorListingErrMsg).Err.Error(), "timeout")
	})

	t.Run("gives up after the deadline", func(t *testing.T) {
		var calls atomic.Int32
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "PAUSED")))

		msg := waitForConnectorState(kca, "my-connector", "RUNNING", time.Now().Add(20*time.Millisecond))

		assert.IsType(t, kcadmin.ConnectorListingErrMsg{}, msg)
	})
}

// The command polls on its own goroutine while the page keeps handling messages,
// run with -race to catch it touching the page.
func TestAwaitConnectorStateDoesNotTouchThePage(t *testing.T) {
	connectorStatePollInterval = time.Millisecond
	var calls atomic.Int32
	page, _ := New(
		tabs.NewMockKConTabNavigator(),
		kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "PAUSED", "PAUSED", "PAUSED", "RUNNING"))),
		"connect",
	)
	page.Update(kcadmin.ConnectorsListedMsg{Connectors: connectorsIn("PAUSED")})
	page.View(tests.Kontext, tests.Renderer)
	page.Update(kcadmin.ResumingStartedMsg{})

	cmd := page.Update(kcadmin.ResumeRequestedMsg{})
	require.NotNil(t, cmd)
	done := make(chan tea.Msg)
	go func() { done <- cmd() }()

	// the page keeps changing while the command runs
	for i := 0; i < 20; i++ {
		page.Update(kcadmin.ResumingStartedMsg{})
		page.Update(ConnectorStateChanged{Connectors: &kcadmin.Connectors{}})
	}

	assert.IsType(t, ConnectorStateChanged{}, <-done)
}
