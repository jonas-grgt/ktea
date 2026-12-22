package clusters_page

import (
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
	"fmt"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/confirm"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/pages"
	"reflect"
	"sort"
	"strings"
)

var (
	actionSwitch = keymap.Define("clusters.switch", "clusters", "enter")
	// ActionEdit opens the edit page of the selected cluster, the clusters tab handles it.
	ActionEdit = keymap.Define("clusters.edit", "clusters", "ctrl+e")
	// ActionCreate opens the page to add a cluster, the clusters tab handles it.
	ActionCreate = keymap.Define("clusters.create", "clusters", "ctrl+n")
)

type Model struct {
	table         *table.Model
	rows          []table.Row
	border        *border.Model
	ktx           *kontext.ProgramKtx
	cmdBar        *cmdbar.TableCmdsBar
	confirm       *confirm.Model
	tableFocussed bool
	connChecker   kadmin.ConnChecker
}

type ClusterSwitchedMsg struct {
	Cluster *config.Cluster
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	cmdBarView := m.cmdBar.View(ktx, renderer)

	m.table.SetColumns([]table.Column{
		{"Active", int(float64(ktx.WindowWidth-5) * 0.05)},
		{"Name", int(float64(ktx.WindowWidth-5) * 0.95)},
	})
	m.table.SetRows(m.rows)
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableTableHeight())

	content := ui.JoinVertical(lipgloss.Top, cmdBarView, m.border.View(ktable.View(m.table)))
	return m.confirm.View(content, ktx.WindowWidth, ktx.AvailableHeight)
}

// switchToSelected checks the connection to the selected cluster, when the table is focussed.
func (m *Model) switchToSelected() tea.Cmd {
	if m.cmdBar.IsFocussed() || m.SelectedCluster() == nil {
		return nil
	}
	// read the selection here, a Cmd runs on its own goroutine
	cluster := m.ktx.Config().FindClusterByName(*m.SelectedCluster())
	return func() tea.Msg {
		return m.connChecker(cluster)
	}
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	log.Debug(reflect.TypeOf(msg))

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case ClusterSwitchedMsg:
		// immediately recreate the rows updating the active cluster
		m.rows = m.createRows()
	case kadmin.ConnCheckStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case kadmin.ConnCheckSucceededMsg:
		// switch to the cluster that was checked, the selection may have moved since.
		// Switch on the event loop, a Cmd runs on its own goroutine.
		if msg.Cluster == nil || m.ktx.Config().FindClusterByName(msg.Cluster.Name) == nil {
			// the checked cluster has been deleted in the meantime
			log.Warn("connection check succeeded for an unknown cluster, not switching")
			break
		}
		activeCluster := m.ktx.Config().SwitchCluster(msg.Cluster.Name)
		cmds = append(cmds, func() tea.Msg {
			kadmin.MaybeIntroduceLatency()
			return ClusterSwitchedMsg{activeCluster}
		})
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, cmdbar.ActionDelete):
			if !m.cmdBar.IsFocussed() && m.SelectedCluster() != nil {
				return m.confirmDelete(*m.SelectedCluster())
			}
		case keymap.Matches(msg, actionSwitch):
			cmds = append(cmds, m.switchToSelected())
		}
	case ktable.RowActivatedMsg:
		cmds = append(cmds, m.switchToSelected())
	}

	msg, cmd := m.cmdBar.Update(msg)
	m.tableFocussed = !m.cmdBar.IsFocussed()
	cmds = append(cmds, cmd)

	// make sure table navigation is off when the cmdbar is focussed
	if !m.cmdBar.IsFocussed() {
		cmd := ktable.Update(m.table, msg)
		cmds = append(cmds, cmd)
	}

	m.rows = m.createRows()

	return tea.Batch(cmds...)
}

