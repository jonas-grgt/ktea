package kcon_page

import (
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
	"context"
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/config"
	"github.com/jonas-grgt/ktea/kcadmin"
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
	"sort"
	"strings"
	"time"
)

var (
	actionBack    = keymap.Define("kcon.back", "kcon", "esc")
	actionRefresh = keymap.Define("kcon.refresh", "kcon", "f5")
	actionPause   = keymap.Define("kcon.pause", "kcon", "P")
	actionResume  = keymap.Define("kcon.resume", "kcon", "R")
	actionStop    = keymap.Define("kcon.stop", "kcon", "S")
	actionToggle  = keymap.Define("kcon.toggle", "kcon", "enter")
	actionRestart = keymap.Define("kcon.restart", "kcon", "ctrl+r")
	actionConfig  = keymap.Define("kcon.config", "kcon", "ctrl+o")
	actionEdit    = keymap.Define("kcon.edit", "kcon", "e")
	actionOffsets = keymap.Define("kcon.offsets", "kcon", "o")
	actionCreate  = keymap.Define("kcon.create", "kcon", "ctrl+n")
	actionClone   = keymap.Define("kcon.clone", "kcon", "C")
)

type Model struct {
	border     *border.Model
	cmdBar     *cmdbar.TableCmdsBar
	confirm    *confirm.Model
	table      *table.Model
	stsSpinner *spinner.Model
	sort       cmdbar.SortLabel

	connectors *kcadmin.Connectors
	rows       []treeRow
	// shown are the rows in the table since the last render
	shown []treeRow
	// unfolded are the connectors and tasks whose details are shown, kept over a refresh
	unfolded map[node]bool
	// nameWidth is the width of the name column, stack traces are wrapped to it
	nameWidth int

	sortByCmdBar *cmdbar.SortByCmdBar

	kca       kcadmin.Admin
	navigator tabs.KConTabNavigator

	connectorName string
	state
	// changing is the connector or task being paused, resumed or restarted, nil when there is none
	changing             *node
	connectorChangeState string

	// req is the connector listing the page waits for, the results of older
	// listings, also those of the page of another Connect cluster, are dropped
	req async.Tracker
	// stateReq is the wait for a paused or resumed connector the page waits for
	stateReq async.Tracker
	// ctx ends the wait for a connector state when the page is left
	ctx    context.Context
	cancel context.CancelFunc
}

type state int

type LoadPage func(c config.KafkaConnectConfig) tea.Cmd

const (
	loading state = iota
	loaded
	errored
)

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	cmdBarView := m.cmdBar.View(ktx, renderer)

	available := ktx.WindowWidth - 8
	nameCol := int(float64(available) * 0.7)
	tasksCol := int(float64(available) * 0.15)
	compCol := available - nameCol - tasksCol
	m.table.SetColumns([]table.Column{
		{m.sortByCmdBar.PrefixSortIcon("Name"), nameCol},
		{m.sortByCmdBar.PrefixSortIcon("Tasks"), tasksCol},
		{m.sortByCmdBar.PrefixSortIcon("Status"), compCol},
	})
	m.nameWidth = nameCol
	m.rows = m.createRows()
	m.showRows()
	m.table.SetWidth(ktx.WindowWidth - 2)
	m.table.SetHeight(ktx.AvailableHeight - 2)

	tableView := m.border.View(ktable.View(m.table))
	content := ui.JoinVertical(lipgloss.Top, cmdBarView, tableView)
	return m.confirm.View(content, ktx.WindowWidth, ktx.AvailableHeight)
}

