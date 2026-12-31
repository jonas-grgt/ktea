package kcadmin

import (
	"fmt"
	"net/http"
	"net/url"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
)

// WholeConnector is the task of a restart that is not limited to a single task.
const WholeConnector = -1

// Restarter restarts a connector or one of its tasks.
// Both return a tea.Msg that can either be a RestartStartedMsg or a RestartErrMsg
type Restarter interface {
	// RestartFailed restarts the connector and its tasks as far as they failed, what runs is left alone.
	RestartFailed(name string) tea.Msg
	// RestartTask restarts a single task, whatever its state.
	RestartTask(name string, task int) tea.Msg
}

type RestartStartedMsg struct {
	Name string
	// Task is WholeConnector when the connector is restarted
	Task      int
	Restarted chan bool
	Err       chan error
}

// RestartRequestedMsg tells that Connect accepted the restart, which it carries out afterwards.
type RestartRequestedMsg struct {
	Name string
	Task int
}

type RestartErrMsg struct {
	Err error
}

func (c *RestartStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case <-c.Restarted:
		return RestartRequestedMsg{c.Name, c.Task}
	case err := <-c.Err:
		return RestartErrMsg{err}
	}
}

func (k *DefaultKcAdmin) RestartFailed(name string) tea.Msg {
	return k.restart(name, WholeConnector,
		fmt.Sprintf("/connectors/%s/restart?includeTasks=true&onlyFailed=true", url.PathEscape(name)))
}

func (k *DefaultKcAdmin) RestartTask(name string, task int) tea.Msg {
	return k.restart(name, task, fmt.Sprintf("/connectors/%s/tasks/%d/restart", url.PathEscape(name), task))
}

func (k *DefaultKcAdmin) restart(name string, task int, path string) tea.Msg {
	req, err := k.NewRequest(http.MethodPost, path, nil)
	if err != nil {
		log.Error("Error restarting Kafka Connector", "connector", name, "task", task, "error", err)
		return RestartErrMsg{err}
	}

	// buffered, the request must not block when its result is never awaited
	restarted, errs := make(chan bool, 1), make(chan error, 1)
	go execReq(
		req,
		k.client,
		func(_ any) { restarted <- true },
		func(e error) { errs <- e },
	)
	return RestartStartedMsg{Name: name, Task: task, Restarted: restarted, Err: errs}
}
