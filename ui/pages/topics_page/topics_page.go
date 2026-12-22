package topics_page

import (
	"context"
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

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/log/v2"
)

const name = "topics-page"

var (
	actionConsumeQuick   = keymap.Define("topics.consume_quick", "topics", "enter")
	actionConsumeSearch  = keymap.Define("topics.consume_search", "topics", "ctrl+f")
	actionConsumeLive    = keymap.Define("topics.consume_live", "topics", "L")
	actionCreate         = keymap.Define("topics.create", "topics", "ctrl+n")
	actionConfigs        = keymap.Define("topics.configs", "topics", "ctrl+o")
	actionProduce        = keymap.Define("topics.produce", "topics", "ctrl+p")
	actionToggleInternal = keymap.Define("topics.toggle_internal", "topics", "f4")
	actionRefresh        = keymap.Define("topics.refresh", "topics", "f5")
)

type state int

const (
	stateRefreshing state = iota
	stateLoading
	stateLoaded
)

type Model struct {
	topics                    []kadmin.ListedTopic
	table                     table.Model
	border                    *border.Model
	tcb                       *cmdbar.TableCmdsBar
	confirm                   *confirm.Model
	deleter                   kadmin.TopicDeleter
	rows                      []table.Row
	lister                    kadmin.TopicLister
	// req is the listing the page waits for, the results of older listings are dropped
	req async.Tracker
	ctx                       context.Context
	tableFocussed             bool
	state                     state
	sortByCmdBar              *cmdbar.SortByCmdBar
	goToTop                   bool
	navigator                 tabs.TopicsTabNavigator
	hiddenInternalTopicsCount int
	showInternalTopics        bool
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string
	cmdBarView := m.tcb.View(ktx, renderer)
	views = append(views, cmdBarView)

	available := ktx.WindowWidth
	nameCol := int(float64(available) * 0.6)
	partCol := int(float64(available) * 0.1)
	repCol := int(float64(available) * 0.1)
	cleanCol := available - nameCol - partCol - repCol - 10
	m.table.SetColumns([]table.Column{
		{m.sortByCmdBar.PrefixSortIcon("Name"), nameCol},
		{m.sortByCmdBar.PrefixSortIcon("Partitions"), partCol},
		{m.sortByCmdBar.PrefixSortIcon("Replicas"), repCol},
		{m.sortByCmdBar.PrefixSortIcon("Cleanup"), cleanCol},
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

// consumeSelected reads the selected topic, when the table is focussed.
func (m *Model) consumeSelected() tea.Cmd {
	if m.tcb.IsFocussed() || m.SelectedTopic() == nil {
		return nil
	}
	return m.navigator.ToConsumePage(tabs.ConsumePageDetails{
		Topic:       m.SelectedTopic(),
		ReadDetails: kadmin.NewDefaultReadDetails(m.SelectedTopic()),
	})
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	// drop the messages of a listing that has been replaced by a newer one
	switch msg := msg.(type) {
	case kadmin.TopicListingStartedMsg:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the listing completes, its result is dropped below
			return msg.AwaitTopicListCompletion
		}
	case kadmin.TopicsListedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case kadmin.TopicListedErrorMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	}

	if cmd, ok := m.confirm.Intercept(msg); ok {
		return cmd
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, cmdbar.ActionDelete):
			if !m.tcb.IsFocussed() && m.SelectedTopicName() != nil {
				m.confirmDelete(*m.SelectedTopicName())
				return nil
			}
		case keymap.Matches(msg, actionCreate):
			return m.navigator.ToCreateTopicPage()
		case keymap.Matches(msg, actionConfigs):
			topic := m.SelectedTopic()
			if topic == nil {
				return nil
			}
			return m.navigator.ToTopicConfigPage(topic.Name)
		case keymap.Matches(msg, actionProduce):
			if m.SelectedTopic() == nil {
				return nil
			}
			return m.navigator.ToPublishPage(m.SelectedTopic())
		case keymap.Matches(msg, actionRefresh):
			m.topics = nil
			m.state = stateRefreshing
			return m.listTopics()
		case keymap.Matches(msg, actionToggleInternal):
			m.showInternalTopics = !m.showInternalTopics
			m.rows = m.createRows()
			return nil
		case keymap.Matches(msg, actionConsumeLive):
			if m.SelectedTopic() == nil {
				return nil
			}
			topic := m.SelectedTopic()
			return m.navigator.ToConsumePage(tabs.ConsumePageDetails{
				Topic: topic,
				ReadDetails: kadmin.ReadDetails{
					TopicName:       topic.Name,
					PartitionToRead: topic.Partitions(),
					StartPoint:      kadmin.Live,
					Limit:           kadmin.DefaultLimit,
				},
			})
		case keymap.Matches(msg, actionConsumeSearch):
			// only accept enter when the table is focussed
			if !m.tcb.IsFocussed() {
				if m.SelectedTopic() != nil {
					return m.navigator.ToConsumePage(tabs.ConsumePageDetails{
						Topic:       m.SelectedTopic(),
						ReadDetails: kadmin.NewDefaultReadDetails(m.SelectedTopic()),
						OpenSearch:  true,
					})
				}
			}
		case keymap.Matches(msg, actionConsumeQuick):
			// enter also confirms the cmdbar when it is focussed
			if cmd := m.consumeSelected(); cmd != nil {
				return cmd
			}
		}
	case ktable.RowActivatedMsg:
		return m.consumeSelected()
	case spinner.TickMsg:
		_, c := m.tcb.Update(msg)
		if c != nil {
			cmds = append(cmds, c)
		}
	case kadmin.TopicDeletionStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case kadmin.TopicListingStartedMsg:
		cmds = append(cmds, msg.AwaitTopicListCompletion)
	case kadmin.TopicsListedMsg:
		m.tcb.ResetSearch()
		m.topics = msg.Topics
		m.goToTop = true
		m.state = stateLoaded
	case kadmin.TopicListedErrorMsg:
		// the error is shown by the notifier; stop loading so the
		// spinner isn't restarted when the page regains focus
		m.state = stateLoaded
	case kadmin.TopicDeletedMsg:
		m.topics = slices.DeleteFunc(
			m.topics,
			func(t kadmin.ListedTopic) bool { return msg.TopicName == t.Name },
		)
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

func (m *Model) createRows() []table.Row {
	m.hiddenInternalTopicsCount = 0
	var rows []table.Row
	for _, topic := range m.topics {
		if !m.showInternalTopics && strings.HasPrefix(topic.Name, "_") {
			m.hiddenInternalTopicsCount += 1
			continue
		}
		if m.tcb.GetSearchTerm() != "" {
			if strings.Contains(strings.ToLower(topic.Name), strings.ToLower(m.tcb.GetSearchTerm())) {
				rows = append(
					rows,
					table.Row{
						topic.Name,
						strconv.Itoa(topic.PartitionCount),
						strconv.Itoa(topic.Replicas),
						topic.Cleanup,
					},
				)
			}
		} else {
			rows = append(
				rows,
				table.Row{
					topic.Name,
					strconv.Itoa(topic.PartitionCount),
					strconv.Itoa(topic.Replicas),
					topic.Cleanup,
				},
			)
		}
	}

	sort.SliceStable(rows, func(i, j int) bool {
		switch m.sortByCmdBar.SortedBy().Label {
		case "Name":
			if m.sortByCmdBar.SortedBy().Direction == cmdbar.Asc {
				return rows[i][0] < rows[j][0]
			}
			return rows[i][0] > rows[j][0]
		case "Partitions":
			partitionI, _ := strconv.Atoi(rows[i][1])
			partitionJ, _ := strconv.Atoi(rows[j][1])
			if m.sortByCmdBar.SortedBy().Direction == cmdbar.Asc {
				return partitionI < partitionJ
			}
			return partitionI > partitionJ
		case "Replicas":
			replicasI, _ := strconv.Atoi(rows[i][2])
			replicasJ, _ := strconv.Atoi(rows[j][2])
			if m.sortByCmdBar.SortedBy().Direction == cmdbar.Asc {
				return replicasI < replicasJ
			}
			return replicasI > replicasJ
		case "Cleanup":
			if m.sortByCmdBar.SortedBy().Direction == cmdbar.Asc {
				return rows[i][3] < rows[j][3]
			}
			return rows[i][3] > rows[j][3]
		default:
			panic(fmt.Sprintf("unexpected sort label: %s", m.sortByCmdBar.SortedBy().Label))
		}
	})
	return rows
}

func (m *Model) SelectedTopic() *kadmin.ListedTopic {
	selectedTopic := m.SelectedTopicName()
	for _, t := range m.topics {
		if selectedTopic != nil && t.Name == *selectedTopic {
			return &t
		}
	}
	return nil
}

func (m *Model) SelectedTopicName() *string {
	selectedRow := m.table.SelectedRow()
	if selectedRow != nil {
		return &selectedRow[0]
	}
	return nil
}

func (m *Model) Title() string {
	return "Topics"
}

func (m *Model) confirmDelete(topic string) {
	m.confirm.Open(
		"Delete Topic",
		topic+lipgloss.NewStyle().
			Foreground(styles.Current.Accent).
			Bold(true).
			Render(" will be deleted permanently"),
		func() tea.Msg { return m.deleter.DeleteTopic(topic) },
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
		{"Quick Consume", keymap.Hint(actionConsumeQuick)},
		{"Advanced Search", keymap.Hint(actionConsumeSearch)},
		{"Live Consume", keymap.Hint(actionConsumeLive)},
		{"Search", cmdbar.SearchHint()},
		{"Produce", keymap.Hint(actionProduce)},
		{"Create", keymap.Hint(actionCreate)},
		{"Configs", keymap.Hint(actionConfigs)},
		{"Delete", cmdbar.DeleteHint()},
		{"Sort", cmdbar.SortHint()},
		{"Toggle Internal Topics", keymap.Hint(actionToggleInternal)},
		{"Refresh", keymap.Hint(actionRefresh)},
	}
}

func (m *Model) Refresh() tea.Cmd {
	m.topics = nil
	return m.listTopics()
}

// listTopics starts a new listing, replacing the one the page waits for.
// The listing is tagged here, a Cmd runs on its own goroutine.
func (m *Model) listTopics() tea.Cmd {
	id := m.req.Start()
	lister := m.lister
	return func() tea.Msg {
		msg := lister.ListTopics()
		if started, ok := msg.(kadmin.TopicListingStartedMsg); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}

func New(
	ka kadmin.Kadmin,
	navigator tabs.TopicsTabNavigator,
) (*Model, tea.Cmd) {
	var m = Model{}
	m.navigator = navigator

	m.table = ktable.NewDefaultTable()

	notifierCmdBar := cmdbar.NewNotifierCmdBar(name)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.TopicListingStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Loading Topics")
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
				cmd := model.SpinWithLoadingMsg("Loading Topics")
				return true, cmd
			}
			// keep showing why the topics could not be listed
			if model.State == notifier.Err {
				return true, nil
			}
			return false, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.TopicsListedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.Idle()
			return false, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.TopicListedErrorMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowErrorMsg("Error listing Topics", msg.Err)
			return true, nil
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.TopicDeletedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowSuccessMsg("Topic Deleted")
			return true, m.AutoHideCmd(name)
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.TopicDeletionStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Deleting Topic")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.TopicDeletionErrorMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowErrorMsg("Error Deleting Topic", msg.Err)
			return true, m.AutoHideCmd(name)
		},
	)

	sortByCmdBar := cmdbar.NewSortByCmdBar(
		[]cmdbar.SortLabel{
			{
				Label:     "Name",
				Direction: cmdbar.Asc,
			},
			{
				Label:     "Partitions",
				Direction: cmdbar.Desc,
			},
			{
				Label:     "Replicas",
				Direction: cmdbar.Desc,
			},
			{
				Label:     "Cleanup",
				Direction: cmdbar.Desc,
			},
		},
	)
	m.sortByCmdBar = sortByCmdBar
	bar := cmdbar.NewSearchCmdBar("Search topics by name")
	m.confirm = confirm.New()
	m.deleter = ka
	m.tcb = cmdbar.NewTableCmdsBar(
		bar,
		notifierCmdBar,
		sortByCmdBar,
	)
	m.lister = ka
	m.state = stateLoading

	m.border = border.New(
		border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			return border.KeyValueTitle("Total Topics", fmt.Sprintf(" %d/%d", len(m.rows), len(m.topics)-m.hiddenInternalTopicsCount), m.tableFocussed)
		}))

	var cmds []tea.Cmd
	cmds = append(cmds, m.listTopics())
	return &m, tea.Batch(cmds...)
}
