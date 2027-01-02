package kcon_tab

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/tests"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_page"
)

func connectors(state string) kcadmin.Connectors {
	return kcadmin.Connectors{"my-sink": {Status: kcadmin.ConnectorStatus{
		Connector: kcadmin.ConnectorState{State: state},
	}}}
}

func newConnectorsTab() *Model {
	tab, _ := New(&config.Cluster{}, statusbar.New())
	tab.loadKConPage(config.KafkaConnectConfig{Name: "my-connect", Url: "http://localhost:1"})
	tab.Update(kcadmin.ConnectorsListedMsg{Connectors: connectors("RUNNING")})
	render(tab)
	return tab
}

func render(tab *Model) string {
	return ansi.Strip(tab.View(tests.NewKontext(), tests.Renderer))
}

func TestConfigOpensAndReturnsToTheConnectors(t *testing.T) {
	tab := newConnectorsTab()

	assert.NotNil(t, tab.Update(tests.Ctrl('o')), "the config is read")
	assert.Equal(t, "Kafka Connect Clusters / my-connect / my-sink / Config", tab.active.Title())
	tab.Update(kcadmin.ConfigReadMsg{Config: `{"topics": "orders"}`})
	assert.Contains(t, render(tab), "orders")

	tab.Update(tests.Key(tea.KeyEsc))
	assert.Contains(t, render(tab), "Total Connectors")
}

func TestConnectorsAreKeptUpToDateBehindTheConfig(t *testing.T) {
	tab := newConnectorsTab()
	tab.Update(kcadmin.PausingStartedMsg{Name: "my-sink"})
	tab.Update(tests.Ctrl('o'))

	changed := connectors("PAUSED")
	tab.Update(kcon_page.ConnectorStateChanged{Connectors: &changed})
	// keys are for the config only
	tab.Update(tests.Key(tea.KeyF2))
	tab.Update(tests.Key(tea.KeyEsc))

	view := render(tab)
	assert.Contains(t, view, "PAUSED")
	assert.NotContains(t, view, "PAUSING")
	assert.NotContains(t, view, "deleted permanently")
}

func TestRefreshedConnectorsStayWithTheirConnectCluster(t *testing.T) {
	serve := func(connector string) config.KafkaConnectConfig {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprintf(w, `{%q: {"status": {"name": %q, "connector": {"state": "RUNNING"}, "tasks": []}}}`, connector, connector)
		}))
		t.Cleanup(srv.Close)
		return config.KafkaConnectConfig{Name: connector, Url: srv.URL}
	}
	tab, _ := New(&config.Cluster{}, statusbar.New())
	list := func(msg tea.Msg) {
		started := msg.(kcadmin.ConnectorListingStartedMsg)
		tab.Update(started.AwaitCompletion())
	}

	tab.loadKConPage(serve("sink-of-a"))
	refresh := tab.ToConnectorsPage(true)
	list(refresh())
	assert.Contains(t, render(tab), "sink-of-a")

	late := tab.ToConnectorsPage(true)()
	list(tab.loadKConPage(serve("sink-of-b"))())
	list(late)
	assert.Contains(t, render(tab), "sink-of-b")
	assert.NotContains(t, render(tab), "sink-of-a")
}

func TestConnectorsAreRefreshedBehindTheConfig(t *testing.T) {
	tab := newConnectorsTab()
	refresh := tab.ToConnectorsPage(true)
	tab.ToConnectorConfigPage("new-sink", false)
	id := refresh().(kcadmin.ConnectorListingStartedMsg).ReqID

	tab.Update(kcadmin.ConnectorsListedMsg{ReqID: id, Connectors: kcadmin.Connectors{"new-sink": {}}})
	tab.Update(tests.Key(tea.KeyEsc))

	assert.Contains(t, render(tab), "new-sink")
}
