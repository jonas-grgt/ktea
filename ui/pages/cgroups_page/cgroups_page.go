package cgroups_page

import (
	"charm.land/log/v2"
	"cmp"
	"fmt"
	"github.com/jonas-grgt/ktea/async"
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
	"github.com/jonas-grgt/ktea/ui/tabs"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	actionView    = keymap.Define("cgroups.view", "cgroups", "enter")
	actionRefresh = keymap.Define("cgroups.refresh", "cgroups", "f5")
	actionLag     = keymap.Define("cgroups.lag", "cgroups", "w")
)

// monitoredMarker follows the name of a group whose lag is monitored.
const monitoredMarker = " ◉"

const (
	membersWidth = 9
	// fits CompletingRebalance, the longest state
	stateWidth = 19
)

type state int

const (
	stateRefreshing state = iota
	stateLoading
	stateLoaded
)

type Model struct {
	lister kadmin.CGroupLister
	// req is the listing the page waits for, the results of older listings are dropped
	req           async.Tracker
	table         table.Model
	border        *border.Model
	tcb           *cmdbar.TableCmdsBar
	confirm       *confirm.Model
	deleter       kadmin.CGroupDeleter
	groups        []*kadmin.ConsumerGroup
	rows          []table.Row
	tableFocussed bool
	sort          cmdbar.SortLabel
	state         state
	goToTop       bool
	navigator     tabs.CGroupsTabNavigator
	// monitored reports whether the lag of a group is monitored
	monitored func(group string) bool
}

type Option func(*Model)

// WithMonitored marks the groups whose lag is monitored.
func WithMonitored(monitored func(group string) bool) Option {
	return func(m *Model) {
		m.monitored = monitored
	}
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	cmdBarView := m.tcb.View(ktx, renderer)
	views = append(views, cmdBarView)

	m.table.SetColumns([]table.Column{
		{m.columnTitle("Consumer Group"), max(ktx.WindowWidth-8-membersWidth-stateWidth, 0)},
		{m.columnTitle("Members"), membersWidth},
		{"State", stateWidth},
	})
	m.table.SetRows(m.rows)
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableTableHeight())

	if m.table.SelectedRow() == nil && len(m.table.Rows()) > 0 {
		m.goToTop = true
	}

	if m.goToTop {
		m.table.GotoTop()
		m.goToTop = false
	}

	content := ui.JoinVertical(lipgloss.Top, cmdBarView, m.border.View(ktable.View(&m.table)))
	return m.confirm.View(content, ktx.WindowWidth, ktx.AvailableHeight)
}

// viewSelected shows the offsets of the selected group, when there is one.
func (m *Model) viewSelected() tea.Cmd {
	if m.table.SelectedRow() == nil {
		return nil
	}
	return m.navigator.ToCGroupTopicsPage(*m.SelectedCGroup())
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	// drop the messages of a listing that has been replaced by a newer one
	switch msg := msg.(type) {
	case kadmin.ConsumerGroupListingStartedMsg:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the listing completes, its result is dropped below
			return msg.AwaitCompletion
		}
	case kadmin.ConsumerGroupsListedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case kadmin.ConsumerGroupListingErrorMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, cmdbar.ActionDelete):
			if !m.tcb.IsFocussed() && m.table.SelectedRow() != nil {
				m.confirmDelete(*m.SelectedCGroup())
				return nil
			}
		case keymap.Matches(msg, actionView):
			// only accept enter when the table is focussed
			if !m.tcb.IsFocussed() {
				return m.viewSelected()
			}
		case keymap.Matches(msg, actionLag):
			// typed into the search otherwise
			if !m.tcb.IsFocussed() && m.table.SelectedRow() != nil {
				return m.navigator.ToCGroupLagPage(*m.SelectedCGroup(), "")
			}
		case keymap.Matches(msg, actionRefresh):
			m.groups = nil
			m.state = stateRefreshing
			return m.listCGroups()
		}
	case ktable.RowActivatedMsg:
		return m.viewSelected()
	case kadmin.ConsumerGroupListingStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case kadmin.CGroupDeletionStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case kadmin.ConsumerGroupsListedMsg:
		m.state = stateLoaded
		m.groups = msg.ConsumerGroups
		m.tcb.ResetSearch()
	case kadmin.ConsumerGroupListingErrorMsg:
		// the error is shown by the notifier; stop loading so the
		// spinner isn't restarted when the page regains focus
		m.state = stateLoaded
	case kadmin.CGroupDeletedMsg:
		for i, group := range m.groups {
			if group.Name == msg.GroupName {
				m.groups = slices.Delete(m.groups, i, i+1)
				break
			}
		}
	}

	var cmd tea.Cmd

	msg, cmd = m.tcb.Update(msg)
	m.tableFocussed = !m.tcb.IsFocussed()
	cmds = append(cmds, cmd)

	m.rows = m.createRows()

	// make sure table navigation is off when the cmdbar is focussed
	if !m.tcb.IsFocussed() {
		cmd := ktable.Update(&m.table, msg)
		cmds = append(cmds, cmd)
	}

	if m.tcb.HasSearchedAtLeastOneChar() {
		m.goToTop = true
	}

	return tea.Batch(cmds...)
}

