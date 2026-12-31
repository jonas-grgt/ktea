package kcadmin

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// StopTimeout is how long a request to stop a connector can take, Connect stops it afterwards.
const StopTimeout = 30 * time.Second

// Stopper stops a connector: other than paused, a stopped connector has no tasks anymore. It keeps its config.
type Stopper interface {
	// Stop returns a StoppingStartedMsg
	Stop(name string) tea.Msg
}

type StoppingStartedMsg struct {
	Name    string
	Stopped chan bool
	Err     chan error
}

type StopRequestedMsg struct {
	Name string
}

type StoppingErrMsg struct {
	Err error
}

func (c *StoppingStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case <-c.Stopped:
		return StopRequestedMsg{c.Name}
	case err := <-c.Err:
		return StoppingErrMsg{err}
	}
}

func (k *DefaultKcAdmin) Stop(name string) tea.Msg {
	// buffered, the request must not block when its result is never awaited
	stopped, errs := make(chan bool, 1), make(chan error, 1)
	go func() {
		if err := k.setState(name, "stop"); err != nil {
			errs <- err
			return
		}
		stopped <- true
	}()
	return StoppingStartedMsg{name, stopped, errs}
}

// setState asks Connect to stop, pause or resume the connector, which it does afterwards.
func (k *DefaultKcAdmin) setState(name, change string) error {
	_, err := callWithin[any](k, StopTimeout, http.MethodPut,
		fmt.Sprintf("/connectors/%s/%s", url.PathEscape(name), change), "")
	if change == "stop" {
		return needsVersion(err, "3.5")
	}
	return err
}

// needsVersion explains the error of a Connect that is too old to know the request.
func needsVersion(err error, version string) error {
	var refused *ResponseError
	if !errors.As(err, &refused) || (refused.Status != http.StatusNotFound && refused.Status != http.StatusMethodNotAllowed) {
		return err
	}
	// a known request for a connector that is gone
	if strings.HasPrefix(refused.Message, "Connector ") || strings.HasPrefix(refused.Message, "Unknown connector") {
		return err
	}
	return fmt.Errorf("this needs Kafka Connect %s or newer: %w", version, err)
}
