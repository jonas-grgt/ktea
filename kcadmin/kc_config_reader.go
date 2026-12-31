package kcadmin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"

	"github.com/jonas-grgt/ktea/async"
)

// ConfigReader reads the configuration of a connector.
// returns a tea.Msg that can be either a ConfigReadingStartedMsg or a ConfigReadingErrMsg
type ConfigReader interface {
	ReadConfig(name string) tea.Msg
}

type ConfigReadingStartedMsg struct {
	Config chan string
	Err    chan error
	// ReqID is set by the page that requested the config, and copied into its result.
	ReqID async.ReqID
}

// ConfigReadMsg has the config as indented JSON, sorted by key: Connect returns the keys in no useful order.
type ConfigReadMsg struct {
	Config string
	ReqID  async.ReqID
}

type ConfigReadingErrMsg struct {
	Err   error
	ReqID async.ReqID
}

func (c *ConfigReadingStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case config := <-c.Config:
		return ConfigReadMsg{config, c.ReqID}
	case err := <-c.Err:
		return ConfigReadingErrMsg{err, c.ReqID}
	}
}

func (k *DefaultKcAdmin) ReadConfig(name string) tea.Msg {
	req, err := k.NewRequest(http.MethodGet, fmt.Sprintf("/connectors/%s/config", url.PathEscape(name)), nil)
	if err != nil {
		log.Error("Error reading connector config", "connector", name, "error", err)
		return ConfigReadingErrMsg{Err: err}
	}

	// buffered, the request must not block when its result is never awaited
	configs, errs := make(chan string, 1), make(chan error, 1)
	go execReq(
		req,
		k.client,
		func(config map[string]any) {
			formatted, err := formatConfig(config)
			if err != nil {
				errs <- err
				return
			}
			configs <- formatted
		},
		func(e error) { errs <- e },
	)
	return ConfigReadingStartedMsg{Config: configs, Err: errs}
}

func formatConfig(config map[string]any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	// keep the &, < and > of URLs and queries readable
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(config); err != nil {
		return "", err
	}
	return string(bytes.TrimSpace(b.Bytes())), nil
}
