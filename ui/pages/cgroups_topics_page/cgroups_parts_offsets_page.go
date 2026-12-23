package cgroups_topics_page

import (
	"fmt"
	"github.com/jonas-grgt/ktea/async"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/cmdbar"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"

	"charm.land/log/v2"
	"github.com/charmbracelet/x/ansi"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	lg "charm.land/lipgloss/v2"
	"github.com/dustin/go-humanize"
)

var (
	actionBack        = keymap.Define("cgroup_offsets.back", "cgroup_offsets", "esc")
	actionRefresh     = keymap.Define("cgroup_offsets.refresh", "cgroup_offsets", "f5")
	actionSwitchTable = keymap.Define("cgroup_offsets.switch_table", "cgroup_offsets", "tab")
	actionReset       = keymap.Define("cgroup_offsets.reset", "cgroup_offsets", "ctrl+r")
	actionTopicLag    = keymap.Define("cgroup_offsets.topic_lag", "cgroup_offsets", "w")
	actionGroupLag    = keymap.Define("cgroup_offsets.group_lag", "cgroup_offsets", "W")
)

// monitoredMarker follows the name of a topic whose lag is monitored.
const monitoredMarker = " ◉"

type tableFocus int

type state int

const (
	na          string     = "N/A"
	topicFocus  tableFocus = 0
	offsetFocus tableFocus = 1

	stateNoOffsets      state = 0
	stateOffsetsLoading state = 1
	stateOffsetsLoaded  state = 2
	stateOffsetsFailed  state = 3
)

type Model struct {
	lister kadmin.OffsetLister
	// req is the listing the page waits for. The results of older listings,
	// also those of the page of another group, are dropped.
	req               async.Tracker
	tableFocus        tableFocus
	topicsTable       table.Model
	offsetsTable      table.Model
	totalTable        table.Model
	offsetsBorder     *border.Model
	topicsBorder      *border.Model
	topicsRows        []table.Row
	offsetRows        []table.Row
	totalLag          int64
	groupName         string
	topicByPartOffset map[string][]partOffset
	cmdBar            *CGroupCmdbar[string]
	offsets           []kadmin.TopicPartitionOffset
	state             state
	navigator         tabs.CGroupsTabNavigator
	// group is the state of the group, the zero value until it is listed
	group kadmin.GroupDescription
	// monitored reports whether the lag of a topic of the group is monitored
	monitored func(topic string) bool
}

type Option func(*Model)