// confirmDelete asks to confirm deleting the cluster, unless it is the active one,
// which cannot be deleted.
func (m *Model) confirmDelete(cluster string) tea.Cmd {
	if m.ktx.Config().ActiveCluster().Name == cluster {
		return func() tea.Msg { return ActiveClusterDeleteErrMsg{} }
	}
	m.confirm.Open(
		"Delete Cluster",
		cluster+lipgloss.NewStyle().
			Foreground(styles.Current.Accent).
			Bold(true).
			Render(" will be deleted permanently"),
		func() tea.Msg {
			m.ktx.Config().DeleteCluster(cluster)
			return config.ClusterDeletedMsg{Name: cluster}
		},
	)
	return nil
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.confirm.IsOpen() {
		return m.confirm.Shortcuts()
	}
	return []statusbar.Shortcut{
		{"Switch Cluster", keymap.Hint(actionSwitch)},
		{"Edit", keymap.Hint(ActionEdit)},
		{"Delete", cmdbar.DeleteHint()},
		{"Create", keymap.Hint(ActionCreate)},
	}
}

func (m *Model) Title() string {
	return "Clusters"
}

func (m *Model) SelectedCluster() *string {
	row := m.table.SelectedRow()
	if row == nil {
		return nil
	}
	return &row[1]
}

func (m *Model) createRows() []table.Row {
	var rows []table.Row
	for _, c := range m.ktx.Config().Clusters {
		if m.cmdBar.GetSearchTerm() != "" {
			if !strings.Contains(strings.ToUpper(c.Name), strings.ToUpper(m.cmdBar.GetSearchTerm())) {
				continue
			}
		}
		var activeCell string
		if c.Active {
			activeCell = "X"
		} else {
			activeCell = ""
		}
		rows = append(rows, table.Row{activeCell, c.Name})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i][1] < rows[j][1]
	})
	return rows
}

type ActiveClusterDeleteErrMsg struct {
}

func New(
	ktx *kontext.ProgramKtx,
	connChecker kadmin.ConnChecker,
) (pages.Page, tea.Cmd) {

	model := Model{}
	model.connChecker = connChecker
	model.tableFocussed = true

	searchCmdBar := cmdbar.NewSearchCmdBar("Search clusters by name")
	notifierCmdBar := cmdbar.NewNotifierCmdBar("clusters-page")

	clusterDeletedHandler := func(msg config.ClusterDeletedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Cluster has been deleted")
		return true, m.AutoHideCmd("clusters-page")
	}
	activeClusterDeleteErrMsgHandler := func(msg ActiveClusterDeleteErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Unable to delete", fmt.Errorf("active cluster"))
		return true, m.AutoHideCmd("clusters-page")
	}
	connCheckStartedHandler := func(msg kadmin.ConnCheckStartedMsg, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithLoadingMsg("Checking connectivity to " + msg.Cluster.Name)
		return true, cmd
	}
	connCheckErrHandler := func(msg kadmin.ConnCheckErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Connection check failed", msg.Err)
		return true, nil
	}
	connErrHandler := func(msg kadmin.ConnErrMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowErrorMsg("Unable to connect, try again or edit clusters", msg.Err)
		return true, nil
	}
	connCheckSucceededHandler := func(msg kadmin.ConnCheckSucceededMsg, m *notifier.Model) (bool, tea.Cmd) {
		cmd := m.SpinWithRocketMsg("Connection check succeeded, switching cluster")
		return true, cmd
	}
	clusterSwitchedHandler := func(msg ClusterSwitchedMsg, m *notifier.Model) (bool, tea.Cmd) {
		m.ShowSuccessMsg("Cluster switched to " + msg.Cluster.Name)
		return true, m.AutoHideCmd("clusters-page")
	}

	cmdbar.BindNotificationHandler(notifierCmdBar, clusterDeletedHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, activeClusterDeleteErrMsgHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, connCheckStartedHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, connCheckErrHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, connErrHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, connCheckSucceededHandler)
	cmdbar.BindNotificationHandler(notifierCmdBar, clusterSwitchedHandler)

	model.ktx = ktx
	t := ktable.NewDefaultTable()
	model.table = &t
	model.confirm = confirm.New()
	model.cmdBar = cmdbar.NewTableCmdsBar(
		searchCmdBar,
		notifierCmdBar,
		nil,
	)
	model.border = border.New(
		border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			return border.KeyValueTitle("Total Clusters", fmt.Sprintf(" %d/%d", len(model.rows), len(model.ktx.Config().Clusters)), model.tableFocussed)
		}))
	model.rows = model.createRows()
	return &model, nil
}
