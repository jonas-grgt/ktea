package configs_page

import (
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/jonas-grgt/ktea/kadmin"
	"github.com/jonas-grgt/ktea/keymap"
	"github.com/jonas-grgt/ktea/kontext"
	"github.com/jonas-grgt/ktea/styles"
	"github.com/jonas-grgt/ktea/ui"
	"github.com/jonas-grgt/ktea/ui/components/notifier"
	"github.com/jonas-grgt/ktea/ui/tabs"
)

var (
	actionSearch  = keymap.Define("topic_configs.search", "topic_configs", "/")
	actionEdit    = keymap.Define("topic_configs.edit", "topic_configs", "e")
	actionBack    = keymap.Define("topic_configs.back", "topic_configs", "esc")
	actionConfirm = keymap.Define("topic_configs.confirm", "topic_configs", "enter")
)

type state int

const (
	HIDDEN           state = 0
	SEARCHING        state = 1
	SEARCHED         state = 2
	UPDATE_SUCCEEDED state = 3
	LOADING          state = 4
	LISTING_FAILED   state = 5
)

// CmdBarModel searches the configs and shows their loading and the outcome of an update.
// Editing a config happens in the editModal.
type CmdBarModel struct {
	state             state
	searchInput       *huh.Input
	notifier          *notifier.Model
	topicConfigLister kadmin.TopicConfigLister
	topic             string
	updated           bool
	navigator         tabs.TopicsTabNavigator
}

type HideBarMsg struct{}

func (m *CmdBarModel) View(ktx *kontext.ProgramKtx, renderer *ui.Renderer) string {
	var views []string

	if m.state == SEARCHING || m.state == SEARCHED {
		style := styles.CmdBarWithWidth(ktx.WindowWidth - 2)
		// textinput renders only the first rune of the placeholder when it has no width,
		// and panics when the width goes negative
		m.searchInput.WithWidth(max(20, ktx.WindowWidth-2-style.GetHorizontalFrameSize()))
		views = append(views, renderer.RenderWithStyle(m.searchInput.View(), style))
	} else if m.state == UPDATE_SUCCEEDED || m.state == LOADING || m.state == LISTING_FAILED {
		views = append(views, renderer.RenderWithStyle(m.notifier.View(ktx, renderer), styles.CmdBarWithWidth(ktx.WindowWidth-2)))
	}

	return ui.JoinVertical(lipgloss.Top, views...)
}

// Update returns the tea.Msg if it is not being handled or nil if it is
func (m *CmdBarModel) Update(msg tea.Msg) (tea.Msg, tea.Cmd) {
	switch msg := msg.(type) {
	case spinner.TickMsg:
		return nil, m.notifier.Update(msg)
	case tea.KeyPressMsg:
		if keymap.Matches(msg, actionSearch) {
			m.state = SEARCHING
			m.searchInput.Focus()
			return nil, nil
		} else if keymap.Matches(msg, actionBack) {
			if m.state == SEARCHING {
				m.searchInput = newSearchInput()
			}
			if m.IsFocused() {
				m.state = HIDDEN
			} else {
				return nil, m.navigator.ToTopicsPage(false)
			}
			return nil, nil
		} else if keymap.Matches(msg, actionConfirm) {
			if m.state == SEARCHING {
				if m.GetSearchTerm() == "" {
					m.state = HIDDEN
				} else {
					m.state = SEARCHED
				}
			}
			m.searchInput.Blur()
		} else if m.state == SEARCHING {
			confirm, _ := m.searchInput.Update(msg)
			if c, ok := confirm.(*huh.Input); ok {
				m.searchInput = c
			}
			return nil, nil
		}
	case kadmin.TopicConfigListingStartedMsg:
		m.state = LOADING
		var cmd tea.Cmd
		if m.updated {
			cmd = nil
		} else {
			cmd = m.notifier.SpinWithLoadingMsg("Loading " + m.topic + " Topic Configs")
		}
		return msg, cmd
	case kadmin.TopicConfigsListedMsg:
		if m.updated {
			m.updated = false
			m.state = UPDATE_SUCCEEDED
		} else {
			m.state = HIDDEN
			m.notifier.Idle()
		}
		return nil, nil
	case kadmin.TopicConfigListingErrorMsg:
		m.updated = false
		m.state = LISTING_FAILED
		m.notifier.ShowErrorMsg("Error listing configs", msg.Err)
		return nil, nil
	case kadmin.TopicConfigUpdatedMsg:
		m.state = UPDATE_SUCCEEDED
		m.notifier.ShowSuccessMsg("Update succeeded")
		m.updated = true
		return nil, func() tea.Msg { return m.topicConfigLister.ListConfigs(m.topic) }
	case HideBarMsg:
		m.state = HIDDEN
	}
	return msg, nil
}

// IsFocused reports whether the bar takes the key presses.
func (m *CmdBarModel) IsFocused() bool {
	return m.state == SEARCHING || m.state == LOADING
}

func (m *CmdBarModel) GetSearchTerm() string {
	return m.searchInput.GetValue().(string)
}

func (m *CmdBarModel) IsLoading() bool {
	return m.state == LOADING
}

func newSearchInput() *huh.Input {
	searchInput := huh.NewInput().
		Placeholder("Search for Config")
	searchInput.WithTheme(styles.Huh)
	searchInput.Init()
	return searchInput
}

func NewCmdBar(tcl kadmin.TopicConfigLister, topic string, navigator tabs.TopicsTabNavigator) *CmdBarModel {
	return &CmdBarModel{
		topic:             topic,
		searchInput:       newSearchInput(),
		notifier:          notifier.New(),
		state:             HIDDEN,
		topicConfigLister: tcl,
		navigator:         navigator,
	}
}
