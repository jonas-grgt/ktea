package kcadmin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStop(t *testing.T) {
	const stop = "PUT /connectors/my%20sink/stop"
	run := func(t *testing.T, a answer) any {
		started := newFakeConnect(t, map[string]answer{stop: a}).Stop("my sink")
		require.IsType(t, StoppingStartedMsg{}, started)
		msg := started.(StoppingStartedMsg)
		return msg.AwaitCompletion()
	}

	assert.Equal(t, StopRequestedMsg{"my sink"}, run(t, answer{202, ""}))
	assert.EqualError(t, run(t, answer{404, `{"message":"HTTP 404 Not Found"}`}).(StoppingErrMsg).Err,
		"this needs Kafka Connect 3.5 or newer: HTTP 404 Not Found (404)")
	assert.EqualError(t, run(t, answer{404, `{"message":"Unknown connector my sink"}`}).(StoppingErrMsg).Err,
		"Unknown connector my sink (404)")
}