// WithMonitoredTopic marks the topics whose lag is monitored.
func WithMonitoredTopic(monitored func(topic string) bool) Option {
	return func(m *Model) {
		m.monitored = monitored
	}
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {

	if m.state == stateNoOffsets {
		header := m.groupView(ktx, renderer)
		return ui.JoinVertical(lg.Left, header, styles.
			CenterText(ktx.WindowWidth, ktx.AvailableHeight).
			Render("👀 No Committed Offsets Found"))
	}

	cmdBarView := m.cmdBar.View(ktx, renderer)
	header := m.groupView(ktx, renderer)

	halfWidth := int(float64(ktx.WindowWidth / 2))
	m.topicsTable.SetHeight(ktx.AvailableTableHeight())
	m.topicsTable.SetWidth(int(float64(halfWidth)))
	m.topicsTable.SetColumns([]table.Column{
		{Title: "Topic Name", Width: int(float64(halfWidth - 2))},
	})
	m.topicsTable.SetRows(m.topicsRows)
	// highlight the topic the partitions are shown of, the cursor is lost while there are no rows
	if m.topicsTable.Cursor() < 0 && len(m.topicsRows) > 0 {
		m.topicsTable.GotoTop()
	}

	partitionColumnWidth := int(float64(halfWidth-4) * 0.22)
	offsetColumnWidth := int(float64(halfWidth-4) * 0.24)
	hwmColumnWidth := int(float64(halfWidth-4) * 0.24)
	lagColumnWidth := int(float64(halfWidth-4) * 0.22)

	m.offsetsTable.SetHeight(ktx.AvailableTableHeight())
	m.offsetsTable.SetColumns([]table.Column{
		{Title: "Partition", Width: partitionColumnWidth},
		{Title: "Offset", Width: offsetColumnWidth},
		{Title: "High Watermark", Width: hwmColumnWidth},
		{Title: "Lag", Width: lagColumnWidth},
	})
	m.offsetsTable.SetRows(m.offsetRows)
	m.offsetsTable.SetWidth(ktable.RowWidth(m.offsetsTable.Columns()))

	topicTableStyle := styles.Table.Blur
	offsetTableStyle := styles.Table.Blur
	if m.tableFocus == topicFocus {
		topicTableStyle = styles.Table.Focus
		offsetTableStyle = styles.Table.Blur
	}

	topicsView := m.topicsBorder.View(
		renderer.RenderWithStyle(ktable.View(&m.topicsTable), topicTableStyle),
	)
	offsetsView := m.offsetsBorder.View(
		renderer.RenderWithStyle(ktable.View(&m.offsetsTable), offsetTableStyle),
	)

	return ui.JoinVertical(lg.Left,
		cmdBarView,
		header,
		lg.JoinHorizontal(
			lg.Top,
			[]string{
				topicsView,
				offsetsView,
			}...,
		),
	)
}

// groupView is the line with the state of the group and whether it has members.
func (m *Model) groupView(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var line string
	switch {
	case m.group.Err != nil:
		line = "Group state unknown: " + strings.ReplaceAll(m.group.Err.Error(), "\n", " ")
	case m.group.State == "":
		return ""
	default:
		line = fmt.Sprintf("Group state: %s · Members: %d", m.group.State, len(m.group.Members))
	}
	line = ansi.Truncate(line, max(ktx.WindowWidth-2, 0), "…")
	return renderer.Render(" " + styles.FG(styles.Current.Accent).Render(line))
}

type partOffset struct {
	partition string
	offset    int64
	hwm       int64
	lag       int64
}

func (partOffset *partOffset) getHwmValue() string {
	if partOffset.hwm == kadmin.ErrorValue {
		return na
	} else {
		return humanize.Comma(partOffset.hwm)
	}
}

func (partOffset *partOffset) getLagValue() string {
	if partOffset.lag == kadmin.ErrorValue {
		return na
	} else {
		return humanize.Comma(partOffset.lag)
	}
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {

	log.Debug("Received Update", "msg", reflect.TypeOf(msg))

	// drop the messages of a listing this page no longer waits for
	switch msg := msg.(type) {
	case kadmin.OffsetListingStartedMsg:
		if m.req.Stale(msg.ReqID) {
			// still awaited, so the listing completes, its result is dropped below
			return msg.AwaitCompletion
		}
	case kadmin.OffsetListedMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	case kadmin.OffsetListingErrorMsg:
		if m.req.Stale(msg.ReqID) {
			return nil
		}
	}

	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case keymap.Matches(msg, actionBack):
			// only accept when the table is focussed
			if !m.cmdBar.IsFocussed() {
				return m.navigator.ToCGroupsPage()
			}
		case keymap.Matches(msg, actionReset):
			if !m.cmdBar.IsFocussed() {
				return m.navigator.ToCGroupResetPage(m.groupName, m.highlightedTopic())
			}
		case keymap.Matches(msg, actionTopicLag):
			// typed into the search otherwise
			if !m.cmdBar.IsFocussed() {
				if topic := m.highlightedTopic(); topic != "" {
					return m.navigator.ToCGroupLagPage(m.groupName, topic)
				}
			}
		case keymap.Matches(msg, actionGroupLag):
			if !m.cmdBar.IsFocussed() {
				return m.navigator.ToCGroupLagPage(m.groupName, "")
			}
		case keymap.Matches(msg, actionRefresh):
			m.state = stateOffsetsLoading
			return m.listOffsets()
		case keymap.Matches(msg, actionSwitchTable):
			// only accept when the table is focussed
			if !m.cmdBar.IsFocussed() {
				if m.tableFocus == topicFocus {
					m.tableFocus = offsetFocus
				} else {
					m.tableFocus = topicFocus
				}
			}
		}
	case kadmin.OffsetListingStartedMsg:
		cmds = append(cmds, msg.AwaitCompletion)
	case kadmin.OffsetListedMsg:
		m.group = msg.Group
		if msg.Offsets == nil {
			m.state = stateNoOffsets
		} else {
			m.state = stateOffsetsLoaded
			m.offsets = msg.Offsets
		}
	case kadmin.OffsetListingErrorMsg:
		// the error is shown by the notifier
		m.state = stateOffsetsFailed
	}

	var cmd tea.Cmd
	msg, cmd = m.cmdBar.Update(msg)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}

	// make sure table navigation is off when the cmdbar is focussed
	if !m.cmdBar.IsFocussed() {
		if m.tableFocus == topicFocus {
			cmd = ktable.Update(&m.topicsTable, msg)
			m.offsetsTable.GotoTop()
		} else {
			cmd = ktable.Update(&m.offsetsTable, msg)
			m.totalTable.Update(msg)
		}
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	// recreate offset rows after topic table has been updated
	m.recreateTopicRows()
	m.recreateOffsetRows()

	return tea.Batch(cmds...)
}

