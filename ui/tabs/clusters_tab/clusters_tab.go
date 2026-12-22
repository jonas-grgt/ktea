package clusters_tab

import (
	"fmt"
	"github.com/jonas-grgt/ktea/ccloud"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/sradmin"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages"
	"github.com/jonas-grgt/ktea/ui/pages/add_cluster_page"
	"github.com/jonas-grgt/ktea/ui/pages/ccloud_cluster_page"
	"github.com/jonas-grgt/ktea/ui/pages/clusters_page"
	"github.com/jonas-grgt/ktea/ui/pages/create_cluster_page"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var actionBack = keymap.Define("clusters.back", "clusters", "esc")

type state int

type Model struct {
	state         state
	active        pages.Page
	createPage    pages.Page
	config        *config.Config
	statusbar     *statusbar.Model
	ktx           *kontext.ProgramKtx
	kConnChecker  kadmin.ConnChecker
	srConnChecker sradmin.ConnChecker
	escGoesBack   bool
	// confluentInstalled offers adding Confluent Cloud clusters
	confluentInstalled bool
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	if m.statusbar != nil {
		views = append(views, m.statusbar.View(ktx, renderer))
	}

	views = append(views, m.active.View(ktx, renderer))

	return ui.JoinVertical(
		lipgloss.Top,
		views...,
	)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if m.active == nil {
		return nil
	}
	switch msg := msg.(type) {

	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionBack):
			if m.escGoesBack {
				return m.active.Update(msg)
			}
			// without clusters esc goes back to choosing how to add the first one
			if _, ok := m.active.(*add_cluster_page.Model); !ok && m.confluentInstalled {
				return m.toAddClusterPage()
			}
			return nil
		case keymap.Matches(msg, clusters_page.ActionCreate):
			if _, ok := m.active.(*clusters_page.Model); ok {
				// the key is not passed on, it would move the selection of the add cluster page
				return m.toAddClusterPage()
			}
		case keymap.Matches(msg, clusters_page.ActionEdit):
			if clustersPage, ok := m.active.(*clusters_page.Model); ok {
				clusterName := clustersPage.SelectedCluster()
				selectedCluster := m.ktx.Config().FindClusterByName(*clusterName)
				m.active = create_cluster_page.NewEditClusterPage(
					m,
					m.kConnChecker,
					m.srConnChecker,
					m.ktx.Config(),
					m.ktx.Config(),
					m.ktx,
					*selectedCluster,
					kadmin.CertValidator,
					create_cluster_page.WithTitle(fmt.Sprintf("Clusters / %s / Edit", selectedCluster.Name)),
				)
			}
		}
	}

	// in case the active page might have changed, update the statusbar provider
	m.statusbar.SetProvider(m.active)

	return m.active.Update(msg)
}

func (m *Model) ToClustersPage() tea.Cmd {
	var cmd tea.Cmd
	m.active, cmd = clusters_page.New(m.ktx, m.kConnChecker)
	m.statusbar.SetProvider(m.active)
	return cmd
}

// toAddClusterPage lets the user choose how to add a cluster,
// unless the Confluent CLI is not installed: then it can only be added manually.
func (m *Model) toAddClusterPage() tea.Cmd {
	if !m.confluentInstalled {
		return m.ToCreateClusterPage()
	}
	shortcuts := []statusbar.Shortcut{{"Confirm", "enter"}}
	if m.config.HasClusters() {
		shortcuts = append(shortcuts, statusbar.Shortcut{"Go Back", keymap.Hint(actionBack)})
	}
	m.active = add_cluster_page.New(m, m.ktx, shortcuts)
	m.statusbar.SetProvider(m.active)
	return nil
}

func (m *Model) ToCreateClusterPage() tea.Cmd {
	shortcuts := []statusbar.Shortcut{
		{"Confirm", "enter"},
		{"Next Field", "tab"},
		{"Prev. Field", "s-tab"},
		{"Reset Form", create_cluster_page.ResetHint()},
	}
	var options []create_cluster_page.Option
	if m.config.HasClusters() || m.confluentInstalled {
		shortcuts = append(shortcuts, statusbar.Shortcut{"Go Back", keymap.Hint(actionBack)})
	}
	if !m.config.HasClusters() {
		options = append(options, create_cluster_page.WithTitle("Clusters / Register"))
	}
	m.active = create_cluster_page.NewCreateClusterPage(
		m,
		m.kConnChecker,
		m.srConnChecker,
		m.ktx.Config(),
		m.ktx,
		shortcuts,
		kadmin.CertValidator,
		options...,
	)
	m.statusbar.SetProvider(m.active)
	return nil
}

func (m *Model) ToCCloudClusterPage() tea.Cmd {
	var cmd tea.Cmd
	m.active, cmd = ccloud_cluster_page.New(m, m.ktx, ccloud.NewCLI(ccloud.ExecRunner(ccloud.Binary)), ccloud.LoginCmd, time.Now)
	m.statusbar.SetProvider(m.active)
	return cmd
}

// lookPath finds the Confluent CLI, replaced in tests.
var lookPath = exec.LookPath

func New(
	ktx *kontext.ProgramKtx,
	kConnChecker kadmin.ConnChecker,
	srConnChecker sradmin.ConnChecker,
	stsBar *statusbar.Model,
) (*Model, tea.Cmd) {
	var cmd tea.Cmd
	m := Model{}
	m.kConnChecker = kConnChecker
	m.srConnChecker = srConnChecker
	m.ktx = ktx
	m.config = ktx.Config()
	m.statusbar = stsBar
	_, err := lookPath(ccloud.Binary)
	m.confluentInstalled = err == nil
	if m.config.HasClusters() {
		var listPage, c = clusters_page.New(ktx, m.kConnChecker)
		cmd = c
		m.escGoesBack = true
		m.active = listPage
	} else {
		m.escGoesBack = false
		m.toAddClusterPage()
	}
	m.statusbar.SetProvider(m.active)

	return &m, cmd
}
