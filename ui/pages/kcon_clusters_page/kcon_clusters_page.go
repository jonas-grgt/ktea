package kcon_clusters_page

import (
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_page"
	"reflect"
)

var actionView = keymap.Define("kcon_clusters.view", "kcon_clusters", "enter")

type Model struct {
	table        table.Model
	loadKConPage kcon_page.LoadPage
	cluster      *config.Cluster
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {

	var rows []table.Row
	for _, cluster := range ktx.Config().ActiveCluster().KafkaConnectClusters {
		rows = append(rows, table.Row{cluster.Name})
	}

	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetColumns([]table.Column{
		{"Name", ktx.WindowWidth - 4},
	})
	m.table.SetRows(rows)
	m.table.SetHeight(ktx.AvailableHeight - 2)
	b := border.New(border.WithTitleFn(func() string {
		return border.KeyValueTitle(
			"Total Kafka Connect Clusters",
			fmt.Sprintf("%d/%d", len(rows), len(m.cluster.KafkaConnectClusters)),
			true,
		)
	}))
	return renderer.Render(b.View(ktable.View(&m.table)))
}

// openSelected shows the connectors of the selected Kafka Connect cluster.
func (m *Model) openSelected() tea.Cmd {
	var name = m.table.SelectedRow()[0]
	for _, cluster := range m.cluster.KafkaConnectClusters {
		if cluster.Name == name {
			return m.loadKConPage(cluster)
		}
	}
	panic("Kafka Connect cluster " + name + " not found in active Kafka Cluster config.")
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if keymap.Matches(msg, actionView) {
			return m.openSelected()
		}
	case ktable.RowActivatedMsg:
		return m.openSelected()
	}

	c := ktable.Update(&m.table, msg)

	return c
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{"View", keymap.Hint(actionView)},
	}
}

func (m *Model) Title() string {
	return "Kafka Connect Clusters"
}

func New(cluster *config.Cluster, loadKConPage kcon_page.LoadPage) (*Model, tea.Cmd) {
	m := Model{
		loadKConPage: loadKConPage,
		cluster:      cluster,
	}
	m.table = ktable.NewDefaultTable()
	return &m, nil
}