type ConnectorStateAlreadyChanging struct {
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	// drop the messages of a listing or wait this page does not wait for
	switch msg := msg.(type) {
	case kcadmin.ConnectorListingStartedMsg:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the listing completes, its result is dropped below
			return msg.AwaitCompletion
		}
	case kcadmin.ConnectorsListedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case kcadmin.ConnectorListingErrMsg:
		if msg.ReqID != 0 && msg.ReqID == m.stateReq.Current() {
			// the wait for the connector state timed out
			m.stopChanging()
		} else if m.req.Stale(msg.ReqID) {
			return nil
		}
	case ConnectorStateChanged:
		if m.stateReq.Stale(msg.ReqID) {
			return nil
		}
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, cmdbar.ActionDelete):
			if !m.cmdBar.IsFocussed() && m.table.SelectedRow() != nil {
				m.confirmDelete(m.selectedConnector())
				return nil
			}
		case keymap.Matches(msg, actionBack):
			if !m.cmdBar.IsFocussed() {
				// stop waiting for a connector state, the page is not shown anymore
				m.cancel()
				return m.navigator.ToKConsPage()
			}
		case keymap.Matches(msg, actionToggle):
			if !m.cmdBar.IsFocussed() {
				m.toggleSelected()
				return nil
			}
		case keymap.Matches(msg, actionConfig):
			if name := m.selectedConnector(); name != "" && !m.cmdBar.IsFocussed() {
				return m.navigator.ToConnectorConfigPage(name, false)
			}
		case keymap.Matches(msg, actionCreate):
			if !m.cmdBar.IsFocussed() {
				return m.navigator.ToCreateConnectorPage("")
			}
		case keymap.Matches(msg, actionClone):
			if name := m.selectedConnector(); name != "" && !m.cmdBar.IsFocussed() {
				return m.navigator.ToCreateConnectorPage(name)
			}
		case keymap.Matches(msg, actionOffsets):
			if name := m.selectedConnector(); name != "" && !m.cmdBar.IsFocussed() {
				return m.navigator.ToConnectorOffsetsPage(name)
			}
		case keymap.Matches(msg, actionEdit):
			if name := m.selectedConnector(); name != "" && !m.cmdBar.IsFocussed() {
				return m.navigator.ToConnectorConfigPage(name, true)
			}
		case keymap.Matches(msg, actionRestart):
			if !m.cmdBar.IsFocussed() {
				return m.restartSelected()
			}
		case keymap.Matches(msg, actionPause):
			if m.changing == nil {
				var name = m.selectedConnector()
				log.Debug("Pausing", "connector name", name)
				m.connectorChangeState = "PAUSING"
				return func() tea.Msg {
					return m.kca.Pause(name)
				}
			} else {
				return func() tea.Msg {
					return ConnectorStateAlreadyChanging{}
				}
			}
		case keymap.Matches(msg, actionStop):
			name := m.selectedConnector()
			if name == "" || m.cmdBar.IsFocussed() {
				break
			}
			if m.changing != nil {
				return func() tea.Msg { return ConnectorStateAlreadyChanging{} }
			}
			m.connectorChangeState = "STOPPING"
			return func() tea.Msg { return m.kca.Stop(name) }
		case keymap.Matches(msg, actionResume):
			if m.changing == nil {
				var name = m.selectedConnector()
				m.connectorChangeState = "RESUMING"
				log.Debug("Resuming", "connector name", name)
				return func() tea.Msg {
					return m.kca.Resume(name)
				}
			} else {
				return func() tea.Msg {
					return ConnectorStateAlreadyChanging{}
				}
			}
		case keymap.Matches(msg, actionRefresh):
			if m.state == loading {
				log.Debug("Not refreshing connectors due to loading state")
				return nil
			}
			m.connectors = nil
			m.rows = m.createRows()
			m.state = loading
			log.Debug("Refreshing connectors")
			return m.listConnectors()
		}

	case ktable.RowActivatedMsg:
		m.toggleSelected()
		return nil

	case spinner.TickMsg:
		if m.stsSpinner != nil {
			sm, cmd := m.stsSpinner.Update(msg)
			m.stsSpinner = &sm
			cmds = append(cmds, cmd)
		}

	case kcadmin.ResumingStartedMsg:
		var name = m.selectedConnector()
		cmd := m.newSpinner(node{name, noTask})
		return tea.Batch(cmd, msg.AwaitCompletion)
	case kcadmin.ResumeRequestedMsg:
		return m.awaitConnectorState("RUNNING")

	case kcadmin.PausingStartedMsg:
		var name = m.selectedConnector()
		cmd := m.newSpinner(node{name, noTask})
		return tea.Batch(cmd, msg.AwaitCompletion)
	case kcadmin.PauseRequestedMsg:
		return m.awaitConnectorState("PAUSED")

	case kcadmin.StoppingStartedMsg:
		cmd := m.newSpinner(node{msg.Name, noTask})
		return tea.Batch(cmd, msg.AwaitCompletion)
	case kcadmin.StopRequestedMsg:
		return m.awaitConnectorState("STOPPED")

	case kcadmin.RestartStartedMsg:
		cmd := m.newSpinner(node{msg.Name, msg.Task})
		return tea.Batch(cmd, msg.AwaitCompletion)
	case kcadmin.RestartRequestedMsg:
		return m.awaitRestart(node{msg.Name, msg.Task})

	case kcadmin.PausingErrMsg, kcadmin.ResumingErrMsg, kcadmin.StoppingErrMsg, kcadmin.RestartErrMsg:
		m.stopChanging()

	case ConnectorStateChanged:
		m.stopChanging()
		m.connectors = msg.Connectors

	case kcadmin.ConnectorListingStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case kcadmin.ConnectorsListedMsg:
		m.connectors = &msg.Connectors
		m.state = loaded
	case kcadmin.ConnectorDeletionStartedMsg:
		m.state = loading
		cmds = append(cmds, msg.AwaitCompletion)
	case kcadmin.ConnectorDeletedMsg:
		m.state = loaded
		delete(*m.connectors, msg.Name)
	}

	_, cmd := m.cmdBar.Update(msg)
	m.border.Focused = !m.cmdBar.IsFocussed()
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	// make sure table navigation is off when the cmdbar is focussed
	if !m.cmdBar.IsFocussed() {
		cmd := ktable.Update(m.table, msg)
		cmds = append(cmds, cmd)
	}

	m.rows = m.createRows()

	return tea.Batch(cmds...)
}

