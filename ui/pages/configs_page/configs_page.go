package configs_page

import (
	"fmt"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/border"
	"github.com/jonas-grgt/ktea/ui/components/statusbar"
	ktable "github.com/jonas-grgt/ktea/ui/components/table"
	"github.com/jonas-grgt/ktea/ui/tabs"
	"sort"
	"strings"

	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type Model struct {
	rows    []table.Row
	table   *table.Model
	border  *border.Model
	cmdBar  *CmdBarModel
	edit    *editModal
	updater kadmin.ConfigUpdater
	configs map[string]string
	topic   string
	err     error
}

func (m *Model) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	cmdBarView := m.cmdBar.View(ktx, renderer)

	// TODO errors should not be checked here
	//if m.err != nil {
	//	builder.WriteString(m.err.Error())
	//}
	m.table.SetColumns([]table.Column{
		{Title: "Config", Width: int(float64(ktx.WindowWidth-5) * 0.5)},
		{Title: "Value", Width: int(float64(ktx.WindowWidth-5) * 0.5)},
	})
	m.table.SetHeight(ktx.AvailableTableHeight())
	m.table.SetWidth(ktable.RowWidth(m.table.Columns()))
	m.table.SetRows(m.rows)
	m.table.Focus()

	content := ui.JoinVertical(lipgloss.Top, cmdBarView, m.border.View(ktable.View(m.table)))
	if m.edit != nil {
		content = ui.Overlay(content, m.edit.View(ktx.WindowWidth), ktx.WindowWidth, ktx.AvailableHeight)
	}
	return content
}

// openEdit opens the edit modal of the selected config.
func (m *Model) openEdit() {
	if row := m.table.SelectedRow(); row != nil {
		m.edit = newEditModal(m.topic, row[0], row[1])
	}
}

func (m *Model) Update(msg tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		// the edit modal captures all key presses while open
		if m.edit != nil {
			return m.edit.Update(msg, m.updater)
		}
		if m.cmdBar.IsLoading() {
			return nil
		}
		if keymap.Matches(msg, actionEdit) && !m.cmdBar.IsFocused() {
			m.openEdit()
			return nil
		}
		um, c := m.cmdBar.Update(msg)
		if c != nil {
			cmds = append(cmds, c)
		}
		if um != nil {
			if c := ktable.Update(m.table, um); c != nil {
				cmds = append(cmds, c)
			}
		}
	case tea.MouseMsg:
		if m.edit != nil || m.cmdBar.IsLoading() || m.cmdBar.IsFocused() {
			return nil
		}
		return ktable.Update(m.table, msg)
	case ktable.RowActivatedMsg:
		m.openEdit()
		return nil
	case editClosedMsg:
		m.edit = nil
		return nil
	case kadmin.UpdateTopicConfigErrorMsg:
		if m.edit != nil {
			m.edit.failed(msg.Reason)
		}
		return nil
	case kadmin.TopicConfigUpdatedMsg:
		m.edit = nil
		_, c := m.cmdBar.Update(msg)
		return c
	case kadmin.TopicConfigListingStartedMsg:
		_, cmd := m.cmdBar.Update(msg)
		return tea.Batch(cmd, msg.AwaitCompletion)
	case kadmin.TopicConfigsListedMsg:
		m.cmdBar.Update(msg)
		m.configs = msg.Configs
	default:
		_, c := m.cmdBar.Update(msg)
		return c
	}

	keys := make([]string, 0, len(m.configs))
	for k := range m.configs {
		if m.cmdBar.GetSearchTerm() != "" {
			if strings.Contains(strings.ToLower(k), strings.ToLower(m.cmdBar.GetSearchTerm())) {
				keys = append(keys, k)
			}
		} else {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var rows []table.Row
	for _, k := range keys {
		rows = append(rows, table.Row{k, m.configs[k]})
	}
	m.rows = rows

	return tea.Batch(cmds...)
}

func (m *Model) Shortcuts() []statusbar.Shortcut {
	if m.edit != nil {
		return m.edit.Shortcuts()
	}
	return []statusbar.Shortcut{
		{"Search", keymap.Hint(actionSearch)},
		{"Edit", keymap.Hint(actionEdit)},
		{"Go Back", keymap.Hint(actionBack)},
	}
}

func (m *Model) Title() string {
	return fmt.Sprintf("Topics / %s / Configuration", m.topic)
}

func New(configUpdater kadmin.ConfigUpdater, topicConfigLister kadmin.TopicConfigLister, topic string, navigator tabs.TopicsTabNavigator) (*Model, tea.Cmd) {
	m := &Model{}
	m.cmdBar = NewCmdBar(topicConfigLister, topic, navigator)
	m.updater = configUpdater
	t := ktable.NewTable(
		table.WithStyles(styles.Table.Styles),
	)
	m.table = &t
	m.topic = topic
	m.border = border.New(
		border.WithInnerPaddingTop(),
		border.WithTitleFn(func() string {
			return border.KeyValueTitle("Total Clusters", fmt.Sprintf(" %d/%d", len(m.rows), len(m.configs)), true)
		}))

	return m, func() tea.Msg { return topicConfigLister.ListConfigs(topic) }
}
