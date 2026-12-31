package kcadmin

import (
	"net/http"
	"net/http/httptest"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jonas-grgt/ktea/config"
)

// restartAgainst runs restart against a Connect answering with status and body, and returns its result and request.
func restartAgainst(t *testing.T, status int, body string, restart func(k *DefaultKcAdmin) tea.Msg) (tea.Msg, string) {
	t.Helper()
	requests := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.RequestURI()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	started := restart(New(srv.Client(), &config.KafkaConnectConfig{Url: srv.URL}))
	require.IsType(t, RestartStartedMsg{}, started)
	msg := started.(RestartStartedMsg)
	return msg.AwaitCompletion(), <-requests
}

func TestRestartFailed(t *testing.T) {
	msg, request := restartAgainst(t, http.StatusAccepted, `{"name":"my sink","tasks":[]}`,
		func(k *DefaultKcAdmin) tea.Msg { return k.RestartFailed("my sink") })

	assert.Equal(t, RestartRequestedMsg{"my sink", WholeConnector}, msg)
	assert.Equal(t, "POST /connectors/my%20sink/restart?includeTasks=true&onlyFailed=true", request)
}

func TestRestartTask(t *testing.T) {
	msg, request := restartAgainst(t, http.StatusNoContent, "",
		func(k *DefaultKcAdmin) tea.Msg { return k.RestartTask("my-sink", 2) })

	assert.Equal(t, RestartRequestedMsg{"my-sink", 2}, msg)
	assert.Equal(t, "POST /connectors/my-sink/tasks/2/restart", request)
}

func TestErrorsContainTheMessageOfConnect(t *testing.T) {
	restart := func(k *DefaultKcAdmin) tea.Msg { return k.RestartTask("my-sink", 2) }

	msg, _ := restartAgainst(t, http.StatusConflict, `{"error_code":409,"message":"rebalance in progress"}`, restart)
	assert.EqualError(t, msg.(RestartErrMsg).Err, "rebalance in progress (409)")

	msg, _ = restartAgainst(t, http.StatusBadGateway, "<html>", restart)
	assert.EqualError(t, msg.(RestartErrMsg).Err, "Error unexpected response code (502)")
}
