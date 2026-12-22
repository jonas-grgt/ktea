// Package add_cluster_page lets the user choose how to add a cluster.
package add_cluster_page

import (
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/tabs"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

type Navigator interface {
	tabs.ClustersTabNavigator
	ToCreateClusterPage() tea.Cmd
	ToCCloudClusterPage() tea.Cmd
}

type source int

const (
	sourceManual source = iota
	sourceConfluentCloud
)

type Model struct {
	navigator Navigator
	form      *huh.Form
	source    source
	border    *border.Model
	shortcuts []statusbar.Shortcut
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	if !ktx.Config().HasClusters() {
		views = append(views, renderer.Render("\n"+lipgloss.NewStyle().PaddingLeft(1).
			Render("No clusters configured. Please create your first cluster!")+"\n"))
	}
	form := renderer.RenderWithStyle(ui.RenderForm(m.form, huh.LayoutDefault), styles.Form)
	views = append(views, m.border.View(lipgloss.NewStyle().
		PaddingBottom(ktx.AvailableHeight-2).
		Render(form)))
	return ui.JoinVertical(lipgloss.Top, views...)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
		return m.navigator.ToClustersPage()
	}
	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}
	if m.form.State != huh.StateCompleted {
		return cmd
	}
	if m.source == sourceConfluentCloud {
		return m.navigator.ToCCloudClusterPage()
	}
	return m.navigator.ToCreateClusterPage()
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return m.shortcuts
}

func (m *Model) Title() string {
	return "Clusters / Add"
}

func New(navigator Navigator, ktx *kontext.ProgramKtx, shortcuts []statusbar.Shortcut) *Model {
	m := &Model{
		navigator: navigator,
		border:    border.New(border.WithTitle("Add Cluster")),
		shortcuts: shortcuts,
	}
	m.form = huh.NewForm(huh.NewGroup(
		huh.NewSelect[source]().
			Title("How do you want to add the cluster?").
			Options(
				huh.NewOption("Manually", sourceManual),
				huh.NewOption("Confluent Cloud (using the confluent CLI)", sourceConfluentCloud),
			).
			Value(&m.source),
	).WithWidth(ktx.WindowWidth - 3)).WithTheme(styles.Huh)
	m.form.Init()
	return m
}