// stopChanging ends the change in progress, so another one can be started.
func (m *Model) stopChanging() {
	m.stsSpinner = nil
	m.changing = nil
}

func (m *Model) newSpinner(n node) tea.Cmd {
	model := spinner.New()
	m.stsSpinner = &model
	m.stsSpinner.Spinner = spinner.Dot
	m.changing = &n
	return m.stsSpinner.Tick
}

type ConnectorStateChanged struct {
	Connectors *kcadmin.Connectors
	ReqID      async.ReqID
}

// Refresh lists the connectors again, those listed before are shown until then.
func (m *Model) Refresh() tea.Cmd {
	return m.listConnectors()
}

// listConnectors starts a new listing, replacing the one the page waits for.
// The listing is tagged here, a Cmd runs on its own goroutine.
func (m *Model) listConnectors() tea.Cmd {
	id := m.req.Start()
	lister := m.kca
	return func() tea.Msg {
		switch msg := lister.ListActiveConnectors().(type) {
		case kcadmin.ConnectorListingStartedMsg:
			msg.ReqID = id
			return msg
		case kcadmin.ConnectorListingErrMsg:
			msg.ReqID = id
			return msg
		default:
			return msg
		}
	}
}

// connectorStateTimeout is how long to wait for a paused or resumed connector to reach its state.
const connectorStateTimeout = 30 * time.Second

// connectorStatePollInterval is the time between listing the connectors while waiting for a state.
var connectorStatePollInterval = 500 * time.Millisecond

// awaitConnectorState returns a command waiting for the connector being changed to reach state.
// Everything the command needs is read here, a Cmd runs on its own goroutine.
func (m *Model) awaitConnectorState(state string) tea.Cmd {
	if m.changing == nil {
		// an error of another request already ended the change
		return nil
	}
	ctx := m.ctx
	id := m.stateReq.Start()
	lister := m.kca
	name := m.changing.connector
	deadline := time.Now().Add(connectorStateTimeout)
	// a stopped connector has no tasks, they are created again after it runs
	wasStopped := m.connectors != nil && (*m.connectors)[name].Status.Connector.State == "STOPPED"
	return func() tea.Msg {
		msg := waitForConnectorState(ctx, lister, name, state, deadline, id)
		changed, ok := msg.(ConnectorStateChanged)
		if !ok || !wasStopped || state != "RUNNING" {
			return msg
		}
		connectors, err := kcadmin.Follow(ctx, lister, name, kcadmin.WholeConnector, 1,
			connectorStatePollInterval, time.Now().Add(restartTimeout))
		if err == nil {
			changed.Connectors = connectors
		}
		return changed
	}
}

