package kcon_page

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/tabs"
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

		msg := waitForConnectorState(context.Background(), kca, "my-connector", "RUNNING", time.Now().Add(time.Minute), async.NextReqID())

		require.IsType(t, ConnectorStateChanged{}, msg)
		assert.Equal(t, "RUNNING", (*msg.(ConnectorStateChanged).Connectors)["my-connector"].Status.Connector.State)
		assert.EqualValues(t, 3, calls.Load())
	})

	t.Run("does not list once the deadline has passed", func(t *testing.T) {
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(func() tea.Msg {
			t.Fatal("listed the connectors after the deadline")
			return nil
		}))

		msg := waitForConnectorState(context.Background(), kca, "my-connector", "RUNNING", time.Now().Add(-time.Second), async.NextReqID())

		require.IsType(t, kcadmin.ConnectorListingErrMsg{}, msg)
		assert.Contains(t, msg.(kcadmin.ConnectorListingErrMsg).Err.Error(), "timeout")
	})

	t.Run("stops when its context is done", func(t *testing.T) {
		var calls atomic.Int32
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "PAUSED")))
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan tea.Msg)

		go func() {
			done <- waitForConnectorState(ctx, kca, "my-connector", "RUNNING", time.Now().Add(time.Minute), async.NextReqID())
		}()
		for calls.Load() < 2 {
			time.Sleep(time.Millisecond)
		}
		cancel()

		select {
		case msg := <-done:
			assert.Nil(t, msg)
		case <-time.After(5 * time.Second):
			t.Fatal("kept waiting after the context was done")
		}
	})

	t.Run("tags its result", func(t *testing.T) {
		var calls atomic.Int32
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "RUNNING")))
		id := async.NextReqID()

		msg := waitForConnectorState(context.Background(), kca, "my-connector", "RUNNING", time.Now().Add(time.Minute), id)
		assert.Equal(t, id, msg.(ConnectorStateChanged).ReqID)

		msg = waitForConnectorState(context.Background(), kca, "my-connector", "RUNNING", time.Now().Add(-time.Second), id)
		assert.Equal(t, id, msg.(kcadmin.ConnectorListingErrMsg).ReqID)
	})

	t.Run("gives up after the deadline", func(t *testing.T) {
		var calls atomic.Int32
		kca := kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "PAUSED")))

		msg := waitForConnectorState(context.Background(), kca, "my-connector", "RUNNING", time.Now().Add(20*time.Millisecond), async.NextReqID())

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

// Pause a connector of Connect cluster A, go back and open cluster B: A's state change must not show on B.
func TestIgnoresConnectorStateOfAnotherPage(t *testing.T) {
	connectorStatePollInterval = time.Millisecond
	var callsA, callsB atomic.Int32
	pageA, _ := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&callsA, "PAUSED"))), "connect-a")
	pageA.Update(kcadmin.ConnectorsListedMsg{Connectors: connectorsIn("RUNNING")})
	pageA.View(tests.Kontext, tests.Renderer)
	pageA.Update(kcadmin.PausingStartedMsg{})
	wait := pageA.Update(kcadmin.PauseRequestedMsg{})
	require.NotNil(t, wait)
	stateOfA := wait()
	require.IsType(t, ConnectorStateChanged{}, stateOfA)

	pageB, _ := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&callsB, "RUNNING"))), "connect-b")
	pageB.Update(kcadmin.ConnectorsListedMsg{Connectors: kcadmin.Connectors{
		"connector-of-b": {Status: kcadmin.ConnectorStatus{Name: "connector-of-b", Connector: kcadmin.ConnectorState{State: "RUNNING"}}},
	}})

	assert.Nil(t, pageB.Update(stateOfA))

	render := ansi.Strip(pageB.View(tests.Kontext, tests.Renderer))
	assert.Contains(t, render, "connector-of-b")
	assert.NotContains(t, render, "my-connector")
}

func TestLeavingThePageStopsWaitingForAConnectorState(t *testing.T) {
	connectorStatePollInterval = time.Millisecond
	var calls atomic.Int32
	page, _ := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&calls, "RUNNING"))), "connect")
	page.Update(kcadmin.ConnectorsListedMsg{Connectors: connectorsIn("RUNNING")})
	page.View(tests.Kontext, tests.Renderer)
	page.Update(kcadmin.PausingStartedMsg{})
	wait := page.Update(kcadmin.PauseRequestedMsg{})
	require.NotNil(t, wait)

	page.Update(tests.Key(tea.KeyEscape))

	assert.Nil(t, wait())
}

// The tab forwards to the active page: a listing of another Connect cluster's page must be ignored.
func TestIgnoresConnectorListingOfAnotherPage(t *testing.T) {
	var callsA, callsB atomic.Int32
	_, cmdA := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&callsA, "PAUSED"))), "connect-a")
	pageB, cmdB := New(tabs.NewMockKConTabNavigator(), kcadmin.NewMock(kcadmin.WithListActiveConnectorsFunc(listing(&callsB, "RUNNING"))), "connect-b")
	startedA := cmdA().(kcadmin.ConnectorListingStartedMsg)
	startedB := cmdB().(kcadmin.ConnectorListingStartedMsg)
	assert.NotZero(t, startedA.ReqID)
	pageB.Update(startedB)
	pageB.Update(startedB.AwaitCompletion())

	await := pageB.Update(startedA)
	require.NotNil(t, await, "the stale listing is still awaited")
	assert.Nil(t, pageB.Update(await()))
	assert.Nil(t, pageB.Update(kcadmin.ConnectorListingErrMsg{Err: errors.New("cluster a unreachable"), ReqID: startedA.ReqID}))

	render := ansi.Strip(pageB.View(tests.Kontext, tests.Renderer))
	assert.Contains(t, render, "RUNNING")
	assert.NotContains(t, render, "PAUSED")
	assert.NotContains(t, render, "cluster a unreachable")
}
