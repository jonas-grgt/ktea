package kcon_tab

import (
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
