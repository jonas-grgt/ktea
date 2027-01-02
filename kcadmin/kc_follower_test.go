package kcadmin

import (
	"context"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFollowWaitsForAConnectorThatIsNotListedYet(t *testing.T) {
	listings := 0
	lister := NewMock(WithListActiveConnectorsFunc(func() tea.Msg {
		listings++
		if listings <= 3 {
			return ConnectorsListedMsg{Connectors: Connectors{}}
		}
		return ConnectorsListedMsg{Connectors: Connectors{"my-sink": {Status: ConnectorStatus{
			Connector: ConnectorState{State: "RUNNING"},
			Tasks:     []TaskState{{State: "RUNNING"}},
		}}}}
	}))

	connectors, err := Follow(
		context.Background(), lister, "my-sink", WholeConnector, 2, time.Millisecond, time.Now().Add(time.Minute))

	require.NoError(t, err)
	assert.Contains(t, *connectors, "my-sink")
	assert.Equal(t, 5, listings)
}