// waitForConnectorState lists the connectors until connector name is in state, or until the deadline.
// It stops without a result when ctx is done. Its result is tagged with id.
func waitForConnectorState(
	ctx context.Context,
	lister kcadmin.ConnectorLister,
	name string,
	state string,
	deadline time.Time,
	id async.ReqID,
) tea.Msg {
	for first := true; ; first = false {
		if !first {
			select {
			case <-ctx.Done():
			case <-time.After(connectorStatePollInterval):
			}
		}
		if ctx.Err() != nil {
			log.Debug("Stopped waiting for connector state", "connector", name, "state", state)
			return nil
		}
		if time.Now().After(deadline) {
			log.Warn("Timeout waiting for connector state", "connector", name, "state", state)
			return kcadmin.ConnectorListingErrMsg{
				Err:   fmt.Errorf("timeout waiting for connector %s to become %s", name, state),
				ReqID: id,
			}
		}

		msg := lister.ListActiveConnectors()
		startedMsg, ok := msg.(kcadmin.ConnectorListingStartedMsg)
		if !ok {
			log.Error("Expected ConnectorListingStartedMsg but got something else", "msg", msg)
			continue
		}

		completedMsg := startedMsg.AwaitCompletion()
		listedMsg, ok := completedMsg.(kcadmin.ConnectorsListedMsg)
		if !ok {
			log.Error("Expected ConnectorsListedMsg but got something else", "msg", completedMsg)
			continue
		}

		if reachedState(listedMsg.Connectors[name].Status, state) {
			return ConnectorStateChanged{
				Connectors: &listedMsg.Connectors,
				ReqID:      id,
			}
		}
	}
}

// reachedState tells whether the connector is in state and none of its tasks still has to follow it.
// Tasks are paused and resumed after their connector, failed tasks stay failed.
func reachedState(status kcadmin.ConnectorStatus, state string) bool {
	if status.Connector.State != state {
		return false
	}
	for _, t := range status.Tasks {
		if t.State != state && (t.State == "RUNNING" || t.State == "PAUSED") {
			return false
		}
	}
	return true
}

// selectedConnector is the connector of the selected row, which can be one of its tasks.
func (m *Model) selectedConnector() string {
	n, _ := m.selectedNode()
	return n.connector
}

// selectedNode is the connector or task of the selected row.
func (m *Model) selectedNode() (node, bool) {
	cursor := m.table.Cursor()
	if cursor < 0 || cursor >= len(m.shown) {
		return node{}, false
	}
	return m.shown[cursor].of, true
}

func (m *Model) confirmDelete(connector string) {
	m.confirm.Open(
		"Delete Connector",
		connector+lipgloss.NewStyle().
			Foreground(styles.Current.Accent).
			Bold(true).
			Render(" will be deleted permanently"),
		func() tea.Msg { return m.kca.DeleteConnector(connector) },
	)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.confirm.IsOpen() {
		return m.confirm.Shortcuts()
	}
	if m.cmdBar.IsFocussed() {
		shortCuts := m.cmdBar.Shortcuts()
		if shortCuts != nil {
			return shortCuts
		}
	}

	return []statusbar.Shortcut{
		{"Fold/Unfold", keymap.Hint(actionToggle)},
		{"Config", keymap.Hint(actionConfig)},
		{"Edit Config", keymap.Hint(actionEdit)},
		{"Offsets", keymap.Hint(actionOffsets)},
		{"Create", keymap.Hint(actionCreate)},
		{"Clone", keymap.Hint(actionClone)},
		{"Search", cmdbar.SearchHint()},
		{"Delete", cmdbar.DeleteHint()},
		{"Sort", cmdbar.SortHint()},
		{"Refresh", keymap.Hint(actionRefresh)},
		{"Pause", keymap.Hint(actionPause)},
		{"Resume", keymap.Hint(actionResume)},
		{"Stop", keymap.Hint(actionStop)},
		{"Restart", keymap.Hint(actionRestart)},
	}
}

func (m *Model) Title() string {
	return "Kafka Connect Clusters / " + m.connectorName
}