// listOffsets starts a new listing, replacing the one the page waits for.
// The listing is tagged here, a Cmd runs on its own goroutine.
func (m *Model) listOffsets() tea.Cmd {
	id := m.req.Start()
	lister := m.lister
	group := m.groupName
	return func() tea.Msg {
		msg := lister.ListOffsets(group)
		if started, ok := msg.(kadmin.OffsetListingStartedMsg); ok {
			started.ReqID = id
			return started
		}
		return msg
	}
}

func (m *Model) recreateOffsetRows() {
	// if topics aren't listed yet
	if m.topicsRows == nil {
		return
	}

	selectedTopic := m.selectedRow()
	if selectedTopic == "" {
		// the search matches no topic
		m.offsetRows, m.totalLag = []table.Row{}, 0
	} else {
		totalLag := int64(0)
		m.offsetRows = []table.Row{}
		for _, partOffset := range m.topicByPartOffset[selectedTopic] {
			totalLag += int64(partOffset.lag)
			m.offsetRows = append(m.offsetRows, table.Row{
				partOffset.partition,
				humanize.Comma(partOffset.offset),
				partOffset.getHwmValue(),
				partOffset.getLagValue(),
			})
		}
		m.totalLag = totalLag
		sort.SliceStable(m.offsetRows, func(i, j int) bool {
			a, _ := strconv.Atoi(m.offsetRows[i][0])
			b, _ := strconv.Atoi(m.offsetRows[j][0])
			return a < b
		})
	}
}

func (m *Model) recreateTopicRows() {
	if len(m.offsets) == 0 {
		return
	}

	var topics []string
	m.topicByPartOffset = make(map[string][]partOffset)
	for _, offset := range m.offsets {
		if m.cmdBar.GetSearchTerm() != "" {
			if !strings.Contains(offset.Topic, m.cmdBar.GetSearchTerm()) {
				continue
			}
		}
		if !slices.Contains(topics, offset.Topic) {
			topics = append(topics, offset.Topic)
		}
		partOffset := partOffset{
			partition: strconv.FormatInt(int64(offset.Partition), 10),
			offset:    offset.Offset,
			hwm:       offset.HighWaterMark,
			lag:       offset.Lag,
		}
		m.topicByPartOffset[offset.Topic] = append(m.topicByPartOffset[offset.Topic], partOffset)
	}
	m.topicsRows = []table.Row{}
	for _, topic := range topics {
		if m.monitored(topic) {
			topic += monitoredMarker
		}
		m.topicsRows = append(m.topicsRows, table.Row{topic})
	}
	sort.SliceStable(m.topicsRows, func(i, j int) bool {
		return m.topicsRows[i][0] < m.topicsRows[j][0]
	})
}

