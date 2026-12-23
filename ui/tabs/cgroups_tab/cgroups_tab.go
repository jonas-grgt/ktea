package cgroups_tab

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/lagmon"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/clipper"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	"github.com/jonas-grgt/ktea/ui/pages"
	"github.com/jonas-grgt/ktea/ui/pages/cgroups_lag_page"
	"github.com/jonas-grgt/ktea/ui/pages/cgroups_page"
	"github.com/jonas-grgt/ktea/ui/pages/cgroups_reset_page"
	"github.com/jonas-grgt/ktea/ui/pages/cgroups_topics_page"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

type Model struct {
	active       pages.Page
	statusbar    *statusbar.Model
	offsetLister kadmin.OffsetLister
	resetter     kadmin.OffsetResetter
	// resetPage is the last opened reset page, it gets its results also while it is not on screen
	resetPage   *cgroups_reset_page.Model
	cgroupsPage *cgroups_page.Model
	// registry holds the lag monitors of the cluster, they keep sampling while their chart is not on screen
	registry *lagmon.Registry
	// lagReturn is the page the lag chart was opened from
	lagReturn pages.Page
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	return ui.JoinVertical(
		lipgloss.Top,
		m.statusbar.View(ktx, renderer),
		m.active.View(ktx, renderer),
	)
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	// the listing belongs to the groups page, also when another page is active
	switch msg.(type) {
	case kadmin.ConsumerGroupListingStartedMsg, kadmin.ConsumerGroupsListedMsg, kadmin.ConsumerGroupListingErrorMsg:
		m.statusbar.SetProvider(m.active)
		return m.cgroupsPage.Update(msg)
	case kadmin.GroupInspectionStartedMsg, kadmin.GroupInspectedMsg,
		kadmin.ResetPlanStartedMsg, kadmin.ResetPlannedMsg,
		kadmin.ResetApplyStartedMsg, kadmin.ResetAppliedMsg:
		// the status bar is shared between the tabs, it is left to the one on screen
		if m.resetPage == nil {
			return nil
		}
		return m.resetPage.Update(msg)
	case cgroups_lag_page.TickMsg:
		// the render loop of a chart that is no longer on screen ends here
		if _, ok := m.active.(*cgroups_lag_page.Model); !ok {
			return nil
		}
	}

	cmd := m.active.Update(msg)

	// in case the active page might have changed, update the statusbar provider
	m.statusbar.SetProvider(m.active)

	return cmd
}

func (m *Model) ToCGroupsPage() tea.Cmd {
	m.active = m.cgroupsPage
	return nil
}

func (m *Model) ToCGroupTopicsPage(group string) tea.Cmd {
	page, cmd := cgroups_topics_page.New(m.offsetLister, group, m,
		cgroups_topics_page.WithMonitoredTopic(func(topic string) bool {
			return m.registry.Has(m.registry.Key(group, topic))
		}))
	m.active = page
	return cmd
}

func (m *Model) ToCGroupResetPage(group, topic string) tea.Cmd {
	page, cmd := cgroups_reset_page.New(m.resetter, group, topic, clipper.New(), m)
	m.resetPage = page
	m.active = page
	return cmd
}

// ToCGroupLagPage opens the lag chart, it stays on the current page when the lag cannot be monitored.
func (m *Model) ToCGroupLagPage(group, topic string) tea.Cmd {
	page, cmd, err := cgroups_lag_page.New(m.registry, m.registry.Key(group, topic), m)
	if err != nil {
		return func() tea.Msg { return tabs.LagMonitorRefusedMsg{Err: err} }
	}
	if _, onChart := m.active.(*cgroups_lag_page.Model); !onChart {
		m.lagReturn = m.active
	}
	m.active = page
	return cmd
}

func (m *Model) BackFromLagPage() tea.Cmd {
	m.active = m.lagReturn
	if m.active == nil {
		m.active = m.cgroupsPage
	}
	m.lagReturn = nil
	// the markers of the monitored lags are taken again
	return m.active.Update(ui.RegainedFocusMsg{})
}

func New(
	cgroupLister kadmin.CGroupLister,
	cgroupDeleter kadmin.CGroupDeleter,
	consumerGroupOffsetLister kadmin.OffsetLister,
	offsetResetter kadmin.OffsetResetter,
	registry *lagmon.Registry,
	statusbar *statusbar.Model,
) (*Model, tea.Cmd) {
	m := &Model{}
	cgroupsPage, cmd := cgroups_page.New(cgroupLister, cgroupDeleter, m, cgroups_page.WithMonitored(registry.HasGroup))

	m.offsetLister = consumerGroupOffsetLister
	m.resetter = offsetResetter
	m.registry = registry
	m.cgroupsPage = cgroupsPage
	m.active = cgroupsPage
	m.statusbar = statusbar

	return m, cmd
}
