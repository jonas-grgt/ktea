package kcadmin

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"net/http"
)

func (k *DefaultKcAdmin) ListActiveConnectors() tea.Msg {
	req, err := k.NewRequest(http.MethodGet, "/connectors?expand=status", nil)

	if err != nil {
		log.Error("Error Listing Kafka Connectors", err)
		return ConnectorListingErrMsg{Err: err}
	}

	var (
		// buffered, the listing must not block when its result is never awaited
		cChan = make(chan Connectors, 1)
		eChan = make(chan error, 1)
	)

	go execReq(
		req,
		k.client,
		func(r Connectors) { cChan <- r },
		func(e error) { eChan <- e },
	)

	return ConnectorListingStartedMsg{Connectors: cChan, Err: eChan}
}