func (m *Model) selectedRow() string {
	row := m.topicsTable.SelectedRow()
	if row != nil {
		return strings.TrimSuffix(row[0], monitoredMarker)
	}
	if len(m.topicsRows) == 0 {
		return ""
	}
	return strings.TrimSuffix(m.topicsRows[0][0], monitoredMarker)
}

// highlightedTopic is the topic under the cursor, "" when no topic is shown.
func (m *Model) highlightedTopic() string {
	if len(m.topicsRows) == 0 {
		return ""
	}
	// the table can still hold the rows from before a search
	topic := m.selectedRow()
	if !slices.ContainsFunc(m.topicsRows, func(row table.Row) bool { return strings.TrimSuffix(row[0], monitoredMarker) == topic }) {
		return strings.TrimSuffix(m.topicsRows[0][0], monitoredMarker)
	}
	return topic
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	return []statusbar.Shortcut{
		{Name: "Go Back", Keybinding: keymap.Hint(actionBack)},
		{Name: "Search", Keybinding: keymap.Hint(actionSearch)},
		{Name: "Refresh", Keybinding: keymap.Hint(actionRefresh)},
		{Name: "Reset Offsets", Keybinding: keymap.Hint(actionReset)},
		{Name: "Topic Lag Chart", Keybinding: keymap.Hint(actionTopicLag)},
		{Name: "Group Lag Chart", Keybinding: keymap.Hint(actionGroupLag)},
	}
}

func (m *Model) Title() string {
	return "Consumer Groups / " + m.groupName
}

func New(lister kadmin.OffsetLister, group string, navigator tabs.CGroupsTabNavigator, opts ...Option) (*Model, tea.Cmd) {
	tt := ktable.NewTable(
		table.WithFocused(true),
		table.WithStyles(styles.Table.Styles),
	)
	ot := ktable.NewTable(
		table.WithFocused(true),
		table.WithStyles(styles.Table.Styles),
	)

	notifierCmdBar := cmdbar.NewNotifierCmdBar("cgroup")

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.OffsetListingStartedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			cmd := m.SpinWithLoadingMsg("Loading Offsets")
			return true, cmd
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.OffsetListedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.Idle()
			return false, m.AutoHideCmd("cgroup")
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg tabs.LagMonitorRefusedMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowErrorMsg("Unable to monitor the lag", msg.Err)
			return true, m.AutoHideCmd("cgroup")
		},
	)

	cmdbar.BindNotificationHandler(
		notifierCmdBar,
		func(
			msg kadmin.OffsetListingErrorMsg,
			m *notifier.Model,
		) (bool, tea.Cmd) {
			m.ShowErrorMsg("Error listing offsets", msg.Err)
			return true, nil
		},
	)

	model := Model{
		lister: lister,
		cmdBar: NewCGroupCmdbar[string](
			cmdbar.NewSearchCmdBar("Search groups by name"),
			notifierCmdBar,
		),
		tableFocus:   topicFocus,
		groupName:    group,
		topicsTable:  tt,
		offsetsTable: ot,
		state:        stateOffsetsLoading,
		navigator:    navigator,
		monitored:    func(string) bool { return false },
	}
	for _, opt := range opts {
		opt(&model)
	}
	model.topicsBorder = border.New(
		border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			return border.KeyValueTitle("Total Topics", fmt.Sprintf(" %d", len(model.topicsRows)), true)
		}))
	model.offsetsBorder = border.New(border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			return border.KeyValueTitle("Total Lag", fmt.Sprintf(" %d", model.totalLag), false)
		}))
	return &model, model.listOffsets()
}