// connectorNames returns the names of the connectors matching the search, sorted.
func (m *Model) connectorNames() []string {
	if m.connectors == nil {
		return nil
	}
	var names []string
	term := strings.ToLower(m.cmdBar.GetSearchTerm())
	for name := range *m.connectors {
		if strings.Contains(strings.ToLower(name), term) {
			names = append(names, name)
		}
	}

	sort.Slice(names, func(i, j int) bool {
		switch m.sortByCmdBar.SortedBy().Label {
		case "Name":
			if m.sortByCmdBar.SortedBy().Direction == cmdbar.Asc {
				return names[i] < names[j]
			}
			return names[i] > names[j]
		default:
			panic(fmt.Sprintf("unexpected sort label: %s", m.sortByCmdBar.SortedBy().Label))
		}
	})
	return names
}

func (m *Model) createRows() []treeRow {
	var rows []treeRow
	for _, name := range m.connectorNames() {
		rows = append(rows, m.connectorRows(name, (*m.connectors)[name].Status)...)
	}
	return rows
}

func New(
	navigator tabs.KConTabNavigator,
	kca kcadmin.Admin,
	connectorName string,
) (*Model, tea.Cmd) {
	m := Model{}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.connectorName = connectorName
	m.navigator = navigator
	m.kca = kca
	m.state = loading
	m.unfolded = map[node]bool{}

	m.border = border.New(
		border.WithTitleFn(func() string {
			if m.connectors == nil {
				return border.Title("Loading Connectors", false)
			}
			return border.KeyValueTitle(
				"Total Connectors",
				fmt.Sprintf("%d/%d", len(m.connectorNames()), len(*m.connectors)),
				true,
			)
		}))
	m.border.Focused = false

	t := ktable.NewDefaultTable()
	m.table = &t

	sortByCmdBar := cmdbar.NewSortByCmdBar(
		[]cmdbar.SortLabel{
			{
				Label:     "Name",
				Direction: cmdbar.Asc,
			},
		},
		cmdbar.WithSortSelectedCallback(func(label cmdbar.SortLabel) {
			m.sort = label
		}),
	)
	m.sortByCmdBar = sortByCmdBar

	notifierCmdBar := cmdbar.NewNotifierCmdBar("kcons-page")
	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kcadmin.ConnectorListingStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Loading connectors")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kcadmin.ConnectorsListedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.Idle()
			return true, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kcadmin.ConnectorListingErrMsg,
			model *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := model.ShowError(fmt.Errorf("unable to reach connect cluster: %v", msg.Err))
			m.state = errored
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kcadmin.ConnectorDeletionStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Deleting Connector")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kcadmin.ConnectorDeletedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.ShowSuccessMsg("Connector deleted")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kcadmin.ConnectorDeletionErrMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.ShowError(msg.Err)
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg ui.RegainedFocusMsg,
			model *notifier.Model,
		) (bool, tea.Cmd) {
			if model.State == notifier.Spinning {
				cmd := model.SpinWithLoadingMsg("Loading connectors")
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
			msg kcadmin.PauseRequestedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.Idle()
			return true, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg ConnectorStateAlreadyChanging,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowError(fmt.Errorf("Other connector already in progress of changing state, wait until it completes."))
			return true, m.AutoHideCmd("kcons-page")
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(msg kcadmin.PausingErrMsg, m *notifier.Model) (bool, tea.Cmd) {
			return true, m.ShowErrorMsg("Unable to pause", msg.Err)
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(msg kcadmin.ResumingErrMsg, m *notifier.Model) (bool, tea.Cmd) {
			return true, m.ShowErrorMsg("Unable to resume", msg.Err)
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(msg kcadmin.StoppingErrMsg, m *notifier.Model) (bool, tea.Cmd) {
			return true, m.ShowErrorMsg("Unable to stop", msg.Err)
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(msg kcadmin.RestartErrMsg, m *notifier.Model) (bool, tea.Cmd) {
			return true, m.ShowErrorMsg("Unable to restart", msg.Err)
		},
	)

	m.confirm = confirm.New()
	m.cmdBar = cmdbar.NewTableCmdsBar(
		cmdbar.NewSearchCmdBar("Search connectors by name"),
		notifierCmdBar,
		sortByCmdBar)

	m.sort = sortByCmdBar.SortedBy()

	return &m, m.listConnectors()
}
