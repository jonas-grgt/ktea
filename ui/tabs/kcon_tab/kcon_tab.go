package kcon_tab

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kcadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/editor"
	"github.com/jonas-grgt/ktea/ui/pages"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_clusters_page"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_config_page"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_create_page"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_offsets_page"
	"github.com/jonas-grgt/ktea/ui/pages/kcon_page"
	"net/http"
)

type Model struct {
	active    pages.Page
	statusbar *statusbar.Model
	kconsPage *kcon_clusters_page.Model
	// the connectors of the Connect cluster opened last, kept while the config or offsets of one are shown
	kconPage *kcon_page.Model
	kca      kcadmin.Admin
	kconName string
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	if m.statusbar != nil {
		views = append(views, m.statusbar.View(ktx, renderer))
	}

	views = append(views, m.active.View(ktx, renderer))

	return ui.JoinVertical(lipgloss.Top, views...)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	// in case the active page might have changed, update the statusbar provider
	m.statusbar.SetProvider(m.active)

	if m.kconPage != nil && m.active != pages.Page(m.kconPage) && m.active != pages.Page(m.kconsPage) {
		switch msg.(type) {
		case tea.KeyMsg, tea.MouseMsg, tea.PasteMsg:
		default:
			// the connectors behind the page of one still follow a listing, pause or restart
			return tea.Batch(m.active.Update(msg), m.kconPage.Update(msg))
		}
	}
	return m.active.Update(msg)
}

func (m *Model) ToKConsPage() tea.Cmd {
	m.active = m.kconsPage
	m.statusbar.SetProvider(m.active)
	return nil
}

func (m *Model) ToConnectorsPage(refresh bool) tea.Cmd {
	m.active = m.kconPage
	m.statusbar.SetProvider(m.active)
	if refresh {
		return m.kconPage.Refresh()
	}
	return nil
}

func (m *Model) ToConnectorConfigPage(connector string, edit bool) tea.Cmd {
	page, cmd := kcon_config_page.New(
		m, m.kca, clipper.New(), editor.Open("connector.json"), m.kconName, connector, edit)
	m.active = page
	m.statusbar.SetProvider(m.active)
	return cmd
}

func (m *Model) ToConnectorOffsetsPage(connector string) tea.Cmd {
	page, cmd := kcon_offsets_page.New(
		m, m.kca, clipper.New(), editor.Open("offsets.json"), m.kconName, connector)
	m.active = page
	m.statusbar.SetProvider(m.active)
	return cmd
}

func (m *Model) ToCreateConnectorPage(cloned string) tea.Cmd {
	page, cmd := kcon_create_page.New(m, m.kca, editor.Open("connector.json"), m.kconName, cloned)
	m.active = page
	m.statusbar.SetProvider(m.active)
	return cmd
}

func (m *Model) loadKConPage(c config.KafkaConnectConfig) tea.Cmd {
	m.kca = kcadmin.New(http.DefaultClient, &c)
	m.kconName = c.Name
	var cmd tea.Cmd
	m.kconPage, cmd = kcon_page.New(m, m.kca, c.Name)
	m.active = m.kconPage
	return cmd
}

func New(cluster *config.Cluster, stsBar *statusbar.Model) (*Model, tea.Cmd) {
	m := Model{}
	kconsPage, cmd := kcon_clusters_page.New(cluster, m.loadKConPage)
	m.kconsPage = kconsPage
	m.active = kconsPage
	m.statusbar = stsBar
	return &m, cmd
}