// listCGroups starts a new listing, replacing the one the page waits for.
// The listing is tagged here, a Cmd runs on its own goroutine.
func (m *Model) listCGroups() tea.Cmd {
	id := m.req.Start()
	lister := m.lister
	return func() tea.Msg {
		msg := lister.ListCGroups()
		if started, ok := msg.(kadmin.ConsumerGroupListingStartedMsg); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}

func (m *Model) columnTitle(title string) string {
	if m.sort.Label == title {
		return lipgloss.NewStyle().
			Foreground(styles.Current.Primary).
			Bold(true).
			Render(m.sort.Direction.String()) + " " + title
	}
	return title
}

func (m *Model) createRows() []table.Row {
	var rows []table.Row
	for _, group := range m.groups {
		if m.tcb.GetSearchTerm() != "" {
			if strings.Contains(strings.ToLower(group.Name), strings.ToLower(m.tcb.GetSearchTerm())) {
				rows = m.appendGroupToRows(rows, group)
			}
		} else {
			rows = m.appendGroupToRows(rows, group)
		}
	}

	sort.SliceStable(rows, func(i, j int) bool {
		switch m.sort.Label {
		case "Consumer Group":
			if m.sort.Direction == cmdbar.Asc {
				return rows[i][0] < rows[j][0]
			}
			return rows[i][0] > rows[j][0]
		case "Members":
			partitionI, _ := strconv.Atoi(rows[i][1])
			partitionJ, _ := strconv.Atoi(rows[j][1])
			if m.sort.Direction == cmdbar.Asc {
				return partitionI < partitionJ
			}
			return partitionI > partitionJ
		default:
			panic(fmt.Sprintf("unexpected sort label: %s", m.sort.Label))
		}
	})
	return rows
}

func (m *Model) appendGroupToRows(rows []table.Row, group *kadmin.ConsumerGroup) []table.Row {
	name := group.Name
	if m.monitored(group.Name) {
		name += monitoredMarker
	}
	rows = append(
		rows,
		table.Row{
			name,
			strconv.Itoa(len(group.Members)),
			cmp.Or(group.State, "Unknown"),
		},
	)
	return rows
}

func (m *Model) SelectedCGroup() *string {
	selectedRow := m.table.SelectedRow()
	var selectedTopic string
	if selectedRow != nil {
		selectedTopic = strings.TrimSuffix(selectedRow[0], monitoredMarker)
	}
	return &selectedTopic
}

func (m *Model) confirmDelete(group string) {
	m.confirm.Open(
		"Delete Consumer Group",
		group+lipgloss.NewStyle().
			Foreground(styles.Current.Accent).
			Bold(true).
			Render(" will be deleted permanently"),
		func() tea.Msg { return m.deleter.DeleteCGroup(group) },
	)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.confirm.IsOpen() {
		return m.confirm.Shortcuts()
	}
	if m.tcb.IsFocussed() {
		shortCuts := m.tcb.Shortcuts()
		if shortCuts != nil {
			return shortCuts
		}
	}
	return []statusbar.Shortcut{
		{"Search", cmdbar.SearchHint()},
		{"View", keymap.Hint(actionView)},
		{"Delete", cmdbar.DeleteHint()},
		{"Sort", cmdbar.SortHint()},
		{"Refresh", keymap.Hint(actionRefresh)},
		{"Lag Chart", keymap.Hint(actionLag)},
	}
}

func (m *Model) Title() string {
	return "Consumer Groups"
}

func New(
	lister kadmin.CGroupLister,
	deleter kadmin.CGroupDeleter,
	navigator tabs.CGroupsTabNavigator,
	opts ...Option,
) (*Model, tea.Cmd) {
	m := &Model{}
	m.lister = lister
	m.navigator = navigator
	m.monitored = func(string) bool { return false }
	for _, opt := range opts {
		opt(m)
	}

	// Use ktable.NewDefaultTable() instead of direct initialization
	t := ktable.NewDefaultTable()
	m.table = t

	notifierCmdBar := cmdbar.NewNotifierCmdBar("cgroups-page")

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.ConsumerGroupListingStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Loading Consumer Groups")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg ui.RegainedFocusMsg,
			model *notifier.Model,
		) (bool, tea.Cmd) {
			if m.state == stateRefreshing || m.state == stateLoading {
				cmd := model.SpinWithLoadingMsg("Loading Consumer Groups")
				return true, cmd
			}
			if model.State == notifier.Err {
				return true, nil
			}
			return false, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.ConsumerGroupsListedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.Idle()
			return false, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.CGroupDeletionStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Deleting Consumer Group")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.CGroupDeletedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.Idle()
			return false, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.CGroupDeletionErrMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.ShowErrorMsg("Failed to delete group", msg.Err)
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.ConsumerGroupListingErrorMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.ShowErrorMsg("Failed to load consumer groups", msg.Err)
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg tabs.LagMonitorRefusedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowErrorMsg("Unable to monitor the lag", msg.Err)
			return true, m.AutoHideCmd("cgroups-page")
		},
	)

	sortByBar := cmdbar.NewSortByCmdBar(
		[]cmdbar.SortLabel{
			{
				Label:     "Consumer Group",
				Direction: cmdbar.Asc,
			},
			{
				Label:     "Members",
				Direction: cmdbar.Desc,
			},
		},
		cmdbar.WithSortSelectedCallback(func(label cmdbar.SortLabel) {
			m.sort = label
		}),
	)

	m.confirm = confirm.New()
	m.deleter = deleter
	m.tcb = cmdbar.NewTableCmdsBar(
		cmdbar.NewSearchCmdBar("Search Consumer Group"),
		notifierCmdBar,
		sortByBar,
	)
	m.border = border.New(
		border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			return border.KeyValueTitle(
				"Total Consumer Groups",
				fmt.Sprintf(" %d/%d", len(m.rows), len(m.groups)),
				m.tableFocussed,
			)
		}))
	m.sort = sortByBar.SortedBy()
	m.state = stateLoading
	return m, m.listCGroups()
}
